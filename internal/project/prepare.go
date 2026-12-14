package project

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Source is an immutable snapshot of an open document.
type Source struct {
	Path, Text string
	Saved      Revision
	Logical    string // Original package entry before resolving source links.
	Canonical  bool   // The editor already resolved this path when opening the document.
}

// SourceCandidate is a cheap prefilter for the UI. Only the worker knows
// the on-disk spelling of a name opened on a case-insensitive volume.
func SourceCandidate(path string) bool {
	name := filepath.Base(path)
	return strings.EqualFold(filepath.Ext(name), ".go") &&
		!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

type buildSource struct {
	Source
	diskPath string
}

func (t Target) buildSources(ctx context.Context, sources []Source, tests bool) ([]buildSource, error) {
	var files []buildSource
	for _, src := range sources {
		path, err := overlayPath(ctx, t.Root, src.Path)
		if err != nil {
			return nil, err
		}
		if tests || (strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go")) {
			files = append(files, buildSource{Source: src, diskPath: path})
		}
	}
	return files, nil
}

// Preparation records partial saves and maps open paths to the names Go
// actually compiled. Delve needs Go's spelling even for linked dependencies.
type Preparation struct {
	Saved     []string
	Conflict  string
	Compiled  map[string]string
	TestPaths TestPaths // Resolved directory and file aliases at test preparation.
	TestFiles []string  // Logical names of participating internal and external test files.
}

func (p goPackage) compiledPath(path string) string {
	for _, names := range [][]string{p.GoFiles, p.CgoFiles} {
		for _, name := range names {
			if SamePath(filepath.Join(p.physical, name), path) || SamePath(p.links[name], path) {
				return filepath.Join(p.Dir, name)
			}
		}
	}
	return ""
}

// Prepare checks the selected package and saves open sources in its dependency
// graph. Report each successful write even if a later save fails or is canceled.
func (t Target) Prepare(ctx context.Context, sources []Source, run GoCommand) (Preparation, error) {
	files, err := t.buildSources(ctx, sources, false)
	if err != nil {
		return Preparation{}, err
	}
	pkgs, cache, listErr := t.listPackages(ctx, run, files, "-deps", ".")
	if listErr == nil {
		listErr = t.validate(pkgs)
	}
	return t.savePrepared(ctx, files, pkgs, cache, listErr)
}

func (t Target) savePrepared(ctx context.Context, files []buildSource, pkgs []goPackage, cache string, listErr error) (Preparation, error) {
	result := Preparation{Compiled: make(map[string]string)}
	// Even a broken overlay can hide a conflict in the target directory.
	// Check every affected document before writing the first one.
	var edits []buildSource
	targetDir := physicalDir(t.Dir)
	for _, src := range files {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		dir := physicalDir(filepath.Dir(src.Path))
		path := filepath.Join(dir, filepath.Base(src.diskPath))
		relevant := SamePath(dir, targetDir)
		for _, pkg := range pkgs {
			if !SamePath(dir, pkg.physical) && !pkg.linksTo(path) {
				continue
			}
			relevant = true
			if compiled := pkg.compiledPath(path); compiled != "" {
				result.Compiled[src.Path] = compiled
				break
			}
		}
		if !relevant {
			continue
		}
		if src.Canonical && !sameSource(src.diskPath, src.Path) {
			result.Conflict = src.Path
			return result, fmt.Errorf("source path changed, reopen %s", src.Path)
		}
		dirty := src.Text != src.Saved.Text
		if dirty {
			if under(cache, src.Path) {
				result.Conflict = src.Path
				return result, fmt.Errorf("cannot build with edits in the Go module cache: %s", src.Path)
			}
			edits = append(edits, src)
		}
		if _, err := checkSource(src.diskPath, src.Saved.diskText(), dirty); err != nil {
			result.Conflict = src.Path
			return result, err
		}
		if dirty && src.Saved.Endings == Mixed {
			result.Conflict = src.Path
			return result, ErrMixedEndings
		}
	}
	if listErr != nil {
		return result, listErr
	}
	for _, src := range edits {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		if err := saveSource(ctx, src.diskPath, src.Text, src.Saved, src.Saved.Endings, 2*time.Second); err != nil {
			result.Conflict = src.Path
			return result, err
		}
		result.Saved = append(result.Saved, src.Path)
	}
	return result, ctx.Err()
}

func (t Target) validate(pkgs []goPackage) error {
	for _, p := range pkgs {
		if p.DepOnly {
			continue
		}
		if p.Name != "main" || !SamePath(p.Dir, t.Dir) ||
			(t.Mod != "" && (p.Module == nil || !SamePath(p.Module.GoMod, t.Mod) || (t.ModulePath != "" && p.Module.Path != t.ModulePath))) {
			reason := "expected a main package in the selected module"
			if p.Error != nil {
				reason = p.Error.Err
			}
			return fmt.Errorf("invalid target %s: %s", t.Label(), reason)
		}
		return nil
	}
	return fmt.Errorf("missing target %s", t.Label())
}

// Both discovery and dependency resolution must see the same unsaved code.
// Go rejects the entire overlay if it contains any module-cache replacement.
func (t Target) listPackages(ctx context.Context, run GoCommand, sources []buildSource, mode string, patterns ...string) ([]goPackage, string, error) {
	dir := t.Dir
	if dir == "" {
		dir = t.Root
	}
	args := []string{"list", mode, "-e", "-json=Dir,Name,Module,GoFiles,CgoFiles,DepOnly,Error"}
	if mode == "-test" {
		args = []string{"list", "-deps", "-test", "-e", "-json=Dir,Name,Module,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,InvalidGoFiles,ImportPath,ForTest,DepOnly,Error"}
	}
	var cache, manifest string
	var replacements overlay
	// Test resolution needs clean snapshots too. On disk a deletion can
	// remove the last file in a dependency and hide its directory from Go.
	all := mode == "-test"
	if (all && len(sources) > 0) || slices.ContainsFunc(sources, func(src buildSource) bool { return src.Text != src.Saved.Text }) {
		out, err := run(ctx, dir, t.Env(), "env", "GOMODCACHE")
		if err != nil {
			return nil, "", err
		}
		cache = physicalDir(strings.TrimSpace(string(out)))
		temp, err := os.MkdirTemp("", "tgo-overlay-")
		if err != nil {
			return nil, "", err
		}
		defer func() { _ = os.RemoveAll(temp) }()
		replacements, err = writeOverlay(ctx, temp, cache, sources, all)
		if err != nil {
			return nil, "", fmt.Errorf("preparing unsaved sources: %w", err)
		}
		if len(replacements) > 0 {
			manifest = filepath.Join(temp, "overlay.json")
			args = append(args, "-overlay", manifest)
		}
	}
	args = append(args, patterns...)
	for {
		if manifest != "" {
			if err := replacements.write(manifest); err != nil {
				return nil, cache, err
			}
		}
		data, err := run(ctx, dir, t.Env(), args...)
		if err != nil {
			return nil, cache, fmt.Errorf("listing packages in %s: %w", dir, err)
		}
		pkgs, err := decodeList[goPackage](ctx, data)
		if err != nil || (len(sources) == 0 && mode != "-test") || (mode == "-find" && len(replacements) == 0) {
			return pkgs, cache, err
		}
		if mode == "-test" {
			// Only the package under test contributes test sources. Use the
			// original package metadata even when Go also lists test variants.
			for i := range pkgs {
				p := &pkgs[i]
				if !p.DepOnly && SamePath(p.Dir, t.Dir) {
					p.GoFiles = append(p.GoFiles, p.TestGoFiles...)
					p.GoFiles = append(p.GoFiles, p.XTestGoFiles...)
				}
			}
		}
		if mode == "-test" && len(replacements) > 0 {
			if err := t.resolveMissingDirs(ctx, run, pkgs); err != nil {
				return nil, cache, err
			}
		}
		if !replacements.resolveDirs(ctx, pkgs, mode == "-test") {
			return pkgs, cache, ctx.Err()
		}
	}
}

// Go and the editor may reach the same directory through different symlinks.
func physicalDir(dir string) string {
	if dir != "" {
		if resolved, err := filepath.EvalSymlinks(dir); err == nil {
			return resolved
		}
	}
	return dir
}

// under also handles alternate casing of the root on case-insensitive volumes.
func under(root, path string) bool {
	if root == "" {
		return false
	}
	for dir := physicalDir(filepath.Dir(path)); ; dir = filepath.Dir(dir) {
		if SamePath(dir, root) {
			return true
		}
		if dir == filepath.Dir(dir) {
			return false
		}
	}
}

// Go matches overlay keys byte for byte. Recover the on-disk spelling
// beneath the project root, including the file name, before listing imports.
func overlayPath(ctx context.Context, root, path string) (string, error) {
	dir := physicalDir(filepath.Dir(path))
	parts := []string{filepath.Base(path)}
	for !SamePath(dir, root) {
		if dir == filepath.Dir(dir) {
			// An external module can live outside the workspace tree.
			root = physicalDir(filepath.Dir(path))
			parts = parts[:1]
			break
		}
		parts = append(parts, filepath.Base(dir))
		dir = filepath.Dir(dir)
	}
	for _, name := range slices.Backward(parts) {
		next := filepath.Join(root, name)
		err := readDir(ctx, root, func(e os.DirEntry) {
			if strings.EqualFold(e.Name(), name) && SamePath(next, filepath.Join(root, e.Name())) {
				next = filepath.Join(root, e.Name())
			}
		})
		if err != nil {
			// A removed, unrelated draft must not block this build. A relevant
			// missing file will fail the conflict check before any writes.
			return path, ctx.Err()
		}
		root = next
	}
	return root, nil
}

type overlay map[string]string

// Let Go see new imports before deciding which edits belong to the build.
func writeOverlay(ctx context.Context, temp, cache string, sources []buildSource, all bool) (overlay, error) {
	replace := make(overlay)
	for i, src := range sources {
		if (!all && src.Text == src.Saved.Text) || under(cache, src.Path) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		file := filepath.Join(temp, strconv.Itoa(i)+".go")
		if err := os.WriteFile(file, []byte(src.Text), 0600); err != nil {
			return nil, err
		}
		replace[src.diskPath] = file
	}
	return replace, nil
}

func (o overlay) write(path string) error {
	// A linked Go file may point to a document with any name. Keep such
	// snapshots for resolveDirs, but never overlay unrelated files (such
	// as go.mod) under their own names.
	files := make(overlay)
	for path, file := range o {
		if SourceCandidate(path) && strings.HasSuffix(path, ".go") {
			files[path] = file
		}
	}
	data, err := json.Marshal(map[string]overlay{"Replace": files})
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

// Go may report a local replacement or workspace member through a symlink.
// Match saves by physical directory, but also overlay the names Go used.
// Repeat the query only when a new alias could reveal additional imports.
func (o overlay) resolveDirs(ctx context.Context, pkgs []goPackage, tests bool) bool {
	before := len(o)
	for i, pkg := range pkgs {
		if ctx.Err() != nil {
			return false
		}
		dir := physicalDir(pkg.Dir)
		pkgs[i].physical = dir
		pkgs[i].findLinks(ctx, tests, tests && !pkg.DepOnly)
		for path, file := range o {
			if SamePath(dir, filepath.Dir(path)) {
				o[filepath.Join(pkg.Dir, filepath.Base(path))] = file
			}
			for name, dest := range pkgs[i].links {
				if SamePath(dest, path) {
					o[filepath.Join(pkg.Dir, name)] = file
				}
			}
		}
	}
	return len(o) > before
}

// Go compiles individual file links under the link name. Editors open their
// destinations. Include ignored files here because an overlay can change a
// build constraint, then filter on GoFiles and CgoFiles for the actual build.
func (p *goPackage) findLinks(ctx context.Context, preparingTests, includeTests bool) {
	if p.physical == "" {
		return
	}
	// Leave unreadable directories and broken links to go list / go build.
	_ = readDir(ctx, p.physical, func(entry os.DirEntry) {
		name := entry.Name()
		if entry.Type()&os.ModeSymlink == 0 || !SourceCandidate(name) ||
			!strings.HasSuffix(name, ".go") || (!includeTests && strings.HasSuffix(name, "_test.go")) {
			return
		}
		link := filepath.Join(p.physical, name)
		dest, err := filepath.EvalSymlinks(link)
		if preparingTests && os.IsNotExist(err) {
			dest, err = missingLinkTarget(link)
		}
		if err != nil {
			return
		}
		if p.links == nil {
			p.links = make(map[string]string)
		}
		p.links[name] = dest
	})
}

// A changed build constraint can remove the file from GoFiles. Save the
// change like any other source in this package, but omit its breakpoints.
func (p goPackage) linksTo(path string) bool {
	for _, dest := range p.links {
		if SamePath(dest, path) {
			return true
		}
	}
	return false
}

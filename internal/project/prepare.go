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
)

// Source is an immutable snapshot of an open document.
type Source struct {
	Path, Text, Saved string
}

// BuildSource excludes drafts that go build ignores by name.
func BuildSource(path string) bool {
	name := filepath.Base(path)
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
		!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// Prepare checks the selected package and saves open sources in its dependency
// graph. Report each successful write even if a later save fails or is canceled.
func (t Target) Prepare(ctx context.Context, sources []Source, run GoCommand) (saved []string, conflict string, err error) {
	pkgs, cache, listErr := t.listPackages(ctx, run, sources, "-deps", ".")
	if listErr == nil {
		listErr = t.validate(pkgs)
	}
	// Even a broken overlay can hide a conflict in the target directory.
	// Check every affected document before writing the first one.
	var edits []Source
	for _, src := range sources {
		dir := physicalDir(filepath.Dir(src.Path))
		if !SamePath(dir, t.Dir) && !slices.ContainsFunc(pkgs, func(p goPackage) bool {
			return SamePath(dir, p.Dir)
		}) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		if src.Text != src.Saved {
			if under(cache, src.Path) {
				return nil, src.Path, fmt.Errorf("cannot build with edits in the Go module cache: %s", src.Path)
			}
			edits = append(edits, src)
		}
		if err := Save(src.Path, src.Saved, src.Saved); err != nil {
			return nil, src.Path, err
		}
	}
	if listErr != nil {
		return nil, "", listErr
	}
	for _, src := range edits {
		if err := ctx.Err(); err != nil {
			return saved, "", err
		}
		if err := Save(src.Path, src.Text, src.Saved); err != nil {
			return saved, src.Path, err
		}
		saved = append(saved, src.Path)
	}
	return saved, "", ctx.Err()
}

func (t Target) validate(pkgs []goPackage) error {
	for _, p := range pkgs {
		if p.DepOnly {
			continue
		}
		if p.Name != "main" || !SamePath(p.Dir, t.Dir) ||
			(t.Mod != "" && (p.Module == nil || !SamePath(p.Module.GoMod, t.Mod))) {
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
func (t Target) listPackages(ctx context.Context, run GoCommand, sources []Source, mode string, patterns ...string) ([]goPackage, string, error) {
	dir := t.Dir
	if dir == "" {
		dir = t.Root
	}
	args := []string{"list", mode, "-e", "-json=Dir,Name,Module,GoFiles,CgoFiles,DepOnly,Error"}
	var cache string
	if slices.ContainsFunc(sources, func(src Source) bool { return src.Text != src.Saved }) {
		out, err := run(ctx, dir, t.Env(), "env", "GOMODCACHE")
		if err != nil {
			return nil, "", err
		}
		cache = strings.TrimSpace(string(out))
		cache = physicalDir(cache)
		temp, err := os.MkdirTemp("", "tgo-overlay-")
		if err != nil {
			return nil, "", err
		}
		defer func() { _ = os.RemoveAll(temp) }()
		overlay, err := writeOverlay(ctx, temp, t.Root, cache, sources)
		if err != nil {
			return nil, "", fmt.Errorf("preparing unsaved sources: %w", err)
		}
		if overlay != "" {
			args = append(args, "-overlay", overlay)
		}
	}
	data, err := run(ctx, dir, t.Env(), append(args, patterns...)...)
	if err != nil {
		return nil, cache, fmt.Errorf("listing packages in %s: %w", dir, err)
	}
	pkgs, err := decodeList[goPackage](ctx, data)
	return pkgs, cache, err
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

// Let Go see new imports before deciding which edits belong to the build.
func writeOverlay(ctx context.Context, temp, root, cache string, sources []Source) (string, error) {
	replace := make(map[string]string)
	for i, src := range sources {
		if src.Text == src.Saved || under(cache, src.Path) {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		file := filepath.Join(temp, strconv.Itoa(i)+".go")
		if err := os.WriteFile(file, []byte(src.Text), 0600); err != nil {
			return "", err
		}
		path, err := overlayPath(ctx, root, src.Path)
		if err != nil {
			return "", err
		}
		replace[path] = file
	}
	if len(replace) == 0 {
		return "", nil
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return "", err
	}
	file := filepath.Join(temp, "overlay.json")
	return file, os.WriteFile(file, data, 0600)
}

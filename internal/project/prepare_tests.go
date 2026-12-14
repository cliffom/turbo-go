package project

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// TestPaths remembers source destinations before the test process runs.
// Only store package sources and aliases, not entire dependency file lists.
type TestPaths map[string]string

// Check rejects redirected links before preparing a previous request.
// Ordinary additions and removals still go through fresh package discovery.
func (paths TestPaths) Check(ctx context.Context) error {
	for path, want := range paths {
		if err := ctx.Err(); err != nil {
			return err
		}
		got, err := filepath.EvalSymlinks(path)
		// A regular file may have disappeared beneath a directory
		// alias. Its parent has a separate identity check.
		if os.IsNotExist(err) && paths.resolveDir(path) == want {
			continue
		}
		if err != nil || !SamePath(got, want) {
			return fmt.Errorf("test source changed, reselect package: %s", path)
		}
	}
	return nil
}

// Destination returns the original resolved path for a reported position.
func (paths TestPaths) Destination(path string) string {
	file := paths.resolveDir(path)
	return cmp.Or(paths[path], paths[file], file)
}

func (paths TestPaths) resolveDir(path string) string {
	dir := cmp.Or(paths[filepath.Dir(path)], filepath.Dir(path))
	return filepath.Join(dir, filepath.Base(path))
}

// PrepareTests resolves the active file separately from the application command.
// A rerun supplies the previous target instead and must still resolve to the
// same package and module. Call on a worker with immutable editor snapshots.
func PrepareTests(ctx context.Context, path string, previous Target, sources []Source, run GoCommand) (Target, Preparation, error) {
	if err := ctx.Err(); err != nil {
		return Target{}, Preparation{}, err
	}
	dir := previous.Dir
	if dir == "" {
		if !SourceCandidate(path) {
			return Target{}, Preparation{}, errors.New("open a named Go source or test file first")
		}
		file, err := Resolve(path)
		if err != nil {
			return Target{}, Preparation{}, err
		}
		dir = filepath.Dir(file)
	}
	// A package is never a request to open an entire workspace, even
	// when go.work sits alongside a go.mod it does not include.
	t, _, err := resolveScope(ctx, dir, "", run)
	// A workspace can refer to a member through a directory symlink.
	// Prefer that spelling. For aliases without a module or workspace, look for
	// a workspace at the destination as well.
	if physical := physicalDir(dir); err == nil && t.Work == "" && t.Mod == "" && physical != dir {
		dir = physical
		t, _, err = resolveScope(ctx, dir, "", run)
	}
	if err != nil {
		return Target{}, Preparation{}, fmt.Errorf("resolve test package: %w", err)
	}
	t.Dir = dir
	files, err := t.buildSources(ctx, sources, true)
	if err != nil {
		return Target{}, Preparation{}, err
	}
	pkgs, cache, err := t.listPackages(ctx, run, files, "-test", ".")
	if err != nil {
		return Target{}, Preparation{}, err
	}
	if err = t.identifyTests(pkgs); err != nil {
		// The last visible source may have disappeared on disk. Surface
		// its conflict first, without saving anything on a failed query.
		result, problem := t.savePrepared(ctx, files, nil, cache, err)
		return t, result, problem
	}
	if previous.Dir != "" && !t.Matches(previous) {
		return Target{}, Preparation{}, errors.New("test package changed, select it again")
	}

	// An edit can remove a file from the build with a new build tag. Save
	// that edit too, or the subsequent go test would run the old disk version.
	// Files excluded both before and after editing must remain untouched.
	// Keep all compiled edits in the second overlay. They can introduce
	// imports of packages which an entirely disk-based query would miss.
	var active []buildSource
	for _, src := range files {
		if neededBy(pkgs, src.diskPath) {
			active = append(active, src)
		}
	}
	var disk, saved []goPackage
	var selected []buildSource
	for _, src := range files {
		if err := ctx.Err(); err != nil {
			return Target{}, Preparation{}, err
		}
		if src.Logical != "" && src.Logical != src.Path && !sameSource(src.Logical, src.Path) {
			if err := t.checkTestLink(ctx, src, active, pkgs, run); err != nil {
				return t, Preparation{Conflict: src.Path}, err
			}
		}
		if neededBy(pkgs, src.diskPath) {
			selected = append(selected, src)
			continue
		}
		if !slices.ContainsFunc(pkgs, func(p goPackage) bool {
			if p.linksTo(src.diskPath) {
				return true
			}
			return SourceCandidate(src.diskPath) && SamePath(p.physical, filepath.Dir(src.diskPath)) && (!p.DepOnly || !strings.HasSuffix(src.diskPath, "_test.go"))
		}) {
			continue
		}
		// A file excluded by the editor can still be active on disk.
		// Only re-query clean snapshots if their contents changed.
		_, conflict := checkSource(src.diskPath, src.Saved.diskText(), false)
		dirty := src.Text != src.Saved.Text
		if !dirty && conflict == nil {
			continue
		}
		// Go forbids cache overlays, so the list cannot reflect a
		// constraint change there. Let savePrepared reject the edit.
		if dirty && under(cache, src.Path) {
			selected = append(selected, src)
			continue
		}
		if disk == nil {
			disk, _, err = t.listPackages(ctx, run, active, "-test", ".")
			if err != nil {
				return t, Preparation{}, err
			}
		}
		if neededBy(disk, src.diskPath) {
			selected = append(selected, src)
			continue
		}
		// Concurrent edits can both remove an originally eligible file.
		// Distinguish that conflict from a consistently ignored file.
		if dirty && conflict != nil {
			if saved == nil {
				original := slices.Clone(files)
				for i := range original {
					if !neededBy(pkgs, original[i].diskPath) {
						original[i].Text = original[i].Saved.Text
					}
				}
				saved, _, err = t.listPackages(ctx, run, original, "-test", ".")
				if err != nil {
					return t, Preparation{}, err
				}
			}
			if neededBy(saved, src.diskPath) {
				return t, Preparation{Conflict: src.Path}, conflict
			}
		}
	}
	result, err := t.savePrepared(ctx, selected, pkgs, cache, nil)
	result.TestPaths = make(TestPaths)
	for _, pkg := range pkgs {
		if pkg.Dir != "" && pkg.physical != "" {
			if pkg.Dir != pkg.physical {
				result.TestPaths[pkg.Dir] = pkg.physical
			}
			for name, dest := range pkg.links {
				if !slices.Contains(pkg.GoFiles, name) && !slices.Contains(pkg.CgoFiles, name) {
					continue
				}
				result.TestPaths[filepath.Join(pkg.Dir, name)] = dest
				result.TestPaths[filepath.Join(pkg.physical, name)] = dest
			}
		}
		if !pkg.DepOnly && pkg.ForTest == "" && SamePath(pkg.Dir, t.Dir) {
			for _, files := range [][]string{pkg.GoFiles, pkg.CgoFiles} {
				for _, name := range files {
					// Go also reports the generated test main as an
					// absolute build-cache path in the test directory.
					if filepath.Base(name) != name || !SourceCandidate(name) {
						continue
					}
					result.TestPaths[filepath.Join(pkg.Dir, name)] = cmp.Or(pkg.links[name], filepath.Join(pkg.physical, name))
				}
			}
			for _, files := range [][]string{pkg.TestGoFiles, pkg.XTestGoFiles} {
				for _, name := range files {
					result.TestFiles = append(result.TestFiles, filepath.Join(pkg.Dir, name))
				}
			}
		}
	}
	return t, result, err
}

// A removed or redirected link may disappear from Go's file list.
// Query the old entry with the current and saved build constraints before
// deciding whether it is safe to leave that document out of the run.
func (t Target) checkTestLink(ctx context.Context, src buildSource, active []buildSource, pkgs []goPackage, run GoCommand) error {
	if !SourceCandidate(src.Logical) {
		return nil
	}
	dir := physicalDir(filepath.Dir(src.Logical))
	if !slices.ContainsFunc(pkgs, func(p goPackage) bool {
		return SamePath(p.physical, dir) && (!p.DepOnly || !strings.HasSuffix(src.Logical, "_test.go"))
	}) {
		return nil
	}
	entry := filepath.Join(dir, filepath.Base(src.Logical))
	conflict := fmt.Errorf("source link changed, reopen %s", src.Logical)
	if neededBy(pkgs, entry) {
		return conflict
	}
	src.diskPath = entry
	for {
		before, _, err := t.listPackages(ctx, run, append(active, src), "-test", ".")
		if err != nil {
			return err
		}
		if neededBy(before, entry) {
			return conflict
		}
		if src.Text == src.Saved.Text {
			return nil
		}
		src.Text = src.Saved.Text
	}
}

func neededBy(pkgs []goPackage, path string) bool {
	dir := filepath.Dir(path)
	for _, p := range pkgs {
		if !SamePath(dir, p.physical) && !p.linksTo(path) {
			continue
		}
		// Invalid constraints must surface in go test even if the file
		// was previously ignored. They are not valid breakpoint paths.
		if p.compiledPath(path) != "" || slices.ContainsFunc(p.InvalidGoFiles, func(name string) bool {
			if p.DepOnly && strings.HasSuffix(name, "_test.go") {
				return false
			}
			return SamePath(filepath.Join(p.physical, name), path) || SamePath(p.links[name], path)
		}) {
			return true
		}
	}
	return false
}

func (t *Target) identifyTests(pkgs []goPackage) error {
	for _, p := range pkgs {
		if p.DepOnly || p.ForTest != "" || !SamePath(p.Dir, t.Dir) {
			continue
		}
		if p.Name == "" || len(p.GoFiles)+len(p.CgoFiles) == 0 {
			if p.Error != nil {
				return fmt.Errorf("test package: %s", p.Error.Err)
			}
			break
		}
		if p.Module != nil {
			t.Mod, t.ModulePath = p.Module.GoMod, p.Module.Path
		}
		return nil
	}
	return fmt.Errorf("no Go package to test in %s", t.Dir)
}

// With no remaining Go files in a linked directory, go list may report
// only a failed import. Ask for the matching modules, including workspace
// roots and local replacements absent from the package list, so resolveDirs
// can retry with the logical names. Do not request versions or wildcards.
func (t Target) resolveMissingDirs(ctx context.Context, run GoCommand, pkgs []goPackage) error {
	if t.Work == "" && t.Mod == "" {
		return nil
	}
	var names []string
	seen := make(map[string]bool)
	for _, p := range pkgs {
		if p.Dir != "" || p.Error == nil || !filepath.IsLocal(p.ImportPath) ||
			filepath.Clean(p.ImportPath) != p.ImportPath || strings.ContainsAny(p.ImportPath, "@ \\") ||
			strings.Contains(p.ImportPath, "...") {
			continue
		}
		for name := p.ImportPath; name != "." && !seen[name]; name = filepath.Dir(name) {
			seen[name] = true
			switch name {
			case "all", "std", "cmd":
				continue
			}
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	data, err := run(ctx, t.Dir, t.Env(), append([]string{"list", "-m", "-e", "-json", "--"}, names...)...)
	if err != nil {
		return err
	}
	modules, err := decodeList[module](ctx, data)
	if err != nil {
		return err
	}
	dirs := make(map[string]string)
	for _, m := range modules {
		if m.Dir != "" {
			dirs[m.Path] = m.Dir
		}
	}
	for i, p := range pkgs {
		if p.Dir != "" || !seen[p.ImportPath] {
			continue
		}
		for name := p.ImportPath; name != "."; name = filepath.Dir(name) {
			if dir := dirs[name]; dir != "" {
				pkgs[i].Dir = filepath.Join(dir, strings.TrimPrefix(p.ImportPath, name))
				break
			}
		}
	}
	return nil
}

// A broken link can still refer to an editor snapshot. Follow the file
// links to the missing destination so preflight can report that conflict.
func missingLinkTarget(path string) (string, error) {
	for range 40 {
		next, err := os.Readlink(path)
		if os.IsNotExist(err) {
			return filepath.Join(physicalDir(filepath.Dir(path)), filepath.Base(path)), nil
		}
		if err != nil {
			return "", err
		}
		if !filepath.IsAbs(next) {
			next = filepath.Join(filepath.Dir(path), next)
		}
		path = next
	}
	return "", errors.New("too many source links")
}

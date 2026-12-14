package project_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func testEdit(t *testing.T, root, name, original, modified string) project.Source {
	t.Helper()
	return project.Source{Path: source(t, root, name, original), Saved: project.Revision{Text: original}, Text: modified}
}

func TestPreparePackageTests(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	work := source(t, root, "go.work", "go 1.22\nuse (\n ./lib\n ./dep\n)\n")
	mod := source(t, root, "lib/go.mod", "module example.org/lib\ngo 1.22\n")
	source(t, root, "dep/go.mod", "module example.org/dep\ngo 1.22\n")
	source(t, root, "lib/lib.go", "package lib\n")
	command := source(t, root, "lib/cmd/main.go", "package main\nfunc main(){}\n")
	files := []project.Source{
		testEdit(t, root, "lib/ext_test.go", "package lib_test\n", "package lib_test\nimport _ \"example.org/dep\"\n"),
		testEdit(t, root, "lib/local_test.go", "package lib\n", "package lib\n// internal\n"),
		testEdit(t, root, "dep/d.go", "package dep\n", "package dep\nconst V = 1\n"),
		testEdit(t, root, "lib/remove_test.go", "package lib\n", "//go:build ignore\n\npackage lib\n"),
		testEdit(t, root, "lib/ignore_test.go", "//go:build ignore\n\npackage lib\n", "//go:build ignore\n\npackage lib\n// edit\n"),
		testEdit(t, root, "dep/unused_test.go", "package dep\n", "package dep\n// dirty\n"),
		testEdit(t, root, "dep/invalid_test.go", "package dep\n", "//go:build (\n\npackage dep\n"),
		testEdit(t, root, "lib/cmd/edit.go", "package main\n", "package main\n// dirty\n"),
	}
	commands, err := project.Discover(t.Context(), command, runner.Go)
	if err != nil || len(commands) != 1 {
		t.Fatal(commands, err)
	}
	target, prepared, err := project.PrepareTests(t.Context(), files[0].Path, project.Target{}, files, runner.Go)
	if err != nil || !project.SamePath(target.Work, work) || !project.SamePath(target.Mod, mod) || target.ModulePath != "example.org/lib" {
		t.Fatal(target, err)
	}
	if len(prepared.Saved) != 4 || len(prepared.Compiled) != 3 {
		t.Fatal(prepared)
	}
	for path := range prepared.TestPaths {
		if strings.HasPrefix(path, target.Dir+string(filepath.Separator)) && filepath.Dir(path) != target.Dir {
			t.Fatalf("unexpected synthetic test source %s", path)
		}
	}
	for i, f := range files {
		want := f.Saved.Text
		if i < 4 {
			want = f.Text
		}
		data, err := os.ReadFile(f.Path)
		if err != nil || string(data) != want || slices.Contains(prepared.Saved, f.Path) != (i < 4) || (i < 3 && !project.SamePath(prepared.Compiled[f.Path], f.Path)) {
			t.Fatal(f.Path, string(data), prepared, err)
		}
	}
	if err := os.Remove(files[5].Path); err != nil {
		t.Fatal(err)
	}
	if _, _, err := project.PrepareTests(t.Context(), command, target, files[5:6], runner.Go); err != nil {
		t.Fatal("unrelated deleted dependency test blocked rerun", err)
	}
	again, _, err := project.PrepareTests(t.Context(), command, target, nil, runner.Go)
	if err != nil || !again.Matches(target) || project.SamePath(again.Dir, commands[0].Dir) {
		t.Fatal(again, err)
	}
	source(t, root, "lib/go.mod", "module example.org/replaced\ngo 1.22\n")
	if _, _, err := project.PrepareTests(t.Context(), command, target, nil, runner.Go); err == nil {
		t.Fatal("rerun accepted replacement module")
	}
}

func TestPrepareTestSafety(t *testing.T) {
	root := t.TempDir()
	file := testEdit(t, root, "main.go", "package main\n", "package main\nfunc main(){}\n")
	test := testEdit(t, root, "main_test.go", "package main\n", "package main\n// edit\n")
	files := []project.Source{file, test}
	prepare := func(ctx context.Context) (project.Preparation, error) {
		_, p, err := project.PrepareTests(ctx, file.Path, project.Target{}, files, runner.Go)
		return p, err
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := prepare(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, _, err := project.PrepareTests(t.Context(), "", project.Target{}, nil, runner.Go); err == nil {
		t.Fatal("unnamed source")
	}
	source(t, root, "main_test.go", "package main\n// external\n")
	if p, err := prepare(t.Context()); err == nil || p.Conflict != test.Path || len(p.Saved) != 0 {
		t.Fatal(p, err)
	}
	if data, err := os.ReadFile(file.Path); err != nil || string(data) != file.Saved.Text {
		t.Fatal("partial write on preflight failure", err)
	}
	source(t, root, "main_test.go", test.Saved.Text)
	if p, err := prepare(t.Context()); err != nil || len(p.Saved) != 2 {
		t.Fatal(p, err)
	}
}

func TestLinkedTestOverlay(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/links\ngo 1.22\n")
	main := source(t, root, "lib/lib.go", "package lib\n")
	file := testEdit(t, root, "sources/test.go", "package lib\n", "package lib\nimport _ \"example.org/links/extra\"\n")
	dep := testEdit(t, root, "extra/value.go", "package extra\n", "package extra\n// modified\n")
	link := filepath.Join(filepath.Dir(main), "alias_test.go")
	if err := os.Symlink(file.Path, link); err != nil {
		t.Fatal(err)
	}
	_, p, err := project.PrepareTests(t.Context(), main, project.Target{}, []project.Source{file, dep}, runner.Go)
	if err != nil || !strings.HasSuffix(p.Compiled[file.Path], "/lib/alias_test.go") || len(p.Saved) != 2 {
		t.Fatal(p, err)
	}
}

func TestPrepareNewTestDependencyExclusion(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/newdep\ngo 1.22\n")
	source(t, root, "lib.go", "package lib\n")
	source(t, root, "dep/keep.go", "package dep\n")
	test := testEdit(t, root, "lib_test.go", "package lib\n", "package lib\nimport _ \"example.org/newdep/dep\"\n")
	old := testEdit(t, root, "dep/old.go", "package dep\n", "//go:build ignore\n\npackage dep\n")
	_, p, err := project.PrepareTests(t.Context(), test.Path, project.Target{}, []project.Source{test, old}, runner.Go)
	if err != nil || !slices.Equal(p.Saved, []string{test.Path, old.Path}) || p.Compiled[old.Path] != "" {
		t.Fatal(p, err)
	}
}

func TestPrepareExternalTestExclusion(t *testing.T) {
	root := t.TempDir()
	source(t, root, "lib.go", "package lib\n")
	test := testEdit(t, root, "lib_test.go", "package lib\n", "package lib\n")
	source(t, root, "lib_test.go", "//go:build ignore\n\npackage lib\n")
	_, p, err := project.PrepareTests(t.Context(), test.Path, project.Target{}, []project.Source{test}, runner.Go)
	if err == nil || p.Conflict != test.Path {
		t.Fatal(p, err)
	}
}

func TestPrepareExcludedWorkspaceRoot(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/root\ngo 1.22\n")
	source(t, root, "go.work", "go 1.22\nuse ./other\n")
	source(t, root, "other/go.mod", "module example.org/other\ngo 1.22\n")
	file := source(t, root, "lib.go", "package lib\n")
	target, _, err := project.PrepareTests(t.Context(), file, project.Target{}, nil, runner.Go)
	if err != nil || target.Work != "" || target.ModulePath != "example.org/root" {
		t.Fatal(target, err)
	}
	again, _, err := project.PrepareTests(t.Context(), "", target, nil, runner.Go)
	if err != nil || !again.Matches(target) {
		t.Fatal(again, err)
	}
}

func TestPrepareInvalidTestConstraint(t *testing.T) {
	root := t.TempDir()
	source(t, root, "lib.go", "package lib\n")
	const ignored = "//go:build ignore\n\npackage lib\n"
	const invalid = "//go:build (\n\npackage lib\n"
	for _, pair := range [][2]string{{ignored, invalid}, {invalid, ignored}} {
		test := testEdit(t, root, "lib_test.go", pair[0], pair[1])
		_, p, err := project.PrepareTests(t.Context(), test.Path, project.Target{}, []project.Source{test}, runner.Go)
		if err != nil || !slices.Equal(p.Saved, []string{test.Path}) || p.Compiled[test.Path] != "" {
			t.Fatal(p, err)
		}
	}
}

func TestPrepareCacheExclusion(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	t.Setenv("GOMODCACHE", cache)
	source(t, cache, "dep/go.mod", "module example.org/dep\ngo 1.22\n")
	source(t, cache, "dep/lib.go", "package dep\n")
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\nrequire example.org/dep v1.0.0\nreplace example.org/dep => ../cache/dep\n")
	main := source(t, root, "app/lib.go", "package lib\nimport _ \"example.org/dep\"\n")
	file := testEdit(t, cache, "dep/extra.go", "//go:build ignore\n\npackage dep\n", "package dep\n")
	_, p, err := project.PrepareTests(t.Context(), main, project.Target{}, []project.Source{file}, runner.Go)
	if err == nil || p.Conflict != file.Path || !strings.Contains(err.Error(), "module cache") {
		t.Fatal(p, err)
	}
}

func TestPrepareLinkedWorkspaceMember(t *testing.T) {
	root := t.TempDir()
	source(t, root, "ws/go.work", "go 1.22\nuse (\n ./lib\n ./dep\n)\n")
	source(t, root, "ws/dep/go.mod", "module example.org/dep\ngo 1.22\n")
	source(t, root, "actual/go.mod", "module example.org/lib\ngo 1.22\n")
	if err := os.Symlink("../actual", filepath.Join(root, "ws/lib")); err != nil {
		t.Fatal(err)
	}
	file := testEdit(t, root, "actual/lib.go", "package lib\n", "package lib\nimport _ \"example.org/dep\"\n")
	dep := testEdit(t, root, "ws/dep/value.go", "package dep\n", "package dep\nconst A=5\n")
	target, p, err := project.PrepareTests(t.Context(), filepath.Join(root, "ws/lib/lib.go"), project.Target{}, []project.Source{file, dep}, runner.Go)
	if err != nil || target.Work == "" || len(p.Saved) != 2 || !strings.HasSuffix(p.Compiled[file.Path], "/ws/lib/lib.go") {
		t.Fatal(target, p, err)
	}
	if _, _, err := project.PrepareTests(t.Context(), "", target, nil, runner.Go); err != nil {
		t.Fatal(err)
	}
}

func TestPrepareUnavailablePackage(t *testing.T) {
	t.Setenv("CGO_ENABLED", "0")
	root := t.TempDir()
	file := source(t, root, "lib.go", "package lib\nimport \"C\"\n")
	if _, _, err := project.PrepareTests(t.Context(), file, project.Target{}, nil, runner.Go); err == nil {
		t.Error("accepted a cgo-only package without cgo")
	}
	root = t.TempDir()
	test := testEdit(t, root, "lib_test.go", "package lib\n", "package lib\n")
	if _, _, err := project.PrepareTests(t.Context(), test.Path, project.Target{}, []project.Source{test}, runner.Go); err != nil {
		t.Fatal("test-only package", err)
	}
	if err := os.Remove(test.Path); err != nil {
		t.Fatal(err)
	}
	_, p, err := project.PrepareTests(t.Context(), test.Path, project.Target{}, []project.Source{test}, runner.Go)
	if err == nil || p.Conflict != test.Path || len(p.Saved) != 0 {
		t.Fatal("missing conflict", p, err)
	}
}

func TestPrepareLinkedPackage(t *testing.T) {
	root := t.TempDir()
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	file := testEdit(t, root, "shared/lib_test.go", "package lib\n", "package lib\nimport _ \"example.org/app/dep\"\n")
	dep := testEdit(t, root, "app/dep/value.go", "package dep\n", "package dep\nconst A=5\n")
	if err := os.Symlink("../shared", filepath.Join(root, "app/pkg")); err != nil {
		t.Fatal(err)
	}
	target, p, err := project.PrepareTests(t.Context(), filepath.Join(root, "app/pkg/lib_test.go"), project.Target{}, []project.Source{file, dep}, runner.Go)
	if err != nil || target.ModulePath != "example.org/app" || len(p.Saved) != 2 || !strings.HasSuffix(p.Compiled[file.Path], "/app/pkg/lib_test.go") {
		t.Fatal(target, p, err)
	}
}

func TestPrepareMissingDependency(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	file := testEdit(t, root, "lib_test.go", "package lib\n", "package lib\nimport _ \"example.org/app/dep\"\n")
	dep := testEdit(t, root, "dep/value.go", "package dep\n", "package dep\n")
	unused := testEdit(t, root, "unused/value.go", "package unused\n", "package unused\n")
	for _, f := range []project.Source{unused, dep} {
		if err := os.Remove(f.Path); err != nil {
			t.Fatal(err)
		}
	}
	_, p, err := project.PrepareTests(t.Context(), file.Path, project.Target{}, []project.Source{unused, file, dep}, runner.Go)
	if err == nil || p.Conflict != dep.Path || len(p.Saved) != 0 {
		t.Fatal(p, err)
	}
}

func TestPrepareMissingLinkedDependency(t *testing.T) {
	root := t.TempDir()
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	file := testEdit(t, root, "app/lib_test.go", "package lib\n", "package lib\nimport _ \"example.org/app/dep\"\n")
	dep := testEdit(t, root, "shared/value.go", "package dep\n", "package dep\n")
	if err := os.Symlink("../shared", filepath.Join(root, "app/dep")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(dep.Path); err != nil {
		t.Fatal(err)
	}
	_, p, err := project.PrepareTests(t.Context(), file.Path, project.Target{}, []project.Source{file, dep}, runner.Go)
	if err == nil || p.Conflict != dep.Path || len(p.Saved) != 0 {
		t.Fatal(p, err)
	}
}

func TestPrepareMissingLinkedModule(t *testing.T) {
	for _, workspace := range []bool{true, false} {
		root := t.TempDir()
		mod := "module example.org/app\ngo 1.22\n"
		if workspace {
			source(t, root, "ws/go.work", "go 1.22\nuse (\n ./app\n ./dep\n)\n")
		} else {
			mod += "require example.org/dep v1.0.0\nreplace example.org/dep => ../dep\n"
		}
		source(t, root, "ws/app/go.mod", mod)
		source(t, root, "actual/go.mod", "module example.org/dep\ngo 1.22\n")
		file := testEdit(t, root, "ws/app/lib_test.go", "package lib\n", "package lib\nimport _ \"example.org/dep\"\n")
		dep := testEdit(t, root, "actual/value.go", "package dep\n", "package dep\n")
		if err := os.Symlink("../actual", filepath.Join(root, "ws/dep")); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(dep.Path); err != nil {
			t.Fatal(err)
		}
		_, p, err := project.PrepareTests(t.Context(), file.Path, project.Target{}, []project.Source{file, dep}, runner.Go)
		if err == nil || p.Conflict != dep.Path || len(p.Saved) != 0 {
			t.Error(workspace, p, err)
		}
	}
}

func TestPrepareBrokenFileLink(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	file := testEdit(t, root, "lib/lib.go", "package lib\n", "package lib\n// dirty\n")
	test := testEdit(t, root, "sources/test.go", "package lib\n", "package lib\n")
	if err := os.Symlink("../sources/test.go", filepath.Join(root, "lib/alias_test.go")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(test.Path); err != nil {
		t.Fatal(err)
	}
	_, p, err := project.PrepareTests(t.Context(), file.Path, project.Target{}, []project.Source{file, test}, runner.Go)
	if err == nil || p.Conflict != test.Path || len(p.Saved) != 0 {
		t.Fatal(p, err)
	}
}

func TestPrepareStandaloneUnderWorkspace(t *testing.T) {
	root := t.TempDir()
	work := source(t, root, "go.work", "go 1.22\nuse ./app\n")
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	source(t, root, "app/main.go", "package main\nfunc main(){}\n")
	file := source(t, root, "tools/tool_test.go", "package tools\n")
	target, _, err := project.PrepareTests(t.Context(), file, project.Target{}, nil, runner.Go)
	if err != nil || target.Work != "" || target.Mod != "" {
		t.Fatal(target, err)
	}
	if commands, err := project.Discover(t.Context(), work, runner.Go); err != nil || len(commands) != 1 || commands[0].Work == "" {
		t.Fatal(commands, err)
	}
}

func TestPrepareUnrelatedExternalEdit(t *testing.T) {
	root := t.TempDir()
	lib := source(t, root, "lib.go", "package lib\n")
	const original = "//go:build ignore\n\npackage lib\n"
	test := testEdit(t, root, "lib_test.go", original, original)
	source(t, root, "lib_test.go", original+"// external\n")
	prepare := func() (project.Preparation, error) {
		_, p, err := project.PrepareTests(t.Context(), lib, project.Target{}, []project.Source{test}, runner.Go)
		return p, err
	}
	if p, err := prepare(); err != nil || len(p.Saved) != 0 {
		t.Error(p, err)
	}
	test.Text += "// editor\n"
	if p, err := prepare(); err != nil || len(p.Saved) != 0 {
		t.Error(p, err)
	}
	source(t, root, "lib_test.go", "package lib\n")
	if p, err := prepare(); err == nil || p.Conflict != test.Path {
		t.Fatal(p, err)
	}
	source(t, root, "lib_test.go", original)
	test.Saved.Text = "package lib\n"
	if p, err := prepare(); err == nil || p.Conflict != test.Path {
		t.Fatal(p, err)
	}
}

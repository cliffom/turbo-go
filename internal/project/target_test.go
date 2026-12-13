package project_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func source(t *testing.T, root, name, text string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestStandalone(t *testing.T) {
	root := t.TempDir()
	file := source(t, root, "program.go", "package main\nfunc main(){ println(value) }\n")
	source(t, root, "extra.go", "package main\nconst value = 42\n")
	targets, err := project.Discover(t.Context(), file, runner.Go)
	if err != nil || len(targets) != 1 {
		t.Fatal(targets, err)
	}
	target := targets[0]
	req := runner.Request{Dir: target.Dir, Env: target.Env()}
	var output strings.Builder
	if err := req.Run(t.Context(), func(e runner.Event) { output.WriteString(e.Output) }); err != nil || output.String() != "42\n" {
		t.Fatal(output.String(), err)
	}
}

func TestWorkspaceDiscovery(t *testing.T) {
	root := t.TempDir()
	work := source(t, root, "go.work", "go 1.22\nuse (\n ./first\n ./second\n)\n")
	for _, m := range []string{"first", "second"} {
		source(t, root, m+"/go.mod", "module example.org/"+m+"\ngo 1.22\n")
		source(t, root, m+"/cmd/service/entry.go", "package main\nfunc main(){}\n")
		source(t, root, m+"/onlytests/entry_test.go", "package main\n")
		source(t, root, m+"/excluded/main.go", "//go:build ignore\n\npackage main\n")
	}
	lib := source(t, root, "first/lib/lib.go", "package lib\n")
	for _, path := range []string{root, work, lib, filepath.Dir(lib)} {
		targets, err := project.Discover(t.Context(), path, runner.Go)
		if err != nil || len(targets) != 2 || targets[0].Label() != "./first/cmd/service" || targets[1].Label() != "./second/cmd/service" {
			t.Fatal(path, targets, err)
		}
	}
}

func TestDiscoveryFailure(t *testing.T) {
	root := t.TempDir()
	file := source(t, root, "main.go", "package main\nfunc main(){}\n")
	source(t, root, "go.mod", "bogus\n")
	if _, err := project.Discover(t.Context(), file, runner.Go); err == nil || !strings.Contains(err.Error(), "go.mod") {
		t.Fatal(err)
	}
	source(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	targets, err := project.Discover(t.Context(), file, runner.Go)
	if err != nil || len(targets) != 1 {
		t.Fatal(targets, err)
	}
	source(t, root, "main.go", "package library\n")
	if _, err := targets[0].Prepare(t.Context(), nil, runner.Go); err == nil {
		t.Fatal("accepted library as command")
	}
	if _, err := project.Discover(t.Context(), root, runner.Go); err == nil {
		t.Fatal("discovered library as command")
	}
}

func TestCancelDiscovery(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	run := func(ctx context.Context, _ string, _ []string, _ ...string) ([]byte, error) {
		cancel()
		return nil, ctx.Err()
	}
	if _, err := project.Discover(ctx, t.TempDir(), run); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestExcludedModuleUsesOwnCommand(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.work", "go 1.22\nuse ./other\n")
	source(t, root, "other/go.mod", "module example.org/other\ngo 1.22\n")
	source(t, root, "other/main.go", "package main\nfunc main(){println(0)}\n")
	file, err := project.New(filepath.Join(root, "child"))
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "other", "linked.go")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{file, filepath.Dir(file), link} {
		targets, err := project.Discover(t.Context(), path, runner.Go)
		if err != nil || len(targets) != 1 || targets[0].Work != "" || filepath.Base(targets[0].Dir) != "child" {
			t.Fatal(targets, err)
		}
		if _, err := targets[0].Prepare(t.Context(), nil, runner.Go); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWorkspaceAlongsideExcludedModule(t *testing.T) {
	root := t.TempDir()
	work := source(t, root, "go.work", "go 1.22\nuse ./other\n")
	source(t, root, "other/go.mod", "module example.org/other\ngo 1.22\n")
	source(t, root, "other/main.go", "package main\nfunc main(){}\n")
	source(t, root, "go.mod", "module example.org/root\ngo 1.22\n")
	main := source(t, root, "main.go", "package main\nfunc main(){}\n")
	for _, path := range []string{root, work, main} {
		targets, err := project.Discover(t.Context(), path, runner.Go)
		if err != nil || len(targets) != 1 || (targets[0].Work == "") != (path == main) {
			t.Fatal(path, targets, err)
		}
	}
}

func TestOverlaySkipsModuleCache(t *testing.T) {
	root := t.TempDir()
	cache := filepath.Join(root, "cache")
	t.Setenv("GOMODCACHE", cache)
	const lib = "package lib\nconst N=1\n"
	cached := source(t, cache, "example.org/lib@v1.0.0/lib.go", lib)
	source(t, cache, "example.org/lib@v1.0.0/go.mod", "module example.org/lib\ngo 1.22\n")
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\nrequire example.org/lib v1.0.0\nreplace example.org/lib => ../cache/example.org/lib@v1.0.0\n")
	main := source(t, root, "app/main.go", "package main\nfunc main(){}\n")
	draft := project.Source{Path: cached, Saved: project.Revision{Text: lib}, Text: lib + "// draft\n"}
	targets, err := project.Discover(t.Context(), main, runner.Go, draft)
	if err != nil || len(targets) != 1 {
		t.Fatal(targets, err)
	}
	target := targets[0]
	if result, err := target.Prepare(t.Context(), []project.Source{draft}, runner.Go); err != nil || len(result.Saved) != 0 {
		t.Fatal(result, err)
	}
	source(t, root, "app/main.go", "package main\nimport \"example.org/lib\"\nfunc main(){println(lib.N)}\n")
	if result, err := target.Prepare(t.Context(), []project.Source{draft}, runner.Go); err == nil || result.Conflict != cached || !strings.Contains(err.Error(), "module cache") {
		t.Fatal(result.Conflict, err)
	}
	if data, err := os.ReadFile(cached); err != nil || string(data) != lib {
		t.Fatal("cache changed", err)
	}
}

func TestSymlinkedReplacement(t *testing.T) {
	root := t.TempDir()
	source(t, root, "app/go.mod", "module example.org/app\ngo 1.22\nrequire example.org/lib v1.0.0\nreplace example.org/lib => ./link\n")
	main := source(t, root, "app/main.go", "package main\nimport \"example.org/lib\"\nfunc main(){println(lib.N)}\n")
	source(t, root, "lib/go.mod", "module example.org/lib\ngo 1.22\n")
	const original = "package lib\nconst N=1\n"
	const extra = "package extra\nconst N=4\n"
	file := source(t, root, "lib/lib.go", original)
	dep := source(t, root, "lib/extra/n.go", extra)
	if err := os.Symlink("../lib", filepath.Join(root, "app/link")); err != nil {
		t.Fatal(err)
	}
	targets, err := project.Discover(t.Context(), main, runner.Go)
	if err != nil || len(targets) != 1 {
		t.Fatal(targets, err)
	}
	sources := []project.Source{
		{Path: file, Saved: project.Revision{Text: original}, Text: "package lib\nimport \"example.org/lib/extra\"\nconst N=extra.N\n"},
		{Path: dep, Saved: project.Revision{Text: extra}, Text: "package extra\nconst N=42\n"},
	}
	result, err := targets[0].Prepare(t.Context(), sources, runner.Go)
	if err != nil || len(result.Saved) != 2 {
		t.Fatal(result, err)
	}
	if result.Compiled[file] != filepath.Join(targets[0].Dir, "link", "lib.go") {
		t.Fatal("lost Go's source path", result.Compiled)
	}
	for _, src := range sources {
		if data, err := os.ReadFile(src.Path); err != nil || string(data) != src.Text {
			t.Fatal(src.Path, string(data), err)
		}
	}
	if result, err := targets[0].Prepare(t.Context(), sources, runner.Go); err == nil || result.Conflict != file {
		t.Fatal("missed conflict through symlink", result.Conflict, err)
	}
}

func TestLinkedFileExcludedByEdit(t *testing.T) {
	root := t.TempDir()
	source(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	main := source(t, root, "cmd/main.go", "package main\nfunc main(){}\n")
	const saved = "package main\nconst N=42\n"
	file := source(t, root, "testdata/actual.go", saved)
	if err := os.Symlink(file, filepath.Join(root, "cmd", "linked.go")); err != nil {
		t.Fatal(err)
	}
	targets, err := project.Discover(t.Context(), main, runner.Go)
	if err != nil || len(targets) != 1 {
		t.Fatal(targets, err)
	}
	draft := project.Source{Path: file, Saved: project.Revision{Text: saved}, Text: "//go:build ignore\n\n" + saved}
	result, err := targets[0].Prepare(t.Context(), []project.Source{draft}, runner.Go)
	if err != nil || len(result.Saved) != 1 || result.Compiled[file] != "" {
		t.Fatal(result, err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != draft.Text {
		t.Fatal(string(data), err)
	}
}

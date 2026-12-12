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
	if _, _, err := targets[0].Prepare(t.Context(), nil, runner.Go); err == nil {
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

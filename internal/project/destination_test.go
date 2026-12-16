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

func TestBuildDestination(t *testing.T) {
	dir := t.TempDir()
	target := project.Target{Dir: dir}
	t.Setenv("HOME", dir)
	open := source(t, dir, "notes", "draft")
	if err := os.Symlink(dir, filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(open, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(source(t, dir, "first", "data"), filepath.Join(dir, "second")); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(source(t, dir, "protected", "data"), 0444); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"", ".", "alias/", "missing/app", "main.GO", "go.mod", "go.work.sum", "main.go/.", "go.mod/foo/..",
		"link", "second", "protected", "notes", "alias/notes", "alias/removed"} {
		if _, err := project.BuildDestination(target, name, []string{open, filepath.Join(dir, "removed")}); err == nil {
			t.Errorf("accepted %q", name)
		}
	}
	const name = " β program "
	for _, path := range []string{name, "~/" + name, filepath.Join(dir, name)} {
		d, err := project.BuildDestination(target, path, nil)
		if err != nil || d.Path != filepath.Join(dir, name) || d.Exists() {
			t.Fatal(d, err)
		}
	}
}

func TestExportProtectsInputs(t *testing.T) {
	dir := t.TempDir()
	main := source(t, dir, "main.go", `package main
import "example.com/hello/lib"
func main(){ println(lib.Message) }
`)
	source(t, dir, "go.mod", "module example.com/hello\ngo 1.22\n")
	source(t, dir, "lib/message", "hello")
	alias := source(t, dir, "actual", `package lib
import _ "embed"
//go:embed message
var Message string
`)
	if err := os.Symlink(alias, filepath.Join(dir, "lib", "lib.go")); err != nil {
		t.Fatal(err)
	}
	target := project.NewProgramTarget(main)
	prep, err := target.Prepare(t.Context(), nil, runner.Go)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"lib/message", "actual"} {
		d, err := project.BuildDestination(target, name, nil)
		if err != nil || !d.Exists() {
			t.Fatal(d, err)
		}
		if err := d.Export(t.Context(), target, prep, runner.Export); err == nil || !strings.Contains(err.Error(), "build input") {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestExportRechecksDestination(t *testing.T) {
	for _, change := range []string{"cancel", "create", "write", "replace", "link", "redirect folder"} {
		t.Run(change, func(t *testing.T) {
			dir := t.TempDir()
			target := project.Target{Dir: dir}
			folder := filepath.Join(dir, "output")
			if err := os.Mkdir(folder, 0700); err != nil {
				t.Fatal(err)
			}
			want := "old"
			if change != "create" {
				source(t, folder, "app", want)
			}
			d, err := project.BuildDestination(target, "output/app", nil)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			// Change the output between compilation and publication.
			stage := func(_ context.Context, _ string, _ []string, root *os.Root, publish func(string) error) error {
				if err := root.WriteFile("staged", []byte("new"), 0700); err != nil {
					t.Fatal(err)
				}
				switch change {
				case "cancel":
					cancel()
				case "link", "replace":
					if err := os.Rename(d.Path, d.Path+".old"); err != nil {
						t.Fatal(err)
					}
					if change == "link" {
						if err := os.Symlink(d.Path+".old", d.Path); err != nil {
							t.Fatal(err)
						}
					} else {
						source(t, folder, "app", want)
					}
				case "redirect folder":
					if err := os.Rename(folder, folder+".old"); err != nil {
						t.Fatal(err)
					}
					source(t, folder, "app", want)
				case "create", "write":
					want = "changed"
					source(t, folder, "app", want)
				}
				return publish("staged")
			}
			err = d.Export(ctx, target, project.Preparation{}, stage)
			if err == nil || change == "cancel" && !errors.Is(err, context.Canceled) {
				t.Fatalf("export: %v", err)
			}
			if b, err := os.ReadFile(d.Path); err != nil || string(b) != want {
				t.Fatal(string(b), err)
			}
		})
	}
}

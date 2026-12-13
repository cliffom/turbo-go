package project_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
)

func entryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func TestLiteralEntry(t *testing.T) {
	for _, tc := range []struct{ dir, sibling, file string }{
		{"demo[1]", "demo1", "main.go"},
		{"demo[", "", "main.go"},
		{"demo[2]", "", "cmd/tool/main.go"},
		{"demo*", "demo", "lib.go"},
		{"demo?", "demo!", "main.go"},
		{"parent[1]/demo?", "parent1/demo1", "cmd/tool[1]/main.go"},
	} {
		t.Run(tc.dir, func(t *testing.T) {
			root := entryRoot(t)
			if tc.sibling != "" {
				source(t, root, tc.sibling+"/main.go", "sibling")
			}
			dir := filepath.Join(root, tc.dir)
			want := source(t, dir, tc.file, "requested")
			got, err := project.SourcePath(dir)
			if err != nil || got != want {
				t.Fatalf("SourcePath(%q) = %q, %v, want %q", dir, got, err, want)
			}
			if text, err := project.ReadSource(got); err != nil || text.Text != "requested" {
				t.Fatal(text, err)
			}
		})
	}
}

func TestEntryOrder(t *testing.T) {
	root := entryRoot(t)
	dir := filepath.Join(root, "demo[1]")
	source(t, root, "demo1/main.go", "sibling")
	manifest := source(t, dir, "go.mod", "module example.org/demo\n")
	if _, err := project.Entry(dir); !errors.Is(err, project.ErrNoSource) {
		t.Fatalf("expected no source, got %v", err)
	}
	windows, err := (project.Session{}).RestoreSources(t.Context(), dir)
	if err != nil || len(windows) != 1 || windows[0].Path != manifest {
		t.Fatal(windows, err)
	}
	// Add candidates in increasing order of preference.
	for _, name := range []string{"z.go", "a.go", "cmd/z/main.go", "cmd/a/main.go", "main.go"} {
		want := source(t, dir, name, "package main\n")
		if got, err := project.Entry(dir); err != nil || got != want {
			t.Fatalf("Entry = %q, %v, want %q", got, err, want)
		}
	}
}

func TestEntrySymlinks(t *testing.T) {
	root := entryRoot(t)
	dir := filepath.Join(root, "demo[1]")
	want := source(t, dir, "cmd/tool/program.go", "package main\n")
	if err := os.Symlink("program.go", filepath.Join(dir, "cmd/tool/main.go")); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias?")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	if got, err := project.SourcePath(alias); err != nil || got != want {
		t.Fatalf("SourcePath = %q, %v, want %q", got, err, want)
	}
}

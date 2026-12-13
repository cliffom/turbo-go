package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibrarySourceSymlinks(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real, alias := filepath.Join(root, "real"), filepath.Join(root, "alias")
	if err := os.Symlink(real, alias); err != nil {
		t.Fatal(err)
	}
	cache := filepath.Join(alias, "pkg/mod")
	for _, name := range []string{"src/fmt/print.go", "pkg/mod/example.org/lib@v1.0.0/api.go"} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(real, name)), 0755); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{real, alias} {
			if !LibrarySource(filepath.Join(dir, name), alias, cache) {
				t.Errorf("expected a preview for %s under %s", name, dir)
			}
		}
	}
	if LibrarySource(filepath.Join(real, "main.go"), alias, cache) {
		t.Fatal("ordinary source classified as a dependency")
	}
}

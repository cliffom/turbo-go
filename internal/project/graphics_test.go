package project

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func testBundle(t *testing.T, extra string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range []string{"go.mod", "main.go", "graphics/window.go", "graphics/canvas.go", "vendor/modules.txt", extra} {
		if name == "" {
			continue
		}
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fmt.Fprintln(f, "module example.org/test"); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), GraphicsBundle)
	if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".sha256", fmt.Appendf(nil, "%x", sha256.Sum256(buf.Bytes())), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestGraphicsRollback(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "drawing")
	// The last entry must fail after files and subdirectories were written.
	for _, bad := range []string{"../outside", "main.go", "main.go/child"} {
		if _, err := StageGraphics(t.Context(), testBundle(t, bad), dir, nil); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	bundle := testBundle(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := StageGraphics(ctx, bundle, dir, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	p, err := StageGraphics(t.Context(), bundle, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.Discard()
	if err := os.WriteFile(bundle, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := StageGraphics(t.Context(), bundle, dir, nil); err == nil {
		t.Fatal("accepted damaged bundle")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) > 0 {
		t.Fatal("left files", entries, err)
	}
}

func TestGraphicsDestinationRace(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "drawing")
	bundle := testBundle(t, "")
	p, err := StageGraphics(t.Context(), bundle, dir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := p.Publish(); err == nil {
		t.Fatal("replaced directory created during copy")
	}
	p.Discard()
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

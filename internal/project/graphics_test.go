package project

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
)

func testBundle(t *testing.T, extra string) string {
	t.Helper()
	return bundleWithout(t, extra, "")
}

func bundleWithout(t *testing.T, extra, missing string) string {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, name := range []string{
		"go.mod", "go.sum", "main.go", graphicsManifest, graphicsVendor + "LICENSE",
		graphicsVendor + "window.go", graphicsVendor + "canvas.go",
		graphicsVendor + "input.go", graphicsVendor + "shapes.go", graphicsSpriteSource,
		graphicsPolygonSource, graphicsRoundedSource, graphicsArcSource,
		graphicsTextSource, graphicsLineStyleSource, graphicsFillStyleSource, graphicsPenSource,
		graphicsBlitSource, graphicsViewportSource, extra,
	} {
		if name == "" || name == missing {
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
		if _, err := StageGraphics(t.Context(), testBundle(t, bad), dir, nil, GraphicsStarter); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, missing := range []string{
		"go.sum", graphicsVendor + "LICENSE", graphicsVendor + "canvas.go", graphicsSpriteSource,
		graphicsPolygonSource, graphicsRoundedSource, graphicsArcSource,
		graphicsTextSource, graphicsLineStyleSource, graphicsFillStyleSource, graphicsPenSource,
		graphicsBlitSource, graphicsViewportSource,
	} {
		p, err := StageGraphics(t.Context(), bundleWithout(t, "", missing), dir, nil, GraphicsStarter)
		if err == nil {
			p.Discard()
			t.Fatal("accepted incomplete bundle without", missing)
		}
		if !strings.Contains(err.Error(), missing) {
			t.Fatal(err)
		}
	}
	bundle := testBundle(t, "")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := StageGraphics(ctx, bundle, dir, nil, GraphicsStarter); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	p, err := StageGraphics(t.Context(), bundle, dir, nil, GraphicsStarter)
	if err != nil {
		t.Fatal(err)
	}
	p.Discard()
	if err := os.WriteFile(bundle, []byte("damaged"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := StageGraphics(t.Context(), bundle, dir, nil, GraphicsStarter); err == nil {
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
	p, err := StageGraphics(t.Context(), bundle, dir, nil, GraphicsStarter)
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

func TestGraphicsRejectOpenDestination(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "deleted.go")
	if p, err := StageGraphics(t.Context(), testBundle(t, ""), dir, []string{dir}, GraphicsStarter); err == nil {
		p.Discard()
		t.Fatal("reused an open file as a directory")
	}
}

func TestGraphicsRejectDamagedInputs(t *testing.T) {
	bundle := testBundle(t, "")
	sum := bundle + ".sha256"
	f, err := os.OpenFile(sum, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := graphicsArchive(bundle); err == nil {
		t.Error("accepted oversized checksum")
	}
	for _, suffix := range []string{"", ".sha256"} {
		bundle := testBundle(t, "")
		path := bundle + suffix
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(os.DevNull, path); err != nil {
			t.Fatal(err)
		}
		if _, err := graphicsArchive(bundle); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Error("did not reject device before reading", path, err)
		}
	}
}

func TestMissingGraphicsExample(t *testing.T) {
	root := t.TempDir()
	if p, err := StageGraphics(t.Context(), testBundle(t, ""), filepath.Join(root, "paint"), nil, Paint); err == nil {
		p.Discard()
		t.Fatal("missing example fell back to the starter")
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) > 0 {
		t.Fatal(entries, err)
	}
}

func TestGraphicsCopyOverlapAndCancellation(t *testing.T) {
	archive, err := graphicsArchive(testBundle(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	p := &GraphicsProject{stage: t.TempDir()}
	synctest.Test(t, func(t *testing.T) {
		// Hold each entry open until all available workers are busy. A slow
		// entry must not stop unrelated files from making progress.
		started := make(chan struct{}, len(archive.File))
		release := make(chan struct{})
		archive.RegisterDecompressor(zip.Deflate, func(r io.Reader) io.ReadCloser {
			started <- struct{}{}
			<-release
			return flate.NewReader(r)
		})
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan error, 1)
		go func() { done <- p.unpack(ctx, archive, "drawing", GraphicsStarter) }()
		synctest.Wait()
		active := len(started)
		cancel()
		synctest.Wait()
		if len(done) != 0 {
			t.Error("returned while copies were still in flight")
		}
		close(release)
		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Fatalf("unpack after cancellation: %v", err)
		}
		if len(started) != active {
			t.Error("started more copies after cancellation")
		}
		if active != graphicsCopyWorkers || active < 2 {
			t.Fatalf("blocked %d copies, want %d concurrent workers", active, graphicsCopyWorkers)
		}
	})
}

// BenchmarkStageGraphics measures creation up to the handoff to the editor.
// Discard the private tree outside the measurement.
func BenchmarkStageGraphics(b *testing.B) {
	tools := os.Getenv("TGO_TEST_GRAPHICS_DIR")
	if tools == "" {
		b.Skip("make graphics-bundle builds the graphics bundle")
	}
	bundle := filepath.Join(tools, GraphicsBundle)
	dir := filepath.Join(b.TempDir(), "example")
	for b.Loop() {
		p, err := StageGraphics(b.Context(), bundle, dir, nil, DrawHouse)
		if err != nil {
			b.Fatal(err)
		}
		b.StopTimer()
		p.Discard()
		b.StartTimer()
	}
}

package project

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// GraphicsBundle lives next to the executable in development and release builds.
const GraphicsBundle = "graphics.zip"

// GraphicsExample selects a single entry point in the shared graphics bundle.
type GraphicsExample string

// Example names match the directories in the pinned module's examples folder.
const (
	GraphicsStarter  GraphicsExample = ""
	HelloGraphics    GraphicsExample = "circles"
	ColorPalette     GraphicsExample = "palette"
	RandomLines      GraphicsExample = "lines"
	Mandelbrot       GraphicsExample = "mandelbrot"
	BouncingBall     GraphicsExample = "bounce"
	Starfield        GraphicsExample = "starfield"
	Paint            GraphicsExample = "paint"
	BrickBreaker     GraphicsExample = "bricks"
	PixelSprites     GraphicsExample = "sprites"
	DrawingSprites   GraphicsExample = "drawsprites"
	DrawingLayers    GraphicsExample = "layers"
	DrawHouse        GraphicsExample = "house"
	PieChart         GraphicsExample = "pie"
	TextScoreboard   GraphicsExample = "scoreboard"
	RoadMap          GraphicsExample = "roadmap"
	PatchworkQuilt   GraphicsExample = "quilt"
	Skyline          GraphicsExample = "skyline"
	Dashboard        GraphicsExample = "dashboard"
	ConfirmQuit      GraphicsExample = "confirm"
	ColoringBook     GraphicsExample = "coloring"
	TechnicalDrawing GraphicsExample = "technical"
	ArcadeTitle      GraphicsExample = "arcade"
	TileEditor       GraphicsExample = "tileeditor"
)

const (
	graphicsManifest        = "vendor/modules.txt"
	graphicsModule          = "github.com/cliffom/turbo-graphics"
	graphicsVendor          = "vendor/" + graphicsModule + "/"
	graphicsSpriteSource    = graphicsVendor + "sprite.go"
	graphicsPolygonSource   = graphicsVendor + "polygon.go"
	graphicsRoundedSource   = graphicsVendor + "rounded.go"
	graphicsArcSource       = graphicsVendor + "arc.go"
	graphicsTextSource      = graphicsVendor + "text.go"
	graphicsLineStyleSource = graphicsVendor + "line_style.go"
	graphicsFillStyleSource = graphicsVendor + "fill_style.go"
	graphicsPenSource       = graphicsVendor + "pen.go"
	graphicsBlitSource      = graphicsVendor + "internal/blit/blit.go"
	graphicsViewportSource  = graphicsVendor + "internal/viewport/viewport.go"
	graphicsCopyWorkers     = 4
	maxBundleBytes          = 16 << 20
	maxChecksumBytes        = 2*sha256.Size + 1 // Hex digest and optional newline.
	maxProjectBytes         = 64 << 20
)

// GraphicsProject holds a completed private copy until the editor accepts it.
type GraphicsProject struct {
	stage  string
	info   fs.FileInfo
	Target Target
	Main   Revision
}

// StageGraphics snapshots the bundle before unpacking. The caller must either
// publish or discard a successful result, including on late cancellation.
func StageGraphics(ctx context.Context, bundle, dir string, open []string, example GraphicsExample) (*GraphicsProject, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(dir); !errors.Is(err, fs.ErrNotExist) {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s already exists", filepath.Base(dir))
	}
	for _, name := range open {
		for parent := name; parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if strings.EqualFold(parent, dir) {
				return nil, fmt.Errorf("file already open • %s", filepath.Base(name))
			}
		}
	}
	archive, err := graphicsArchive(bundle)
	if err != nil {
		return nil, fmt.Errorf("graphics template unavailable • %w", err)
	}
	stage, err := os.MkdirTemp(filepath.Dir(dir), ".tgo-graphics-*")
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(stage)
	if err != nil {
		return nil, err
	}
	p := &GraphicsProject{stage: stage, info: info}
	if err := p.unpack(ctx, archive, dir, example); err != nil {
		p.Discard()
		return nil, err
	}
	return p, nil
}

func readBundleFile(path string, limit int64) ([]byte, error) {
	// Opening a named pipe would block cancellation and IDE shutdown.
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("%s is too large", filepath.Base(path))
	}
	return data, err
}

func graphicsArchive(path string) (*zip.Reader, error) {
	data, err := readBundleFile(path, maxBundleBytes)
	if err != nil {
		return nil, err
	}
	sum, err := readBundleFile(path+".sha256", maxChecksumBytes)
	if err != nil {
		return nil, err
	}
	if strings.TrimSuffix(string(sum), "\n") != fmt.Sprintf("%x", sha256.Sum256(data)) {
		return nil, errors.New("damaged bundle")
	}
	return zip.NewReader(bytes.NewReader(data), int64(len(data)))
}

func (p *GraphicsProject) unpack(ctx context.Context, archive *zip.Reader, dir string, example GraphicsExample) error {
	root, err := os.OpenRoot(p.stage)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	if err := copyGraphicsFiles(ctx, root, archive, example); err != nil {
		return err
	}
	for _, name := range []string{
		mainFile, "go.sum", graphicsManifest, graphicsVendor + "LICENSE",
		graphicsVendor + "canvas.go", graphicsVendor + "input.go",
		graphicsVendor + "shapes.go", graphicsSpriteSource, graphicsVendor + "window.go",
		graphicsPolygonSource, graphicsRoundedSource, graphicsArcSource,
		graphicsTextSource, graphicsLineStyleSource, graphicsFillStyleSource, graphicsPenSource,
		graphicsBlitSource, graphicsViewportSource,
	} {
		if info, err := root.Stat(name); err != nil || !info.Mode().IsRegular() {
			return fmt.Errorf("graphics template missing %s", name)
		}
	}
	manifest, err := root.ReadFile("go.mod")
	if err != nil {
		return err
	}
	line, _, _ := strings.Cut(string(manifest), "\n")
	module, ok := strings.CutPrefix(line, "module ")
	if !ok || module == "" {
		return errors.New("invalid graphics module")
	}
	p.Target = Target{Dir: dir, Root: dir, Mod: filepath.Join(dir, "go.mod"), ModulePath: module}
	p.Main, err = readSourceLimit(ctx, filepath.Join(p.stage, mainFile), maxProjectBytes)
	return err
}

// Overlap filesystem latency across the many small vendored files. Keep the
// queue unbuffered and join all writers before validating or discarding the tree.
func copyGraphicsFiles(ctx context.Context, root *os.Root, archive *zip.Reader, example GraphicsExample) error {
	const copyBufferBytes = 32 << 10
	type entry struct {
		file *zip.File
		name string
	}
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	files := make(chan entry)
	var wg sync.WaitGroup
	for range graphicsCopyWorkers {
		wg.Go(func() {
			buf := make([]byte, copyBufferBytes)
			for item := range files {
				if ctx.Err() != nil {
					return
				}
				if err := copyGraphicsFile(root, item.file, item.name, buf); err != nil {
					cancel(err)
					return
				}
			}
		})
	}

	remaining := int64(maxProjectBytes)
	const examples = "examples/"
	source := mainFile
	if example != GraphicsStarter {
		source = examples + string(example) + "/" + mainFile
	}
dispatch:
	for _, file := range archive.File {
		if ctx.Err() != nil {
			break
		}
		if !fs.ValidPath(file.Name) || !file.Mode().IsRegular() || file.UncompressedSize64 > uint64(remaining) {
			cancel(errors.New("invalid graphics template entry"))
			break
		}
		remaining -= int64(file.UncompressedSize64)
		name := file.Name
		if name == source {
			name = mainFile
		} else if name == mainFile || strings.HasPrefix(name, examples) {
			continue
		}
		select {
		case files <- entry{file, name}:
		case <-ctx.Done():
			break dispatch
		}
	}
	close(files)
	wg.Wait()
	return context.Cause(ctx)
}

func copyGraphicsFile(root *os.Root, file *zip.File, name string, buf []byte) error {
	src, err := file.Open()
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()
	if err := root.MkdirAll(filepath.Dir(name), 0755); err != nil {
		return err
	}
	dst, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return err
	}
	// Hide File.ReadFrom so CopyBuffer reuses the worker buffer for every entry.
	_, writeErr := io.CopyBuffer(struct{ io.Writer }{dst}, src, buf)
	return errors.Join(writeErr, dst.Close())
}

// Discard only removes our private staging directory, never the destination.
func (p *GraphicsProject) Discard() {
	if info, err := os.Lstat(p.stage); err == nil && os.SameFile(info, p.info) {
		_ = os.RemoveAll(p.stage)
	}
}

// Publish installs the entire tree in one rename without replacing an existing project.
func (p *GraphicsProject) Publish() error {
	if info, err := os.Lstat(p.stage); err != nil || !os.SameFile(info, p.info) {
		return errors.New("graphics project staging directory changed")
	}
	return publishDirectory(p.stage, p.Target.Dir)
}

package graphics

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"log"
	"os"
	"sync/atomic"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestInitialSize(t *testing.T) {
	for _, tt := range []struct{ canvas, want image.Point }{
		{image.Pt(640, 480), image.Pt(640, 480)},
		{image.Pt(4096, 4096), image.Pt(640, 640)},
		{image.Pt(2048, 512), image.Pt(1024, 256)},
		{image.Pt(512, 2048), image.Pt(160, 640)},
		{image.Pt(1, 4096), image.Pt(1, 640)},
	} {
		if got := initialSize(tt.canvas, 1280, 800); got != tt.want {
			t.Errorf("initial size for %v = %v, want %v", tt.canvas, got, tt.want)
		}
	}
}

func TestShow(t *testing.T) {
	startupError := errors.New("no display")
	for _, result := range []error{nil, startupError} {
		var started atomic.Bool
		c, err := New(640, 480)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		run := func(w *window) error {
			calls++
			for _, size := range [][2]int{{640, 480}, {1280, 960}, {800, 400}} {
				width, height := w.Layout(size[0], size[1])
				if width != 640 || height != 480 {
					t.Fatalf("layout = %d×%d", width, height)
				}
			}
			return result
		}
		if err := show(&Canvas{}, &started, run); err == nil {
			t.Fatal("accepted uninitialized canvas")
		}
		if err := show(c, &started, run); !errors.Is(err, result) {
			t.Fatalf("Show error = %v, want %v", err, result)
		}
		other, err := New(1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := show(other, &started, run); err == nil || calls != 1 {
			t.Fatalf("second Show error = %v, total runs = %d", err, calls)
		}
	}
}

// TestMain keeps the optional native check on the process's main thread.
// Ordinary test runs do not require a desktop or open a window.
func TestMain(m *testing.M) {
	if os.Getenv("TGO_TEST_GRAPHICS_WINDOW") == "1" {
		if err := checkWindow(); err != nil {
			log.Fatal(err)
		}
	}
	os.Exit(m.Run())
}

func checkWindow() error {
	c, err := New(640, 480)
	if err != nil {
		return err
	}
	for r := 20; r <= 200; r += 20 {
		c.Circle(320, 240, r, Yellow)
	}
	c.Pixel(0, 0, LightGreen)
	c.Text(10, 10, "Turbo Graphics", White)
	probe := &renderCheck{window: window{pixels: c.pixels}}
	if err := ebiten.RunGame(probe); err != nil {
		return err
	}
	if !probe.redrawn {
		return errors.New("window closed before a second draw")
	}
	return nil
}

type renderCheck struct {
	window
	drawn, redrawn bool
	err            error
}

func (p *renderCheck) Draw(dst *ebiten.Image) {
	p.window.Draw(dst)
	got := make([]byte, len(p.pixels.Pix))
	dst.ReadPixels(got)
	if !bytes.Equal(got, p.pixels.Pix) {
		p.err = fmt.Errorf("rendered pixels differ from canvas at %v", dst.Bounds())
	}
	p.redrawn, p.drawn = p.drawn, true
}

func (p *renderCheck) Update() error {
	if p.err != nil {
		return p.err
	}
	if p.redrawn {
		return ebiten.Termination
	}
	return nil
}

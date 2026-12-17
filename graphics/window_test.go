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
		if err := show(&Canvas{}, nil, &started, run); err == nil {
			t.Fatal("accepted uninitialized canvas")
		}
		if err := show(c, nil, &started, run); !errors.Is(err, result) {
			t.Fatalf("Show error = %v, want %v", err, result)
		}
		other, err := New(1, 1)
		if err != nil {
			t.Fatal(err)
		}
		if err := show(other, nil, &started, run); err == nil || calls != 1 {
			t.Fatalf("second Show error = %v, total runs = %d", err, calls)
		}
	}
}

func TestAnimate(t *testing.T) {
	c, err := New(12, 8)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Animate(nil); err == nil {
		t.Fatal("nil callback accepted")
	}
	var started atomic.Bool
	frames := 0
	next := func(in Input) bool {
		frames++
		if frames == 3 {
			return false
		}
		if frames == 2 {
			if c.GetPixel(3, 4) != Yellow {
				t.Fatal("lost retained drawing")
			}
			c.Clear(Black)
		}
		c.FillCircle(3*frames, 4, 2, Yellow)
		return true
	}
	failure := errors.New("backend stopped")
	run := func(w *window) error {
		for range 2 {
			if err := w.advance(true, sample{}); err != nil || !w.dirty {
				t.Fatal(err, w.dirty)
			}
			w.dirty = false
		}
		if c.GetPixel(3, 4) != Black || c.GetPixel(6, 4) != Yellow {
			t.Fatal("ball left a trail")
		}
		if err := w.advance(true, sample{}); !errors.Is(err, ebiten.Termination) || w.dirty {
			t.Fatal("unexpected final frame", err)
		}
		if err := w.advance(true, sample{}); !errors.Is(err, ebiten.Termination) || frames != 3 {
			t.Fatal("callback after termination", err, frames)
		}
		return failure
	}
	if err := show(c, next, &started, run); !errors.Is(err, failure) || frames != 3 {
		t.Fatal(err, frames)
	}
	if err := show(c, nil, &started, run); err == nil || frames != 3 {
		t.Fatal("second display attempt", err, frames)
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
	probe.next = func(Input) bool {
		c.Clear(Blue)
		probe.updates++
		c.FillCircle(100*probe.updates, 240, 20, Yellow)
		return true
	}
	ebiten.SetTPS(ebiten.SyncWithFPS)
	if err := ebiten.RunGame(probe); err != nil {
		return err
	}
	if probe.draws < checkDraws || probe.updates != checkDraws-staticDraws {
		return errors.New("window closed before all frames were checked")
	}
	return nil
}

const (
	staticDraws = 2
	checkDraws  = staticDraws + 2
)

type renderCheck struct {
	window
	draws, updates int
	err            error
}

func (p *renderCheck) Draw(dst *ebiten.Image) {
	p.window.Draw(dst)
	got := make([]byte, len(p.pixels.Pix))
	dst.ReadPixels(got)
	if !bytes.Equal(got, p.pixels.Pix) {
		p.err = fmt.Errorf("rendered pixels differ from canvas at %v", dst.Bounds())
	}
	p.draws++
}

func (p *renderCheck) Update() error {
	if p.err != nil {
		return p.err
	}
	if p.draws >= checkDraws {
		return ebiten.Termination
	}
	if p.draws >= staticDraws {
		return p.advance(true, sample{})
	}
	return nil
}

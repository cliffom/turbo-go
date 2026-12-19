package graphics

import (
	"image"
	"math"
	"sync/atomic"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

// Count the actual synchronization calls without starting a graphics driver.
func TestAnimationUploads(t *testing.T) {
	c, err := New(12, 8)
	if err != nil {
		t.Fatal(err)
	}
	alias := *c
	s, err := NewSprite([]string{" *"}, map[rune]Color{'*': Black})
	if err != nil {
		t.Fatal(err)
	}
	var started atomic.Bool
	var draw func()
	callbacks := 0
	next := func(Input) bool {
		callbacks++
		if draw != nil {
			draw()
		}
		return true
	}
	err = (WindowOptions{}).show(c, next, &started, func(w *window) error {
		creates, uploads := 0, 0
		create := func(src image.Image) *ebiten.Image {
			creates++
			if src != c.pixels {
				t.Fatal("created texture from a different canvas")
			}
			return new(ebiten.Image)
		}
		upload := func(dst *ebiten.Image, pix []byte) {
			uploads++
			if dst != w.frame || len(pix) != len(c.pixels.Pix) || &pix[0] != &c.pixels.Pix[0] {
				t.Fatal("wrong texture or pixel buffer")
			}
		}
		present := func(wantCreates, wantUploads int) {
			t.Helper()
			w.syncFrame(create, upload)
			if creates != wantCreates || uploads != wantUploads {
				t.Fatalf("after %d callbacks got %d creations and %d uploads, want %d and %d",
					callbacks, creates, uploads, wantCreates, wantUploads)
			}
		}
		update := func(f func()) {
			t.Helper()
			draw = f
			if err := w.advance(true, sample{}); err != nil {
				t.Fatal(err)
			}
		}

		present(1, 0)
		update(nil)
		present(1, 0)
		update(func() { c.Pixel(1, 1, White) })
		present(1, 1)
		update(nil)
		present(1, 1)
		update(func() {
			alias.Clear(Blue)
			alias.FillRectangle(0, 0, 3, 3, Red)
		})
		update(nil)
		if err := w.advance(false, sample{}); err != nil {
			t.Fatal(err)
		}
		update(nil)
		present(1, 2)
		present(1, 2)

		lateCopy := *c
		update(func() { lateCopy.Pixel(0, 0, Yellow) })
		present(1, 3)
		w.frame = nil
		present(2, 3)
		present(2, 3)
		update(func() { alias.DrawSprite(11, 0, s, 2) }) // Only the space is visible.
		present(2, 3)
		update(func() { alias.DrawSprite(9, 0, s, 2) })
		present(2, 4)
		var blank *Sprite
		update(func() {
			alias.ClearTransparent()
			blank = c.Sprite()
		})
		present(2, 5)
		update(func() { c.DrawSprite(0, 0, alias.Sprite(), 1) })
		present(2, 5)
		update(func() { alias.DrawSprite(1, 1, blank, 2) })
		present(2, 5)
		art := artCanvas(t, 2, 1)
		art.ClearTransparent()
		art.Pixel(1, 0, Black)
		update(func() { alias.DrawCanvas(11, 0, art, 2) })
		present(2, 5)
		update(func() { alias.DrawCanvas(9, 0, art, 2) })
		present(2, 6)
		if callbacks != 14 {
			t.Fatalf("got %d callbacks, want 14", callbacks)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// Exercise every public writer through a copy made before the first draw.
func TestCanvasWrites(t *testing.T) {
	s, err := NewSprite([]string{" *"}, map[rune]Color{'*': Black})
	if err != nil {
		t.Fatal(err)
	}
	blank, err := NewSprite([]string{" "}, nil)
	if err != nil {
		t.Fatal(err)
	}
	other, err := New(1, 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name  string
		draw  func(*Canvas)
		dirty bool
	}{
		{"clear", func(c *Canvas) { c.Clear(Blue) }, true},
		{"clear transparent", (*Canvas).ClearTransparent, true},
		{"snapshot", func(c *Canvas) { c.Sprite() }, false},
		{"pixel", func(c *Canvas) { c.Pixel(0, 0, Black) }, true},
		{"line", func(c *Canvas) { c.Line(-2, 1, 12, 5, White) }, true},
		{"rectangle", func(c *Canvas) { c.Rectangle(6, 8, 1, 0, White) }, true},
		{"fill rectangle", func(c *Canvas) { c.FillRectangle(7, 7, -1, -1, White) }, true},
		{"circle", func(c *Canvas) { c.Circle(4, 4, 3, White) }, true},
		{"fill circle", func(c *Canvas) { c.FillCircle(4, 4, 0, White) }, true},
		{"ellipse", func(c *Canvas) { c.Ellipse(4, 4, 2, 4, White) }, true},
		{"fill ellipse", func(c *Canvas) { c.FillEllipse(4, 4, 3, 2, White) }, true},
		{"flood fill", func(c *Canvas) { c.FloodFill(0, 0, White) }, true},
		{"text", func(c *Canvas) { c.Text(-2, 0, "Go", White) }, true},
		{"opaque black sprite", func(c *Canvas) { c.DrawSprite(0, 0, s, 1) }, true},
		{"transparent sprite", func(c *Canvas) { c.DrawSprite(0, 0, blank, 1) }, false},
		{"scaled black sprite", func(c *Canvas) { c.DrawSprite(8, 12, s, 4) }, true},
		{"scaled transparent sprite", func(c *Canvas) { c.DrawSprite(1, 1, blank, 2) }, false},
		{"clipped ink", func(c *Canvas) { c.DrawSprite(15, 0, s, 2) }, false},
		{"offscreen sprite", func(c *Canvas) { c.DrawSprite(math.MinInt, 0, s, 1) }, false},
		{"far sprite", func(c *Canvas) { c.DrawSprite(0, math.MaxInt, s, math.MaxInt) }, false},
		{"nil sprite", func(c *Canvas) { c.DrawSprite(0, 0, nil, 1) }, false},
		{"empty sprite", func(c *Canvas) { c.DrawSprite(0, 0, &Sprite{}, 1) }, false},
		{"zero scale", func(c *Canvas) { c.DrawSprite(0, 0, s, 0) }, false},
		{"negative scale", func(c *Canvas) { c.DrawSprite(0, 0, s, -1) }, false},
		{"read", func(c *Canvas) { c.GetPixel(0, 0) }, false},
		{"independent canvas", func(*Canvas) { other.Clear(White) }, false},
		{"clipped pixel", func(c *Canvas) { c.Pixel(-1, 0, White) }, false},
		{"clipped line", func(c *Canvas) { c.Line(0, -1, 10, -1, White) }, false},
		{"clipped rectangle", func(c *Canvas) { c.FillRectangle(-5, 0, -1, 2, White) }, false},
		{"invalid radius", func(c *Canvas) { c.Circle(4, 4, -1, White) }, false},
		{"outside seed", func(c *Canvas) { c.FloodFill(16, 0, White) }, false},
		{"same fill", func(c *Canvas) { c.FloodFill(0, 0, Black) }, false},
		{"empty text", func(c *Canvas) { c.Text(0, 0, "", White) }, false},
		{"clipped text", func(c *Canvas) { c.Text(-20, 0, "Go", White) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := New(16, 16)
			if err != nil {
				t.Fatal(err)
			}
			alias := *c
			c.state.dirty = false
			tc.draw(&alias)
			if c.state.dirty != tc.dirty {
				t.Fatalf("dirty = %t, want %t", c.state.dirty, tc.dirty)
			}
		})
	}
}

func TestPixelAndSyncAllocations(t *testing.T) {
	c, err := New(2, 2)
	if err != nil {
		t.Fatal(err)
	}
	w := window{canvas: *c, frame: new(ebiten.Image)}
	upload := func(*ebiten.Image, []byte) {}
	allocs := testing.AllocsPerRun(1000, func() {
		c.Pixel(1, 1, White)
		c.Pixel(1, 0, Blue)
		w.syncFrame(nil, upload)
		w.syncFrame(nil, upload)
	})
	if allocs != 0 {
		t.Fatalf("pixel writes and synchronization allocated %v objects, want zero", allocs)
	}
}

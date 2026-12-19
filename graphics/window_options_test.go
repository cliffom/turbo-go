package graphics

import (
	"bytes"
	"fmt"
	"image"
	"sync/atomic"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestWindowOptions(t *testing.T) {
	c := artCanvas(t, 384, 216)
	for _, next := range []func(Input) bool{nil, func(Input) bool { return true }} {
		for _, tc := range []struct {
			options WindowOptions
			title   string
		}{
			{WindowOptions{}, "Turbo Graphics"},
			{WindowOptions{Title: "Emberfall — Mosswood Pass", IntegerScale: true}, "Emberfall — Mosswood Pass"},
			{WindowOptions{Title: ""}, "Turbo Graphics"},
		} {
			var started atomic.Bool
			err := tc.options.show(c, next, &started, func(w *window) error {
				if w.options.Title != tc.title || w.options.IntegerScale != tc.options.IntegerScale || (w.next == nil) != (next == nil) {
					t.Fatalf("unexpected display options %+v", w.options)
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestIntegerScale(t *testing.T) {
	c := artCanvas(t, 384, 216)
	var in Input
	w := window{canvas: *c, options: WindowOptions{IntegerScale: true}, next: func(i Input) bool { in = i; return true }}
	for _, tc := range []struct {
		width, height, scale, left, top int
	}{
		{1152, 648, 3, 0, 0},
		{1280, 720, 3, 64, 36},
		{1151, 647, 2, 191, 107},
		{768, 432, 2, 0, 0},
		{384, 300, 1, 0, 42},
		{192, 120, fitToWindowScale, 0, 0},
		{1280, 215, fitToWindowScale, 0, 0},
		{1280, 720, 3, 64, 36},
	} {
		width, height := w.Layout(tc.width, tc.height)
		if w.view.scale != tc.scale || w.view.offset != image.Pt(tc.left, tc.top) {
			t.Fatalf("%+v gave %+v", tc, w.view)
		}
		// CursorPositionF supplies canvas coordinates on the fractional
		// fallback and window points for whole-number presentation.
		if tc.scale == fitToWindowScale {
			if width != 384 || height != 216 {
				t.Fatal("fallback lost aspect fit")
			}
		} else if width != tc.width || height != tc.height {
			t.Fatal("window coordinates lost")
		}
		scale := float64(max(1, tc.scale))
		left, top := float64(tc.left), float64(tc.top)
		right, bottom := left+384*scale, top+216*scale
		for _, p := range []struct {
			x, y   float64
			px, py int
			inside bool
		}{
			{left, top, 0, 0, true}, {right - .5, bottom - .5, 383, 215, true},
			{left, bottom - .5, 0, 215, true}, {right - .5, top, 383, 0, true},
			{left + scale, top + 2*scale, 1, 2, true},
			{left - .5, top, 0, 0, false}, {left, top - .5, 0, 0, false},
			{right, bottom - .5, 0, 0, false}, {right - .5, bottom, 0, 0, false},
		} {
			if err := w.advance(true, sample{x: p.x, y: p.y}); err != nil {
				t.Fatal(err)
			}
			if x, y, inside := in.MousePosition(); x != p.px || y != p.py || inside != p.inside {
				t.Fatalf("%+v at %+v got (%d,%d,%t)", tc, p, x, y, inside)
			}
		}
	}
	if snap := c.Sprite(); snap.Width() != 384 || snap.Height() != 216 {
		t.Fatal("resize changed snapshot dimensions")
	}
}

// Run on the native graphics driver during checkWindow. Compare the actual
// scaled texture against the extra DrawCanvas pass it replaces.
func checkIntegerScale() error {
	c, err := New(384, 216)
	if err != nil {
		return err
	}
	for y := range 216 {
		for x := y % 2; x < 384; x += 2 {
			c.Pixel(x, y, White)
		}
	}
	w := window{canvas: *c, options: WindowOptions{IntegerScale: true}}
	for _, tc := range []struct{ width, height, left, top, scale int }{
		{1152, 648, 0, 0, 3}, {1280, 720, 64, 36, 3}, {800, 480, 16, 24, 2},
	} {
		width, height := w.Layout(tc.width, tc.height)
		want, err := New(tc.width, tc.height)
		if err != nil {
			return err
		}
		want.ClearTransparent()
		want.DrawCanvas(tc.left, tc.top, c, tc.scale)
		dst := ebiten.NewImage(width, height)
		w.Draw(dst)
		got := make([]byte, width*height*pixelBytes)
		dst.ReadPixels(got)
		dst.Deallocate()
		if !bytes.Equal(got, want.pixels.Pix) {
			return fmt.Errorf("integer presentation differs from DrawCanvas at %dx%d", tc.width, tc.height)
		}
	}
	return nil
}

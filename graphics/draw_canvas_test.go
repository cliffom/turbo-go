package graphics

import (
	"bytes"
	"math"
	"testing"
)

func TestDrawCanvas(t *testing.T) {
	art := artCanvas(t, 5, 5)
	got, want := artCanvas(t, 22, 22), artCanvas(t, 22, 22)
	for _, ink := range []Color{RGB(23, 8, 211), Yellow} {
		art.ClearTransparent()
		art.Rectangle(1, 1, 3, 3, Black)
		art.Pixel(3, 1, ink)
		s := art.Sprite()
		before := bytes.Clone(art.pixels.Pix)
		for _, pending := range []bool{false, true} {
			art.state.dirty = pending
			for _, c := range []*Canvas{got, want} {
				c.ClearTransparent()
				if pending {
					c.Clear(ink)
					c.Line(0, 0, 21, 21, LightBlue)
				}
			}
			for scale := 1; scale <= 5; scale++ {
				// Overlap two copies, then cut through the outline at each edge and corner.
				for _, y := range []int{0, 2, -scale - 1, 21 - scale} {
					for _, x := range []int{0, 2, -scale - 1, 21 - scale} {
						got.state.dirty, want.state.dirty = false, false
						got.DrawCanvas(x, y, art, scale)
						want.DrawSprite(x, y, s, scale)
						if !bytes.Equal(got.pixels.Pix, want.pixels.Pix) || got.state.dirty != want.state.dirty {
							t.Fatalf("draw at (%d,%d) scale %d differs from snapshot", x, y, scale)
						}
					}
				}
			}
			if art.state.dirty != pending || !bytes.Equal(art.pixels.Pix, before) {
				t.Fatal("drawing changed source pixels or pending upload")
			}
		}
	}
}

func TestDrawCanvasOwnership(t *testing.T) {
	art, screen := artCanvas(t, 2, 1), artCanvas(t, 6, 1)
	art.ClearTransparent()
	art.Pixel(0, 0, Black)
	original := art.Sprite()
	screen.ClearTransparent()
	screen.DrawCanvas(0, 0, art, 1)
	art.ClearTransparent()
	art.Pixel(1, 0, Red)
	screen.DrawCanvas(2, 0, art, 1)
	art.Clear(White)
	screen.DrawSprite(4, 0, original, 1)
	want := artCanvas(t, 6, 1)
	want.ClearTransparent()
	want.Pixel(0, 0, Black)
	want.Pixel(3, 0, Red)
	want.Pixel(4, 0, Black)
	if !bytes.Equal(screen.pixels.Pix, want.pixels.Pix) {
		t.Fatalf("edits changed a prior draw or snapshot: %v", screen.pixels.Pix)
	}
}

func TestDrawCanvasNoWrite(t *testing.T) {
	c, art := artCanvas(t, 6, 6), artCanvas(t, 2, 2)
	c.Pixel(0, 0, Red)
	before := bytes.Clone(c.pixels.Pix)
	alias := *c
	for _, pending := range []bool{false, true} {
		c.state.dirty = pending
		art.ClearTransparent()
		c.DrawCanvas(0, 0, art, 2)
		art.Pixel(1, 1, White)
		c.DrawCanvas(5, 5, art, 2) // Only the transparent corner is visible.
		c.DrawCanvas(1, 1, nil, 1)
		c.DrawCanvas(1, 1, c, 1)
		c.DrawCanvas(1, 1, &alias, 2)
		c.DrawCanvas(1, 1, art, 0)
		c.DrawCanvas(1, 1, art, math.MinInt)
		c.DrawCanvas(math.MinInt, 0, art, 1)
		c.DrawCanvas(0, math.MaxInt, art, math.MaxInt)
		if c.state.dirty != pending || !bytes.Equal(c.pixels.Pix, before) {
			t.Fatal("no-op changed destination pixels or pending upload")
		}
	}
}

func TestDrawCanvasExtremeScale(t *testing.T) {
	c, art := artCanvas(t, 3, 3), artCanvas(t, 2, 2)
	art.ClearTransparent()
	art.Pixel(1, 1, Blue)
	c.state.dirty = false
	c.DrawCanvas(math.MinInt, math.MinInt, art, math.MaxInt)
	if !c.state.dirty {
		t.Fatal("missed visible write")
	}
	art.Pixel(0, 0, Black)
	c.DrawCanvas(1-math.MaxInt, 0, art, math.MaxInt)
	for y := range 3 {
		for x, ink := range []Color{Black, Blue, Blue} {
			if got := c.pixels.RGBAAt(x, y); got != ink.rgba() {
				t.Fatalf("(%d,%d) = %v, want %v", x, y, got, ink.rgba())
			}
		}
	}
}

// Use individual Pixel calls for clipping and scaling, independently of
// both draw methods. Check alpha as well as RGB, including the row padding
// on either side of offset draws.
func TestDrawPixels2x(t *testing.T) {
	const height = 4
	for width := 1; width <= 513; width++ {
		art := artCanvas(t, width, height)
		art.ClearTransparent()
		for x := range width {
			art.Pixel(x, 0, RGB(byte(x), 31, 243))
			// Successive groups of four cover all 16 alpha masks.
			if (x/4)&(1<<(x%4)) != 0 {
				art.Pixel(x, 1, Black)
			}
			if x%3 == 0 {
				art.Pixel(x, 2, RGB(7, byte(x), 85))
			}
		}
		art.state.dirty = false
		s := art.Sprite()
		before := bytes.Clone(s.pixels)
		for _, tc := range []struct{ x, y, extraW, extraH int }{
			{0, 0, 0, 0}, {1, 3, 1, 3}, {3, 1, 9, 4},
			{-1, -1, 0, 0}, {1, 1, 0, 0},
		} {
			w, h := 2*width+tc.extraW, 2*height+tc.extraH
			got, want := artCanvas(t, w, h), artCanvas(t, w, h)
			got.ClearTransparent()
			for y := range h {
				for x := y % 2; x < w; x += 2 {
					got.Pixel(x, y, Cyan)
				}
			}
			background := bytes.Clone(got.pixels.Pix)
			copy(want.pixels.Pix, background)
			want.state.dirty = false
			for y := range 2 * height {
				for x := range 2 * width {
					if art.pixels.RGBAAt(x/2, y/2).A != 0 {
						want.Pixel(tc.x+x, tc.y+y, art.GetPixel(x/2, y/2))
					}
				}
			}
			check := func(method string) {
				t.Helper()
				if !bytes.Equal(got.pixels.Pix, want.pixels.Pix) || got.state.dirty != want.state.dirty {
					t.Fatalf("%s width %d at (%d,%d) on %dx%d differs from reference", method, width, tc.x, tc.y, w, h)
				}
			}
			got.state.dirty = false
			got.DrawCanvas(tc.x, tc.y, art, 2)
			check("DrawCanvas")
			copy(got.pixels.Pix, background)
			got.state.dirty = false
			got.DrawSprite(tc.x, tc.y, s, 2)
			check("DrawSprite")
		}
		if art.state.dirty || !bytes.Equal(art.pixels.Pix, before) || !bytes.Equal(s.pixels, before) {
			t.Fatalf("drawing changed source at width %d", width)
		}
	}
}

func TestDrawPixels2xDirty(t *testing.T) {
	for width := minWidth2x; width < minWidth2x+4; width++ {
		art := artCanvas(t, width, 2)
		art.ClearTransparent()
		dst := artCanvas(t, 2*width, 4)
		dst.Clear(Yellow)
		before := bytes.Clone(dst.pixels.Pix)
		blank := art.Sprite()
		for _, pending := range []bool{false, true} {
			dst.state.dirty = pending
			dst.DrawCanvas(0, 0, art, 2)
			dst.DrawSprite(0, 0, blank, 2)
			if dst.state.dirty != pending || !bytes.Equal(dst.pixels.Pix, before) {
				t.Fatalf("transparent width %d changed pixels or pending upload", width)
			}
		}
		// Only the last pixel writes, including when it falls in the tail.
		art.Pixel(width-1, 1, Black)
		s := art.Sprite()
		dst.state.dirty = false
		dst.DrawCanvas(0, 0, art, 2)
		if !dst.state.dirty {
			t.Fatalf("DrawCanvas missed upload at width %d", width)
		}
		dst.state.dirty = false
		dst.DrawSprite(0, 0, s, 2)
		if !dst.state.dirty {
			t.Fatalf("DrawSprite missed upload at width %d", width)
		}
		if n := testing.AllocsPerRun(100, func() {
			dst.DrawCanvas(0, 0, art, 2)
			dst.DrawSprite(0, 0, s, 2)
		}); n != 0 {
			t.Fatalf("width %d allocated %g objects", width, n)
		}
	}
}

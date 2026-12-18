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

package graphics

import (
	"bytes"
	"image/color"
	"testing"
)

func artCanvas(t testing.TB, w, h int) *Canvas {
	t.Helper()
	c, err := New(w, h)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSpritePoses(t *testing.T) {
	c := artCanvas(t, 3, 2)
	black := Black.rgba()
	var gap color.RGBA
	check := func(s *Sprite, want ...color.RGBA) {
		t.Helper()
		var rgba []byte
		for _, v := range want {
			rgba = append(rgba, v.R, v.G, v.B, v.A)
		}
		if s.Width() != 3 || s.Height() != 2 || !bytes.Equal(s.pixels, rgba) {
			t.Fatalf("snapshot = %dx%d %v, want 3x2 %v", s.Width(), s.Height(), s.pixels, want)
		}
	}

	initial := c.Sprite()
	c.ClearTransparent()
	blank := c.Sprite()
	eye, err := NewSprite([]string{" # "}, map[rune]Color{'#': Black})
	if err != nil {
		t.Fatal(err)
	}
	c.Pixel(0, 0, Green)
	c.DrawSprite(0, 0, eye, 1)
	before := bytes.Clone(c.pixels.Pix)
	open := c.Sprite()
	if !c.state.dirty || !bytes.Equal(c.pixels.Pix, before) {
		t.Fatal("snapshot changed pending artwork")
	}
	c.ClearTransparent()
	c.Line(0, 1, 2, 1, White)
	closed := c.Sprite()
	c.Clear(Black)
	check(initial, black, black, black, black, black, black)
	check(blank, gap, gap, gap, gap, gap, gap)
	check(open, Green.rgba(), black, gap, gap, gap, gap)
	check(closed, gap, gap, gap, White.rgba(), White.rgba(), White.rgba())
	check(c.Sprite(), black, black, black, black, black, black)

	c.state.dirty = false
	c.DrawSprite(0, 0, blank, 1)
	c.DrawSprite(-2, 0, open, 1) // Only transparent cells intersect.
	if c.state.dirty {
		t.Fatal("transparent draws requested an upload")
	}
	c.DrawSprite(-1, 0, open, 1)
	if !c.state.dirty {
		t.Fatal("visible black write missed an upload")
	}
}

func TestTransparentFloodFill(t *testing.T) {
	c := artCanvas(t, 5, 3)
	c.ClearTransparent()
	c.Line(2, 0, 2, 2, Black)
	c.state.dirty = false
	c.FloodFill(-1, 0, Yellow)
	c.FloodFill(2, 0, Black)
	if c.state.dirty || c.GetPixel(0, 0) != Black || c.GetPixel(-1, 0) != Black {
		t.Fatal("unexpected write or RGB read")
	}
	c.FloodFill(0, 0, Blue)
	c.FloodFill(2, 1, Red)
	check := func(right color.RGBA) {
		t.Helper()
		for y := range 3 {
			for x, want := range []color.RGBA{Blue.rgba(), Blue.rgba(), Red.rgba(), right, right} {
				if got := c.pixels.RGBAAt(x, y); got != want {
					t.Fatalf("(%d,%d) = %v, want %v", x, y, got, want)
				}
			}
		}
	}
	check(color.RGBA{})
	c.state.dirty = false
	c.FloodFill(4, 2, Black)
	if !c.state.dirty {
		t.Fatal("filling transparency with black missed an upload")
	}
	check(Black.rgba())
}

func TestSnapshotDrawing(t *testing.T) {
	highlight := RGB(31, 71, 199)
	outline := func(c *Canvas, x, y int) {
		c.Rectangle(x+1, y+1, x+5, y+3, Black)
		c.FillRectangle(x+2, y+1, x+4, y+1, highlight)
		c.Pixel(x+2, y+1, White)
	}
	art := artCanvas(t, 7, 5)
	art.ClearTransparent()
	outline(art, 0, 0)
	s := art.Sprite()
	manual, err := NewSprite([]string{
		"       ",
		" #W++# ",
		" #   # ",
		" ##### ",
		"       ",
	}, map[rune]Color{'#': Black, 'W': White, '+': highlight})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(s.pixels, manual.pixels) {
		t.Fatal("snapshot differs from hand-authored pixels")
	}
	const w, h = 40, 28
	got, want := artCanvas(t, w, h), artCanvas(t, w, h)
	for _, base := range []Color{Blue, LightGreen} {
		for y := range h {
			for x := range w {
				ink := base
				if (x+y)%2 == 0 {
					ink = Yellow
				}
				got.Pixel(x, y, ink)
				want.Pixel(x, y, ink)
			}
		}
		for scale := 1; scale <= 5; scale++ {
			// Overlap two visible copies, then clip through ink on each edge.
			for _, pos := range [][2]int{{1, 1}, {3, 3}, {-scale - 1, 0}, {0, -scale - 1}, {w - scale - 1, 0}, {0, h - scale - 1}} {
				x, y := pos[0], pos[1]
				got.DrawSprite(x, y, s, scale)
				if scale == 1 {
					outline(want, x, y)
				} else {
					want.DrawSprite(x, y, manual, scale)
				}
				for py := range h {
					for px := range w {
						if got.GetPixel(px, py) != want.GetPixel(px, py) || got.pixels.RGBAAt(px, py) != want.pixels.RGBAAt(px, py) {
							t.Fatalf("scale %d at %v differs at (%d,%d)", scale, pos, px, py)
						}
					}
				}
			}
		}
	}
	if n := testing.AllocsPerRun(1000, func() {
		got.DrawSprite(0, 0, s, 2)
		got.DrawSprite(-3, 1, s, 4)
	}); n != 0 {
		t.Fatalf("drawing allocated %v objects", n)
	}
}

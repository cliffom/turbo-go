package graphics

import (
	"image"
	"image/color"
	"math"
	"testing"
)

func checkFill(t *testing.T, c *Canvas, area image.Rectangle, ink, background color.RGBA) {
	t.Helper()
	for y := range c.pixels.Rect.Dy() {
		for x := range c.pixels.Rect.Dx() {
			want := background
			if image.Pt(x, y).In(area) {
				want = ink
			}
			if got := c.pixels.RGBAAt(x, y); got != want {
				t.Fatalf("(%d,%d) = %v, want %v for %v over %v", x, y, got, want, ink, background)
			}
		}
	}
}

func TestFillRectangleRGBA(t *testing.T) {
	const width, height = 11, 7
	for _, tc := range []struct {
		name           string
		x0, y0, x1, y1 int
		want           image.Rectangle // visible area, exclusive maximum
	}{
		{"pixel", 10, 6, 10, 6, image.Rect(10, 6, 11, 7)},
		{"row", 10, 3, 0, 3, image.Rect(0, 3, 11, 4)},
		{"column", 4, 6, 4, 1, image.Rect(4, 1, 5, 7)},
		{"odd width", 8, 1, 2, 4, image.Rect(2, 1, 9, 5)},
		{"top left", -3, -2, 4, 2, image.Rect(0, 0, 5, 3)},
		{"bottom right", 6, math.MaxInt, math.MaxInt, 4, image.Rect(6, 4, 11, 7)},
		{"full", math.MaxInt, math.MinInt, math.MinInt, math.MaxInt, image.Rect(0, 0, width, height)},
		{"above", 0, -1, 7, math.MinInt, image.Rectangle{}},
		{"right", math.MaxInt, 1, width, 5, image.Rectangle{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := artCanvas(t, width, height)
			alias := *c
			fill := func(ink Color, background color.RGBA) {
				t.Helper()
				c.state.dirty = false
				alias.FillRectangle(tc.x0, tc.y0, tc.x1, tc.y1, ink)
				visible := !tc.want.Empty()
				if c.state.dirty != visible {
					t.Fatalf("dirty = %t for visible area %v", c.state.dirty, tc.want)
				}
				checkFill(t, c, tc.want, ink.rgba(), background)
			}
			for _, ink := range []Color{Black, RGB(19, 73, 211)} {
				c.ClearTransparent()
				fill(ink, color.RGBA{})
				c.Clear(Blue)
				fill(ink, Blue.rgba())
			}
		})
	}
}

func TestClearOpacity(t *testing.T) {
	c := artCanvas(t, 9, 5)
	alias := *c
	check := func(want color.RGBA) {
		t.Helper()
		if !c.state.dirty {
			t.Fatal("missing pending upload")
		}
		checkFill(t, c, c.pixels.Rect, want, color.RGBA{})
		c.state.dirty = false
	}
	check(Black.rgba())
	alias.Clear(RGB(1, 2, 3))
	check(color.RGBA{1, 2, 3, 255})
	alias.ClearTransparent()
	check(color.RGBA{})
	alias.Clear(Black)
	alias.FillRectangle(0, 5, 8, math.MaxInt, White) // Clipping must preserve the pending clear.
	check(Black.rgba())
}

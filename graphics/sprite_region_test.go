package graphics

import (
	"bytes"
	"image"
	"math"
	"testing"
)

func TestSpriteOrientations(t *testing.T) {
	palette := map[rune]Color{'R': Red, 'G': Green, 'B': Black, 'Y': Yellow, '#': White}
	pose := MustNewSprite([]string{" RG", "BY "}, palette)
	frame := image.Rect(3, 1, 6, 3)
	sheet := MustNewSprite([]string{"#########", "### RG###", "###BY ###", "#########"}, palette)
	snapshot := func(s *Sprite) *Sprite {
		c := artCanvas(t, s.Width(), s.Height())
		c.ClearTransparent()
		c.DrawSprite(0, 0, s, 1)
		return c.Sprite()
	}
	poses := []*Sprite{pose, snapshot(pose)}
	sheets := []*Sprite{sheet, snapshot(sheet)}
	got, want := artCanvas(t, 13, 10), artCanvas(t, 13, 10)
	for _, tc := range []struct {
		flip Flip
		rows []string
	}{
		{FlipNone, []string{" RG", "BY "}},
		{FlipHorizontal, []string{"GR ", " YB"}},
		{FlipVertical, []string{"BY ", " RG"}},
		{FlipHorizontal | FlipVertical, []string{" YB", "GR "}},
	} {
		tile := MustNewSprite(tc.rows, palette)
		for _, scale := range []int{1, 2, 3, 4, 5} {
			for _, y := range []int{-1, 0, 9} {
				for _, x := range []int{-1, 0, 12} {
					want.Clear(Cyan)
					want.state.dirty = false
					want.DrawSprite(x, y, tile, scale)
					check := func(kind string, draw func()) {
						t.Helper()
						got.Clear(Cyan)
						got.state.dirty = false
						draw()
						if !bytes.Equal(got.pixels.Pix, want.pixels.Pix) || got.state.dirty != want.state.dirty {
							t.Fatalf("%s flip %d scale %d at (%d,%d) differs from %q", kind, tc.flip, scale, x, y, tc.rows)
						}
					}
					for _, s := range poses {
						check("pose", func() { got.DrawSpriteFlipped(x, y, s, scale, tc.flip) })
					}
					for _, s := range sheets {
						check("sheet", func() { got.DrawSpriteRegion(x, y, s, frame, scale, tc.flip) })
					}
				}
			}
		}
	}
	got.ClearTransparent()
	got.DrawSprite(0, 0, pose, 1)
	want.ClearTransparent()
	want.DrawSprite(0, 0, MustNewSprite([]string{" RG", "BY "}, palette), 1)
	if !bytes.Equal(got.pixels.Pix, want.pixels.Pix) {
		t.Fatal("drawing a flipped pose changed the original")
	}
}

func TestSpriteRegionBounds(t *testing.T) {
	c := artCanvas(t, 4, 4)
	s := MustNewSprite([]string{"RG", "GB"}, map[rune]Color{'R': Red, 'G': Green, 'B': Blue})
	full := image.Rect(0, 0, 2, 2)
	before := bytes.Clone(c.pixels.Pix)
	for _, pending := range []bool{false, true} {
		c.state.dirty = pending
		for _, r := range []image.Rectangle{
			{}, {Min: full.Max, Max: full.Min}, image.Rect(1, 0, 1, 2),
			image.Rect(-1, 0, 1, 1), image.Rect(0, -1, 1, 1), image.Rect(0, 0, 3, 1),
			image.Rect(0, 0, 1, 3), image.Rect(math.MinInt, 0, math.MaxInt, 1),
		} {
			c.DrawSpriteRegion(0, 0, s, r, 1, FlipHorizontal)
		}
		for _, empty := range []*Sprite{nil, {}} {
			c.DrawSpriteRegion(0, 0, empty, full, 1, FlipVertical)
			c.DrawSpriteFlipped(0, 0, empty, 1, FlipVertical)
		}
		for _, scale := range []int{0, math.MinInt} {
			c.DrawSpriteRegion(0, 0, s, full, scale, FlipHorizontal)
			c.DrawSpriteFlipped(0, 0, s, scale, FlipHorizontal)
		}
		c.DrawSpriteRegion(math.MinInt, 0, s, full, 1, FlipHorizontal)
		c.DrawSpriteRegion(0, math.MinInt, s, full, 1, FlipVertical)
		if c.state.dirty != pending || !bytes.Equal(before, c.pixels.Pix) {
			t.Fatal("invalid draw changed pixels or upload state")
		}
	}
	c.DrawSpriteRegion(math.MinInt, math.MinInt, s, full, math.MaxInt, FlipHorizontal|FlipVertical)
	for y := range 4 {
		for x := range 4 {
			if c.GetPixel(x, y) != Red {
				t.Fatal("extreme scale selected wrong cell")
			}
		}
	}
}

func TestSpriteRegionStride(t *testing.T) {
	const width = minWidth2x + 1
	art := artCanvas(t, width+2, 4)
	art.Clear(White)
	art.FillRectangle(1, 1, width, 3, Red)
	art.Pixel(width, 3, Black)
	s := art.Sprite()
	frame := image.Rect(1, 1, width+1, 4)
	dst := artCanvas(t, 2*width, 6)
	dst.DrawSpriteRegion(0, 0, s, frame, 2, FlipNone)
	for y := range 6 {
		for x := range 2 * width {
			if dst.GetPixel(x, y) != art.GetPixel(1+x/2, 1+y/2) {
				t.Fatalf("wrong sheet pixel at (%d,%d)", x, y)
			}
		}
	}
	if n := testing.AllocsPerRun(100, func() {
		dst.DrawSpriteRegion(0, 0, s, frame, 2, FlipNone)
		dst.DrawSpriteRegion(-1, 0, s, frame, 3, FlipHorizontal)
		dst.DrawSpriteFlipped(0, 0, s, 1, FlipHorizontal|FlipVertical)
	}); n != 0 {
		t.Fatalf("sprite draws allocated %g times", n)
	}
}

func TestScrolledSpriteRegion(t *testing.T) {
	// Clip both axes on both sides of a flipped, offset region at 1×.
	art := artCanvas(t, 17, 11)
	for y := range 11 {
		for x := range 17 {
			art.Pixel(x, y, RGB(byte(x), byte(y), 1))
		}
	}
	strip := art.Sprite()
	frame := image.Rect(2, 1, 15, 10)
	dst := artCanvas(t, 5, 4)
	for offset := range 9 {
		dst.DrawSpriteRegion(-offset, -2, strip, frame, 1, FlipHorizontal|FlipVertical)
		for y := range 4 {
			for x := range 5 {
				if dst.GetPixel(x, y) != art.GetPixel(14-offset-x, 7-y) {
					t.Fatalf("scroll %d selected wrong pixel at (%d,%d)", offset, x, y)
				}
			}
		}
	}
}

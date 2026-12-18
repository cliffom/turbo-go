package graphics

import (
	"bytes"
	"testing"
)

// Compare all four channels, including the alpha byte GetPixel omits.
// Overlap draws on a varying background so transparent cells must preserve
// different pixels even within a single scaled row.
func TestSpritePixelBytes(t *testing.T) {
	// Every rune advances one pixel, including gaps and multibyte artwork.
	rows := []string{"RR █", " ██R", "█ RR"}
	palette := map[rune]Color{'R': RGB(1, 23, 245), '█': Black}
	s, err := NewSprite(rows, palette)
	if err != nil {
		t.Fatal(err)
	}
	for scale := 1; scale <= 5; scale++ {
		w, h := 1+s.Width()*scale, 1+s.Height()*scale
		got, err := New(w, h)
		if err != nil {
			t.Fatal(err)
		}
		want, err := New(w, h)
		if err != nil {
			t.Fatal(err)
		}
		for y := range h {
			for x := range w {
				ink := RGB(byte(x), byte(y), 128)
				got.Pixel(x, y, ink)
				want.Pixel(x, y, ink)
			}
		}
		// Offset one fits exactly. The last draw clips one pixel on both axes.
		for offset := range 3 {
			got.DrawSprite(offset, offset, s, scale)
			for y, row := range rows {
				for x, key := range []rune(row) {
					if ink, ok := palette[key]; ok {
						left, top := offset+x*scale, offset+y*scale
						want.FillRectangle(left, top, left+scale-1, top+scale-1, ink)
					}
				}
			}
			if !bytes.Equal(got.pixels.Pix, want.pixels.Pix) {
				t.Fatalf("RGBA mismatch at scale %d, offset %d", scale, offset)
			}
		}
	}
}

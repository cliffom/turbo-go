package graphics_test

import (
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

// Use the same canvas as BenchmarkFillRectangle and the Gotris replay.
const (
	benchWidth  = 900
	benchHeight = 612
)

func BenchmarkNewCanvas(b *testing.B) {
	// Keep the pixel buffer small so construction costs remain visible.
	for b.Loop() {
		if _, err := graphics.New(16, 16); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPixel(b *testing.B) {
	c := canvas(b, benchWidth, benchHeight)
	var ink graphics.Color
	for b.Loop() {
		ink++
		c.Pixel(10, 10, ink)
	}
	want := graphics.RGB(byte(ink>>16), byte(ink>>8), byte(ink))
	if got := c.GetPixel(10, 10); got != want {
		b.Fatalf("pixel = %06x, want %06x", got, want)
	}
}

func BenchmarkPixelClipped(b *testing.B) {
	c := canvas(b, benchWidth, benchHeight)
	for b.Loop() {
		c.Pixel(-1, 10, graphics.White)
	}
}

// One operation redraws the entire canvas through individual Pixel calls.
func BenchmarkPixelFrame(b *testing.B) {
	c := canvas(b, benchWidth, benchHeight)
	var ink graphics.Color
	for b.Loop() {
		ink++
		for y := range benchHeight {
			for x := range benchWidth {
				c.Pixel(x, y, ink+graphics.Color(x+y))
			}
		}
	}
}

func BenchmarkShapes(b *testing.B) {
	for _, tc := range []struct {
		name string
		draw func(*graphics.Canvas, graphics.Color)
	}{
		{"ShortLine", func(c *graphics.Canvas, ink graphics.Color) { c.Line(10, 10, 25, 18, ink) }},
		{"LongLine", func(c *graphics.Canvas, ink graphics.Color) { c.Line(0, 0, benchWidth-1, benchHeight-1, ink) }},
		{"Circle", func(c *graphics.Canvas, ink graphics.Color) { c.Circle(benchWidth/2, benchHeight/2, 100, ink) }},
		{"Ellipse", func(c *graphics.Canvas, ink graphics.Color) { c.Ellipse(benchWidth/2, benchHeight/2, 160, 80, ink) }},
		{"FillCircle", func(c *graphics.Canvas, ink graphics.Color) { c.FillCircle(benchWidth/2, benchHeight/2, 100, ink) }},
		{"FillEllipse", func(c *graphics.Canvas, ink graphics.Color) { c.FillEllipse(benchWidth/2, benchHeight/2, 160, 80, ink) }},
	} {
		b.Run(tc.name, func(b *testing.B) {
			c := canvas(b, benchWidth, benchHeight)
			var ink graphics.Color
			for b.Loop() {
				ink++
				tc.draw(c, ink)
			}
		})
	}
}

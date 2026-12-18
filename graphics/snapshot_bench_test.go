package graphics_test

import (
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

// Each operation handles one image. Build includes a fresh artwork canvas,
// a transparent clear, native drawing and capture. Capture alone reuses art.
func BenchmarkProceduralSprite(b *testing.B) {
	for _, tc := range []struct {
		name                 string
		width, height, scale int
		draw                 func(*graphics.Canvas, int)
	}{
		{"Tile", 16, 16, 1, drawTile},
		{"Planet", 105, 53, 1, drawPlanet},
		{"Title", 420, 60, 2, drawTitle},
	} {
		b.Run(tc.name, func(b *testing.B) {
			art := canvas(b, tc.width, tc.height)
			screen := canvas(b, spaceWidth, spaceHeight)
			b.Run("ClearTransparent", func(b *testing.B) {
				for b.Loop() {
					art.ClearTransparent()
				}
			})
			art.ClearTransparent()
			tc.draw(art, 1)
			s := art.Sprite()
			b.Run("Capture", func(b *testing.B) {
				for b.Loop() {
					_ = art.Sprite()
				}
			})
			b.Run("Build", func(b *testing.B) {
				for b.Loop() {
					c, err := graphics.New(tc.width, tc.height)
					if err != nil {
						b.Fatal(err)
					}
					c.ClearTransparent()
					tc.draw(c, 1)
					_ = c.Sprite()
				}
			})
			// Verify equivalent drawing before timing either path.
			screen.Clear(graphics.Magenta)
			screen.DrawSprite(0, 0, s, tc.scale)
			direct := canvas(b, spaceWidth, spaceHeight)
			direct.Clear(graphics.Magenta)
			tc.draw(direct, tc.scale)
			for y := range spaceHeight {
				for x := range spaceWidth {
					if screen.GetPixel(x, y) != direct.GetPixel(x, y) {
						b.Fatalf("different drawing at (%d,%d)", x, y)
					}
				}
			}
			b.Run("DrawSprite", func(b *testing.B) {
				for b.Loop() {
					screen.DrawSprite(0, 0, s, tc.scale)
				}
			})
			b.Run("Primitives", func(b *testing.B) {
				for b.Loop() {
					tc.draw(screen, tc.scale)
				}
			})
		})
	}
}

func drawTile(c *graphics.Canvas, _ int) {
	c.FillRectangle(1, 1, 14, 14, graphics.Blue)
	c.Rectangle(1, 1, 14, 14, graphics.Black)
	c.FillRectangle(2, 2, 12, 12, graphics.LightBlue)
	c.Line(2, 2, 12, 2, graphics.LightCyan)
	c.Line(2, 2, 2, 12, graphics.LightCyan)
	c.Pixel(3, 3, graphics.White)
}

func drawPlanet(c *graphics.Canvas, _ int) {
	c.Ellipse(52, 26, 51, 10, graphics.Cyan)
	for y := -25; y <= 25; y++ {
		for x := -25; x <= 25; x++ {
			if x*x+y*y <= 25*25 {
				c.Pixel(52+x, 26+y, graphics.RGB(55, byte(150-2*x-y), byte(200-x-y)))
			}
		}
	}
	c.Ellipse(52, 26, 49, 8, graphics.LightCyan)
}

// Four passes over block lettering, with holes in the O and P.
func drawTitle(c *graphics.Canvas, scale int) {
	// GOPHERS, one five-bit row at a time.
	letters := [...][7]byte{
		{14, 17, 16, 23, 17, 17, 14}, {14, 17, 17, 17, 17, 17, 14},
		{30, 17, 17, 30, 16, 16, 16}, {17, 17, 17, 31, 17, 17, 17},
		{31, 16, 16, 30, 16, 16, 31}, {30, 17, 17, 30, 20, 18, 17},
		{15, 16, 16, 14, 1, 1, 30},
	}
	for _, layer := range []struct {
		dx, dy, pad int
		ink         graphics.Color
	}{
		{0, 1, 3, graphics.Black},
		{0, 2, 1, graphics.Blue},
		{-1, -1, 1, graphics.White},
		{0, 0, 0, graphics.LightCyan},
	} {
		for i := range letters {
			for row, bits := range letters[i] {
				for col := range 5 {
					if bits&(16>>col) == 0 {
						continue
					}
					x, y := 10+60*i+8*col+layer.dx, 5+7*row+layer.dy
					c.FillRectangle((x-layer.pad)*scale, (y-layer.pad)*scale,
						(x+8+layer.pad)*scale-1, (y+7+layer.pad)*scale-1, layer.ink)
				}
			}
		}
	}
}

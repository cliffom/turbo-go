package graphics_test

import (
	"fmt"
	"image"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

// One operation draws four rows of nine 13×9 sprites, as in Space Gophers.
var benchSpriteRows = []string{
	"    +   +    ",
	"   +++++++   ",
	"  +*******+  ",
	" +**oo*oo**+ ",
	" ***oo*oo*** ",
	"  *********  ",
	"   +++++++   ",
	"   +     +   ",
	"  ++     ++  ",
}

var benchSpritePalette = map[rune]graphics.Color{
	'+': graphics.LightGreen, '*': graphics.Green, 'o': graphics.Black,
}

func BenchmarkNewSprite(b *testing.B) {
	for b.Loop() {
		if _, err := graphics.NewSprite(benchSpriteRows, benchSpritePalette); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkMustNewSprite(b *testing.B) {
	for b.Loop() {
		graphics.MustNewSprite(benchSpriteRows, benchSpritePalette)
	}
}

func BenchmarkSpriteBatch(b *testing.B) {
	const rows, columns = 4, 9
	s := sprite(b, benchSpriteRows, benchSpritePalette)
	// Resolve the same artwork before timing either path.
	type cell struct {
		x, y int
		ink  graphics.Color
	}
	var cells []cell
	for y, row := range benchSpriteRows {
		for x, r := range row {
			if ink, ok := benchSpritePalette[r]; ok {
				cells = append(cells, cell{x, y, ink})
			}
		}
	}
	for _, scale := range []int{1, 2, 4} {
		for _, draw := range []struct {
			name string
			run  func(*graphics.Canvas, int, int)
		}{
			{"DrawSprite", func(c *graphics.Canvas, x, y int) {
				c.DrawSprite(x, y, s, scale)
			}},
			{"FillRectangle", func(c *graphics.Canvas, x, y int) {
				for _, cell := range cells {
					left, top := x+cell.x*scale, y+cell.y*scale
					c.FillRectangle(left, top, left+scale-1, top+scale-1, cell.ink)
				}
			}},
		} {
			b.Run(fmt.Sprintf("%dx/%s", scale, draw.name), func(b *testing.B) {
				c := canvas(b, benchWidth, benchHeight)
				for b.Loop() {
					for row := range rows {
						for col := range columns {
							draw.run(c, col*benchWidth/columns, row*benchHeight/rows)
						}
					}
				}
			})
		}
	}
}

// Unlike the cell-by-cell reference above, these Space Gophers workloads
// layer a few large rectangles. Use the same layers to build the artwork
// once, outside the timed loop. Coordinates are relative to each sprite.
type spriteBox struct {
	x, y, w, h int
	ink        graphics.Color
}

func layeredSprite(b *testing.B, w, h int, boxes []spriteBox) *graphics.Sprite {
	b.Helper()
	grid := make([][]rune, h)
	for y := range grid {
		grid[y] = []rune(strings.Repeat(" ", w))
	}
	palette := make(map[rune]graphics.Color)
	for i, box := range boxes {
		key := 'A' + rune(i)
		palette[key] = box.ink
		for y := range box.h {
			for x := range box.w {
				grid[box.y+y][box.x+x] = key
			}
		}
	}
	rows := make([]string, h)
	for y := range rows {
		rows[y] = string(grid[y])
	}
	return sprite(b, rows, palette)
}

const (
	spaceWidth, spaceHeight = 960, 720

	benchInk  graphics.Color = 0x090b24
	benchIce  graphics.Color = 0xeaffff
	benchAqua graphics.Color = 0x55f6ed
	benchGold graphics.Color = 0xffce42
)

func drawBoxes2x(c *graphics.Canvas, x, y int, boxes []spriteBox) {
	for _, box := range boxes {
		left, top := x+2*box.x, y+2*box.y
		c.FillRectangle(left, top, left+2*box.w-1, top+2*box.h-1, box.ink)
	}
}

// Isolate the 31×18 hull. The animated exhaust is common to both versions.
func BenchmarkShip(b *testing.B) {
	const trim graphics.Color = 0xff7839
	boxes := []spriteBox{
		{3, 3, 5, 15, benchInk}, {4, 4, 3, 12, trim}, {4, 3, 3, 3, benchIce},
		{0, 11, 3, 6, trim}, {8, 0, 4, 4, benchAqua},
		{23, 3, 5, 15, benchInk}, {24, 4, 3, 12, trim}, {24, 3, 3, 3, benchIce},
		{28, 11, 3, 6, trim}, {18, 0, 4, 4, benchAqua},
		{9, 2, 13, 13, 0x38c8dd}, {10, 3, 5, 5, benchIce}, {16, 3, 5, 5, benchIce},
		{12, 4, 2, 3, benchInk}, {17, 4, 2, 3, benchInk},
		{13, 8, 5, 2, benchGold}, {14, 8, 3, 1, benchInk},
		{3, 12, 25, 5, 0x5175ae}, {3, 11, 25, 3, benchIce},
		{9, 13, 13, 5, trim}, {11, 15, 9, 2, benchInk}, {13, 15, 5, 1, benchGold},
	}
	hull := layeredSprite(b, 31, 18, boxes)
	c := canvas(b, spaceWidth, spaceHeight)
	b.Run("DrawSprite", func(b *testing.B) {
		for b.Loop() {
			c.DrawSprite(450, 600, hull, 2)
		}
	})
	b.Run("FillRectangle", func(b *testing.B) {
		for b.Loop() {
			drawBoxes2x(c, 450, 600, boxes)
		}
	})
}

func BenchmarkProjectileBatch(b *testing.B) {
	laser := func(beam graphics.Color) []spriteBox {
		return []spriteBox{{0, 1, 5, 10, benchInk}, {1, 2, 3, 8, beam}, {2, 0, 1, 7, benchIce}}
	}
	normal, charged := laser(benchGold), laser(benchAqua)
	enemy := []spriteBox{
		{0, 0, 7, 12, benchInk}, {1, 1, 5, 8, 0xc2204b}, {2, 2, 3, 9, 0xff6570},
		{3, 4, 1, 6, benchIce}, {1, 7, 5, 1, benchGold},
	}
	normalLaser := layeredSprite(b, 5, 11, normal)
	chargedLaser := layeredSprite(b, 5, 11, charged)
	shot := layeredSprite(b, 7, 12, enemy)
	c := canvas(b, spaceWidth, spaceHeight)
	b.Run("DrawSprite", func(b *testing.B) {
		for b.Loop() {
			c.DrawSprite(356, 380, normalLaser, 2)
			c.DrawSprite(436, 420, chargedLaser, 2)
			c.DrawSprite(594, 270, shot, 2)
		}
	})
	b.Run("FillRectangle", func(b *testing.B) {
		for b.Loop() {
			drawBoxes2x(c, 356, 380, normal)
			drawBoxes2x(c, 436, 420, charged)
			drawBoxes2x(c, 594, 270, enemy)
		}
	})
}

func BenchmarkSpriteCoverage(b *testing.B) {
	const side = 32
	for _, tc := range []struct {
		name, pattern string
		x, y, scale   int
	}{
		{"Dense2x", "+*o+", 0, 0, 2},
		{"Dense3x", "+*o+", 0, 0, 3},
		{"Dense5x", "+*o+", 0, 0, 5},
		{"Sparse2x", "+               ", 0, 0, 2},
		{"Clipped2x", "+*o+", -15, -9, 2},
	} {
		b.Run(tc.name, func(b *testing.B) {
			rows := make([]string, side)
			for i := range rows {
				rows[i] = strings.Repeat(tc.pattern, side/len(tc.pattern))
			}
			s := sprite(b, rows, benchSpritePalette)
			c := canvas(b, tc.scale*side, tc.scale*side)
			for b.Loop() {
				c.DrawSprite(tc.x, tc.y, s, tc.scale)
			}
		})
	}
}

// Scroll a row across both edges of a 384-pixel playfield. Compare the
// same artwork stored alone and in the middle of a three-frame sheet.
func BenchmarkSpriteRow(b *testing.B) {
	rows := make([]string, len(benchSpriteRows))
	for i, row := range benchSpriteRows {
		rows[i] = strings.Repeat(row, 3)
	}
	sheet := sprite(b, rows, benchSpritePalette)
	s := sprite(b, benchSpriteRows, benchSpritePalette)
	frame := image.Rect(s.Width(), 0, 2*s.Width(), s.Height())
	const width = 384
	for _, scale := range []int{1, 2, 3} {
		c := canvas(b, width, s.Height()*scale)
		step := s.Width() * scale
		for _, tc := range []struct {
			name string
			draw func(int)
		}{
			{"Whole", func(x int) { c.DrawSprite(x, 0, s, scale) }},
			{"Flipped", func(x int) { c.DrawSpriteFlipped(x, 0, s, scale, graphics.FlipHorizontal) }},
			{"Region", func(x int) { c.DrawSpriteRegion(x, 0, sheet, frame, scale, graphics.FlipNone) }},
			{"RegionFlipped", func(x int) { c.DrawSpriteRegion(x, 0, sheet, frame, scale, graphics.FlipHorizontal) }},
		} {
			b.Run(fmt.Sprintf("%dx/%s", scale, tc.name), func(b *testing.B) {
				offset := 0
				for b.Loop() {
					for x := -offset; x < width; x += step {
						tc.draw(x)
					}
					offset = (offset + 1) % step
				}
			})
		}
	}
}

// Emberfall scrolls long, partially transparent layers at native resolution.
// Both edges clip on most frames, even when the player moves by just one pixel.
func BenchmarkSpriteStrip(b *testing.B) {
	const width, height = 384, 216
	art := canvas(b, 4*width, height)
	art.ClearTransparent()
	for x := range 4 * width {
		art.Line(x, height/2+x%32, x, height-1, graphics.Green)
	}
	strip := art.Sprite()
	screen := canvas(b, width, height)
	x := 0
	for b.Loop() {
		screen.DrawSprite(-x, 0, strip, 1)
		x = (x + 1) % (strip.Width() - width)
	}
}

package graphics_test

import (
	"fmt"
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

// Command drawsprites takes two snapshots of a tile on a checkerboard.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	art, err := graphics.New(16, 16)
	if err != nil {
		log.Fatal(err)
	}
	art.ClearTransparent()
	art.Rectangle(1, 1, 14, 14, graphics.Black)
	art.Rectangle(2, 2, 13, 13, graphics.LightCyan)
	outline := art.Sprite()

	// Fill the center. The first snapshot keeps its transparent hole.
	art.FillRectangle(3, 3, 12, 12, graphics.Blue)
	art.FillRectangle(3, 3, 11, 11, graphics.LightBlue)
	art.Line(3, 3, 10, 3, graphics.White)
	art.Pixel(3, 4, graphics.White)
	tile := art.Sprite()

	const width, height = 640, 320
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}
	const square = 16
	screen.Clear(graphics.RGB(48, 44, 74))
	for y := 0; y < height; y += square {
		for x := 0; x < width; x += square {
			if (x/square+y/square)%2 == 0 {
				screen.FillRectangle(x, y, x+square-1, y+square-1, graphics.RGB(92, 79, 118))
			}
		}
	}

	for column, scale := range []int{1, 2, 4, 8} {
		x := 80 + column*160 - tile.Width()*scale/2
		half := tile.Height() * scale / 2
		screen.DrawSprite(x, 80-half, outline, scale)
		screen.DrawSprite(x, 240-half, tile, scale)
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

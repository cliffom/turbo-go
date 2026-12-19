// Command sprites draws the same creature in two palettes at four scales.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	const width, height = 640, 320
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}
	const tile = 16
	screen.Clear(graphics.RGB(26, 31, 55))
	for y := 0; y < height; y += tile {
		for x := 0; x < width; x += tile {
			if (x/tile+y/tile)%2 == 0 {
				screen.FillRectangle(x, y, x+tile-1, y+tile-1, graphics.RGB(48, 55, 85))
			}
		}
	}

	// Every space lets the checkerboard show through.
	art := []string{
		"  +     +  ",
		"   +   +   ",
		"  +++++++  ",
		" +**+++**+ ",
		"++*#*+*#*++",
		"+ +++++++ +",
		"  +  #  +  ",
		"  ++   ++  ",
	}
	// Build one sprite per shell color and reuse it at every scale.
	for row, shell := range []graphics.Color{graphics.LightGreen, graphics.LightMagenta} {
		bug := graphics.MustNewSprite(art, map[rune]graphics.Color{
			'+': shell, '*': graphics.White, '#': graphics.Black,
		})
		for column, scale := range []int{1, 2, 4, 8} {
			screen.DrawSprite(32+column*144, 48+row*144, bug, scale)
		}
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

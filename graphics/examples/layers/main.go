// Command layers draws a garden from one snapshot and a changing canvas.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	const width = 640
	screen, err := graphics.New(width, 320)
	if err != nil {
		log.Fatal(err)
	}
	art, err := graphics.New(48, 64)
	if err != nil {
		log.Fatal(err)
	}
	flower(art, graphics.Yellow)
	original := art.Sprite()

	frame := 0
	err = screen.Animate(func(graphics.Input) bool {
		// Redraw the small canvas only when the petals change color.
		const season = 90
		colors := [...]graphics.Color{graphics.LightRed, graphics.LightMagenta, graphics.White}
		if frame%season == 0 {
			flower(art, colors[frame/season%len(colors)])
		}

		screen.Clear(graphics.LightCyan)
		screen.FillRectangle(0, 264, width-1, 319, graphics.Green)
		screen.DrawSprite(32, 72, original, 3)
		screen.DrawCanvas(240, 72, art, 3)
		screen.DrawCanvas(432, 136, art, 2)
		screen.DrawCanvas(536, 200, art, 1)
		screen.Text(76, 280, "Snapshot", graphics.White)
		screen.Text(280, 280, "Canvas", graphics.White)

		// A bee flies across the flowers every frame.
		x := frame % width
		screen.FillEllipse(x, 108, 6, 5, graphics.White)
		screen.FillEllipse(x, 116, 10, 7, graphics.Black)
		screen.FillRectangle(x-4, 110, x, 122, graphics.Yellow)
		screen.Pixel(x+6, 114, graphics.White)
		frame++
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}

func flower(art *graphics.Canvas, petals graphics.Color) {
	art.ClearTransparent()
	art.FillRectangle(22, 24, 25, 63, graphics.Green)
	art.FillEllipse(15, 48, 8, 4, graphics.Green)
	art.FillEllipse(32, 54, 8, 4, graphics.Green)
	art.FillCircle(24, 12, 9, petals)
	art.FillCircle(24, 32, 9, petals)
	art.FillCircle(14, 22, 9, petals)
	art.FillCircle(34, 22, 9, petals)
	art.FillCircle(24, 22, 7, graphics.Brown)
}

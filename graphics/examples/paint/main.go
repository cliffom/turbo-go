// Command paint draws with the arrow keys or a left drag.
// Press Space once per color change, C to clear and Escape to exit.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	const width, height = 640, 480
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}
	colors := []graphics.Color{graphics.Yellow, graphics.LightCyan, graphics.LightRed, graphics.LightGreen}
	ink := 0
	x, y := width/2, height/2
	dragging := false
	err = screen.Animate(func(in graphics.Input) bool {
		if in.KeyPressed(graphics.KeyC) {
			screen.Clear(graphics.Black)
		}
		if in.KeyPressed(graphics.KeySpace) {
			ink = (ink + 1) % len(colors)
		}
		mx, my, inside := in.MousePosition()
		if inside && in.MouseDown(graphics.MouseLeft) {
			if dragging && !in.MousePressed(graphics.MouseLeft) {
				screen.Line(x, y, mx, my, colors[ink])
			}
			x, y = mx, my
			dragging = true
		} else {
			dragging = false
			if in.KeyDown(graphics.KeyLeft) {
				x = max(0, x-1)
			}
			if in.KeyDown(graphics.KeyRight) {
				x = min(width-1, x+1)
			}
			if in.KeyDown(graphics.KeyUp) {
				y = max(0, y-1)
			}
			if in.KeyDown(graphics.KeyDown) {
				y = min(height-1, y+1)
			}
		}
		screen.FillCircle(x, y, 2, colors[ink])
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}

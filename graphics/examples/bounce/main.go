// Command bounce moves a ball one step per frame. Press Escape to close.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

const (
	width  = 640
	height = 480
	radius = 16
)

func main() {
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}

	x, y := width/2, height/2
	dx, dy := 3, 2
	err = screen.Animate(func(in graphics.Input) bool {
		screen.Clear(graphics.Black)
		screen.FillCircle(x, y, radius, graphics.Yellow)
		x, dx = step(x, dx, width)
		y, dy = step(y, dy, height)
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Touch the last visible pixel before reversing direction.
func step(position, velocity, size int) (int, int) {
	position += velocity
	if position <= radius {
		return radius, -velocity
	}
	if position >= size-1-radius {
		return size - 1 - radius, -velocity
	}
	return position, velocity
}

// Command lines draws a new arrangement of colored lines on every run.
package main

import (
	"log"
	"math/rand/v2"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	const width, height = 640, 480
	screen, err := graphics.New(width, height)
	if err != nil {
		log.Fatal(err)
	}
	const count = 100
	inks := []graphics.Color{graphics.LightBlue, graphics.LightCyan, graphics.LightMagenta, graphics.Yellow}
	for range count {
		ink := inks[rand.IntN(len(inks))]
		screen.Line(rand.IntN(width), rand.IntN(height), rand.IntN(width), rand.IntN(height), ink)
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

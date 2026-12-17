// Command mandelbrot colors each point by how quickly its orbit escapes.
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
	const limit = 100
	for y := range height {
		for x := range width {
			// Equal spacing on both axes keeps the round bulbs circular.
			c := complex(float64(x-width/2)/200-0.6, float64(y-height/2)/200)
			var z complex128
			for n := range limit {
				z = z*z + c
				if real(z)*real(z)+imag(z)*imag(z) > 4 {
					screen.Pixel(x, y, graphics.RGB(uint8(n*6), uint8(n*13), uint8(64+n*21)))
					break
				}
			}
		}
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

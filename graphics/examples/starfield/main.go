// Command starfield projects stars onto the canvas as they approach.
package main

import (
	"log"
	"math/rand/v2"

	"github.com/cliffom/turbo-go/graphics"
)

type star struct{ x, y, depth float64 }

func distantStar() star {
	return star{rand.Float64()*640 - 320, rand.Float64()*480 - 240, 1}
}

func main() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		log.Fatal(err)
	}
	stars := make([]star, 450)
	for i := range stars {
		stars[i] = distantStar()
		stars[i].depth = rand.Float64()
	}
	const speed = 0.007
	err = screen.Animate(func(graphics.Input) bool {
		screen.Clear(graphics.RGB(4, 6, 24))
		for i := range stars {
			s := &stars[i]
			s.depth -= speed
			if s.depth <= 0.01 {
				*s = distantStar()
			}
			x, y := 320+int(s.x/s.depth), 240+int(s.y/s.depth)
			if x < 0 || x >= 640 || y < 0 || y >= 480 {
				*s = distantStar()
				continue
			}
			light := uint8(65 + 190*(1-s.depth))
			screen.FillCircle(x, y, int(3*(1-s.depth)), graphics.RGB(light, light, 255))
		}
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}

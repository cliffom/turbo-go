// Command circles draws ten yellow rings in a standalone window.
package main

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

func main() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		log.Fatal(err)
	}
	radius := 20
	for radius <= 200 {
		screen.Circle(320, 240, radius, graphics.Yellow)
		radius += 20
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

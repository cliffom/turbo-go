// Command drawing displays a yellow circle. Try graphics.LightCyan instead.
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

	screen.Circle(320, 240, 100, graphics.Yellow)

	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

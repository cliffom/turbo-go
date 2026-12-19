// Command drawing shows a yellow circle. Try graphics.LightCyan.
package main

import (
	"log"

	graphics "github.com/cliffom/turbo-graphics"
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

package graphics_test

import (
	"log"

	"github.com/cliffom/turbo-go/graphics"
)

// Run this example from main. Escape closes the window.
func ExampleCanvas_Show() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		log.Fatal(err)
	}
	screen.Circle(320, 240, 100, graphics.Yellow)
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

// Drag to paint, press Space to clear and press Enter to finish.
func ExampleCanvas_Animate() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		log.Fatal(err)
	}
	err = screen.Animate(func(in graphics.Input) bool {
		if in.KeyPressed(graphics.KeySpace) {
			screen.Clear(graphics.Black)
		}
		if x, y, inside := in.MousePosition(); inside && in.MouseDown(graphics.MouseLeft) {
			screen.FillCircle(x, y, 3, graphics.LightCyan)
		}
		return !in.KeyPressed(graphics.KeyEnter)
	})
	if err != nil {
		log.Fatal(err)
	}
}

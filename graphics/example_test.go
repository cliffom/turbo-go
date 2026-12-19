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

// Hold left or right to move. Tap the bottom face button or Space to
// switch colors once, even if you keep holding the button.
func ExampleInput_Gamepad() {
	screen, err := graphics.New(320, 200)
	if err != nil {
		log.Fatal(err)
	}
	x := 160
	ink, next := graphics.Yellow, graphics.LightCyan
	err = screen.Animate(func(in graphics.Input) bool {
		pad := in.Gamepad()
		axis, _ := pad.LeftStick()
		if in.KeyDown(graphics.KeyLeft) || pad.Down(graphics.ButtonDPadLeft) || axis < -0.35 {
			x--
		}
		if in.KeyDown(graphics.KeyRight) || pad.Down(graphics.ButtonDPadRight) || axis > 0.35 {
			x++
		}
		x = max(10, min(309, x))
		if in.KeyPressed(graphics.KeySpace) || pad.Pressed(graphics.ButtonSouth) {
			ink, next = next, ink
		}
		screen.Clear(graphics.Black)
		screen.FillCircle(x, 100, 10, ink)
		return true
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Command palette labels the sixteen VGA colors in palette order.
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
	swatches := []struct {
		name  string
		color graphics.Color
	}{
		{"Black", graphics.Black}, {"Blue", graphics.Blue}, {"Green", graphics.Green}, {"Cyan", graphics.Cyan},
		{"Red", graphics.Red}, {"Magenta", graphics.Magenta}, {"Brown", graphics.Brown}, {"LightGray", graphics.LightGray},
		{"DarkGray", graphics.DarkGray}, {"LightBlue", graphics.LightBlue}, {"LightGreen", graphics.LightGreen}, {"LightCyan", graphics.LightCyan},
		{"LightRed", graphics.LightRed}, {"LightMagenta", graphics.LightMagenta}, {"Yellow", graphics.Yellow}, {"White", graphics.White},
	}
	screen.Clear(graphics.RGB(22, 25, 42))
	const gap = 8
	for i, swatch := range swatches {
		x, y := i%4*160, i/4*120
		screen.FillRectangle(x+gap, y+gap, x+159-gap, y+91, swatch.color)
		screen.Text(x+gap, y+98, swatch.name, graphics.White)
	}
	if err := screen.Show(); err != nil {
		log.Fatal(err)
	}
}

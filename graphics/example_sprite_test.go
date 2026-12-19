package graphics_test

import (
	"fmt"

	"github.com/cliffom/turbo-go/graphics"
)

// Build the creature once, before main runs.
var creature = graphics.MustNewSprite([]string{
	"  GGG  ",
	" GGGGG ",
	" GWGWG ",
	" GGGGG ",
	" G   G ",
}, map[rune]graphics.Color{
	'G': graphics.LightGreen,
	'W': graphics.White,
})

func ExampleMustNewSprite() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		panic(err)
	}
	screen.DrawSprite(100, 80, creature, 4)
	fmt.Println(creature.Width(), creature.Height())
	// Output: 7 5
}

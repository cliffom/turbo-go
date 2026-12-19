package graphics_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

func Example() {
	screen, err := graphics.New(640, 480)
	if err != nil {
		panic(err)
	}
	screen.Clear(graphics.Blue)
	screen.Pixel(0, 0, graphics.White)
	screen.Line(0, 1, 639, 1, graphics.Cyan)
	screen.Rectangle(10, 10, 629, 469, graphics.LightBlue)
	screen.FillRectangle(12, 12, 627, 467, graphics.Black)
	screen.Circle(320, 240, 100, graphics.Yellow)
	screen.FloodFill(320, 240, graphics.Red)
	screen.FillCircle(320, 240, 20, graphics.White)
	screen.Ellipse(320, 240, 200, 120, graphics.LightGreen)
	screen.FillEllipse(320, 240, 15, 10, graphics.RGB(255, 128, 0))
	screen.Text(20, 20, "Hello, Turbo Go!", graphics.White)
	fmt.Printf("%06x\n", screen.GetPixel(320, 240))
	// Output: ff8000
}

func canvas(t testing.TB, width, height int) *graphics.Canvas {
	t.Helper()
	c, err := graphics.New(width, height)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func pixel(t *testing.T, c *graphics.Canvas, x, y int, want graphics.Color) {
	t.Helper()
	if got := c.GetPixel(x, y); got != want {
		t.Fatalf("pixel (%d,%d) = %06x, want %06x", x, y, got, want)
	}
}

func TestCanvasSize(t *testing.T) {
	for _, n := range []int{-1, 0, graphics.MaxDimension + 1, math.MaxInt} {
		if c, err := graphics.New(n, 1); err == nil || c != nil {
			t.Errorf("accepted width %d", n)
		}
		if c, err := graphics.New(1, n); err == nil || c != nil {
			t.Errorf("accepted height %d", n)
		}
	}
	c := canvas(t, graphics.MaxDimension, 1)
	pixel(t, c, 0, 0, graphics.Black)
	c.Clear(graphics.White)
	pixel(t, c, graphics.MaxDimension-1, 0, graphics.White)
	pixel(t, c, graphics.MaxDimension, 0, graphics.Black)
}

func TestPaletteAndBounds(t *testing.T) {
	inks := []graphics.Color{
		graphics.Black, graphics.Blue, graphics.Green, graphics.Cyan,
		graphics.Red, graphics.Magenta, graphics.Brown, graphics.LightGray,
		graphics.DarkGray, graphics.LightBlue, graphics.LightGreen, graphics.LightCyan,
		graphics.LightRed, graphics.LightMagenta, graphics.Yellow, graphics.White,
		graphics.RGB(12, 34, 56),
	}
	want := []graphics.Color{
		0x000000, 0x0000aa, 0x00aa00, 0x00aaaa,
		0xaa0000, 0xaa00aa, 0xaa5500, 0xaaaaaa,
		0x555555, 0x5555ff, 0x55ff55, 0x55ffff,
		0xff5555, 0xff55ff, 0xffff55, 0xffffff, 0x0c2238,
	}
	c := canvas(t, len(inks), 2)
	for x, ink := range inks {
		c.Pixel(x, 1, ink)
	}
	c.Pixel(-1, 1, graphics.Red)
	c.Pixel(len(inks), 0, graphics.Red)
	for x, color := range want {
		pixel(t, c, x, 1, color)
		pixel(t, c, x, 0, graphics.Black)
	}
	c.Clear(graphics.Brown)
	for x := range inks {
		pixel(t, c, x, 1, graphics.Brown)
	}
	pixel(t, c, -1, 0, graphics.Black)
	pixel(t, c, 0, 2, graphics.Black)
}

func TestShapes(t *testing.T) {
	for _, tt := range []struct {
		name string
		draw func(*graphics.Canvas)
		rows []string
	}{
		{"point", func(c *graphics.Canvas) { c.Line(1, 1, 1, 1, graphics.White) }, []string{"...", ".#.", "..."}},
		{"reversed steep", func(c *graphics.Canvas) { c.Line(0, 4, 2, 0, graphics.White) }, []string{"..#", "..#", ".#.", ".#.", "#.."}},
		{"clipped slope", func(c *graphics.Canvas) { c.Line(-2, -1, 6, 3, graphics.White) }, []string{"#....", ".##..", "...##"}},
		{"long diagonal", func(c *graphics.Canvas) {
			c.Line(-graphics.MaxCoordinate, -graphics.MaxCoordinate, graphics.MaxCoordinate, graphics.MaxCoordinate, graphics.White)
		}, []string{"#..", ".#.", "..#"}},
		{"box", func(c *graphics.Canvas) { c.Rectangle(2, 2, -1, 0, graphics.White) }, []string{"###.", "..#.", "###."}},
		{"solid box", func(c *graphics.Canvas) { c.FillRectangle(1, math.MaxInt, math.MinInt, 1, graphics.White) }, []string{"...", "##.", "##."}},
		{"circle", func(c *graphics.Canvas) { c.Circle(2, 2, 2, graphics.White) }, []string{".###.", "#...#", "#...#", "#...#", ".###."}},
		{"solid clipped circle", func(c *graphics.Canvas) { c.FillCircle(0, 0, 2, graphics.White) }, []string{"###", "###", "##."}},
		{"ellipse", func(c *graphics.Canvas) { c.Ellipse(3, 2, 3, 2, graphics.White) }, []string{"..###..", "##...##", "#.....#", "##...##", "..###.."}},
		{"solid ellipse", func(c *graphics.Canvas) { c.FillEllipse(3, 2, 3, 2, graphics.White) }, []string{"..###..", "#######", "#######", "#######", "..###.."}},
		{"flat", func(c *graphics.Canvas) { c.Ellipse(1, 1, 2, 0, graphics.White); c.Circle(0, 0, 0, graphics.White) }, []string{"#..", "###", "..."}},
		{"invalid", func(c *graphics.Canvas) {
			c.Circle(1, 1, -1, graphics.White)
			c.FillEllipse(1, 1, -2, 2, graphics.White)
			c.Line(math.MinInt, 0, 2, 0, graphics.White)
			c.FillCircle(1, 1, math.MaxInt, graphics.White)
		}, []string{"...", "...", "..."}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := canvas(t, len(tt.rows[0]), len(tt.rows))
			tt.draw(c)
			for y, row := range tt.rows {
				for x, ch := range row {
					want := graphics.Black
					if ch == '#' {
						want = graphics.White
					}
					pixel(t, c, x, y, want)
				}
			}
		})
	}
}

func TestFillRectangleAllocations(t *testing.T) {
	c := canvas(t, 24, 24)
	var ink graphics.Color
	allocs := testing.AllocsPerRun(1000, func() {
		ink++
		c.FillRectangle(0, 0, 23, 23, ink)
	})
	pixel(t, c, 23, 23, ink)
	if allocs != 0 {
		t.Fatalf("FillRectangle allocated %v objects per call, want zero", allocs)
	}
}

func TestClearAllocations(t *testing.T) {
	c := canvas(t, 24, 24)
	var ink graphics.Color
	allocs := testing.AllocsPerRun(1000, func() {
		ink++
		c.Clear(ink)
	})
	pixel(t, c, 23, 23, ink)
	if allocs != 0 {
		t.Fatalf("Clear allocated %v objects per call, want zero", allocs)
	}
}

func TestFillRectangleIndependentCanvases(t *testing.T) {
	for _, ink := range []graphics.Color{graphics.LightRed, graphics.LightGreen} {
		t.Run(fmt.Sprintf("%06x", ink), func(t *testing.T) {
			t.Parallel()
			c := canvas(t, 4, 4)
			c.FillRectangle(5, 5, 1, 1, ink)
			alias := *c
			alias.FillRectangle(1, 1, 1, 1, graphics.Blue)
			pixel(t, c, 0, 1, graphics.Black)
			pixel(t, c, 1, 1, graphics.Blue)
			pixel(t, c, 3, 3, ink)
		})
	}
}

const skyBandHeight = 8

func BenchmarkFillRectangle(b *testing.B) {
	bench := func(width, height, w, h int) {
		b.Run(fmt.Sprintf("%dx%d", w, h), func(b *testing.B) {
			c := canvas(b, width, height)
			var ink graphics.Color
			for b.Loop() {
				ink++
				c.FillRectangle(0, 0, w-1, h-1, ink)
			}
		})
	}
	bench(benchWidth, benchHeight, 24, 24)
	bench(benchWidth, benchHeight, benchWidth, benchHeight)
	bench(spaceWidth, spaceHeight, spaceWidth, 1)
	bench(spaceWidth, spaceHeight, spaceWidth, skyBandHeight)
	bench(spaceWidth, spaceHeight, 2, 25)
	bench(spaceWidth, spaceHeight, 4, 4)
	bench(spaceWidth, spaceHeight, spaceWidth, spaceHeight)
}

func BenchmarkClear(b *testing.B) {
	c := canvas(b, spaceWidth, spaceHeight)
	var ink graphics.Color
	for b.Loop() {
		ink++
		c.Clear(ink)
	}
}

// One operation repaints all 90 bands of the Space Gophers sky.
func BenchmarkSkyGradient(b *testing.B) {
	c := canvas(b, spaceWidth, spaceHeight)
	for b.Loop() {
		ink := benchInk
		for y := 0; y < spaceHeight; y += skyBandHeight {
			c.FillRectangle(0, y, spaceWidth-1, y+skyBandHeight-1, ink)
			ink++
		}
	}
}

func TestRings(t *testing.T) {
	c := canvas(t, 640, 480)
	for r := 20; r <= 200; r += 20 {
		c.Circle(320, 240, r, graphics.Yellow)
	}
	for x := 0; x < 640; x++ {
		want := graphics.Black
		if x >= 120 && x <= 520 && x != 320 && x%20 == 0 {
			want = graphics.Yellow
		}
		pixel(t, c, x, 240, want)
	}
}

func TestFloodFill(t *testing.T) {
	c := canvas(t, 5, 5)
	c.Rectangle(0, 0, 4, 4, graphics.Green)
	c.Pixel(0, 0, graphics.Black)
	c.FloodFill(2, 2, graphics.Blue)
	c.FloodFill(2, 2, graphics.Blue)
	c.FloodFill(-1, 0, graphics.Red)
	pixel(t, c, 0, 0, graphics.Black)
	pixel(t, c, 0, 1, graphics.Green)
	pixel(t, c, 1, 1, graphics.Blue)
	pixel(t, c, 3, 3, graphics.Blue)
	c.Clear(graphics.Black)
	c.FloodFill(0, 0, graphics.White)
	pixel(t, c, 4, 4, graphics.White)
}

func TestBitmapText(t *testing.T) {
	c := canvas(t, 14, 13)
	c.Clear(graphics.Blue)
	c.Text(0, 0, "!!", graphics.White)
	for y := range 13 {
		for x := range 14 {
			want := graphics.Blue
			if x%7 == 3 && (y >= 2 && y <= 8 || y == 10) {
				want = graphics.White
			}
			pixel(t, c, x, y, want)
		}
	}
	c.Text(-3, -2, "!", graphics.Red)
	pixel(t, c, 0, 0, graphics.Red)
	c.Text(math.MaxInt, 0, "!", graphics.Red)
	c.Text(0, math.MinInt, "!", graphics.Red)
	pixel(t, c, 3, 2, graphics.White)
}

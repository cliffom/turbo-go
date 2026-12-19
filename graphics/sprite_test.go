package graphics_test

import (
	"math"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

func sprite(t testing.TB, rows []string, palette map[rune]graphics.Color) *graphics.Sprite {
	t.Helper()
	s, err := graphics.NewSprite(rows, palette)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSpriteValidation(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows []string
		want string
	}{
		{"empty", nil, "height"},
		{"zero width", []string{""}, "row 1"},
		{"too wide", []string{strings.Repeat("█", graphics.MaxDimension+1)}, "row 1"},
		{"too tall", make([]string, graphics.MaxDimension+1), "height"},
		{"short", []string{" █", "█"}, "row 2, column 2"},
		{"long", []string{"█", "   "}, "row 2, column 2"},
		{"unknown", []string{"  ", "█○"}, "row 2, column 2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			palette := map[rune]graphics.Color{'█': graphics.Black}
			s, err := graphics.NewSprite(tc.rows, palette)
			if s != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got sprite %p, error %v, want nil and %q", s, err, tc.want)
			}
			defer func() {
				got := recover()
				if e, ok := got.(error); !ok || e.Error() != err.Error() {
					t.Fatalf("MustNewSprite panic = %T %v, want error %q", got, got, err)
				}
			}()
			graphics.MustNewSprite(tc.rows, palette)
		})
	}
	if s, err := graphics.NewSprite([]string{" "}, map[rune]graphics.Color{' ': graphics.Black}); s != nil || err == nil {
		t.Fatal("accepted a palette entry for space")
	}
	wide := sprite(t, []string{strings.Repeat("█", graphics.MaxDimension)}, map[rune]graphics.Color{'█': graphics.White})
	tall := sprite(t, strings.Split(strings.Repeat(" ", graphics.MaxDimension), ""), nil)
	if wide.Width() != graphics.MaxDimension || tall.Height() != graphics.MaxDimension {
		t.Fatal("truncated maximum dimensions")
	}
}

func TestSpriteMarginsAndOwnership(t *testing.T) {
	rows := []string{"    ", " █○ ", "    "}
	custom := graphics.RGB(1, 2, 3)
	palette := map[rune]graphics.Color{'█': graphics.Black, '○': custom}
	s := sprite(t, rows, palette)
	must := graphics.MustNewSprite(rows, palette)
	rows[1] = "    "
	clear(palette)
	checkSpriteMargins(t, s, custom)
	checkSpriteMargins(t, must, custom)
}

func checkSpriteMargins(t *testing.T, s *graphics.Sprite, custom graphics.Color) {
	t.Helper()
	if s.Width() != 4 || s.Height() != 3 {
		t.Fatalf("got %d×%d, want 4×3", s.Width(), s.Height())
	}
	c := canvas(t, 6, 3)
	c.Clear(graphics.Blue)
	c.DrawSprite(0, 0, s, 1)
	c.DrawSprite(1, 0, s, 1)
	for y := range 3 {
		for x := range 6 {
			want := graphics.Blue
			if y == 1 {
				switch x {
				case 1, 2:
					want = graphics.Black
				case 3:
					want = custom
				}
			}
			pixel(t, c, x, y, want)
		}
	}
}

func TestSpriteClipping(t *testing.T) {
	rows := []string{"RG ", " B ", " GB"}
	palette := map[rune]graphics.Color{'R': graphics.Red, 'G': graphics.Green, 'B': graphics.Black}
	s := sprite(t, rows, palette)
	const size = 7
	c := canvas(t, size, size)
	// Compare every destination pixel to inverse mapping, including partial
	// cells, hidden margins, all four corners and fully offscreen positions.
	for _, scale := range []int{1, 2, 3, 8} {
		for y := -s.Height() * scale; y <= size; y++ {
			for x := -s.Width() * scale; x <= size; x++ {
				c.Clear(graphics.Cyan)
				c.DrawSprite(x, y, s, scale)
				for py := range size {
					for px := range size {
						want := graphics.Cyan
						i, j := (px-x)/scale, (py-y)/scale
						if px >= x && py >= y && i < s.Width() && j < s.Height() {
							if ink, ok := palette[rune(rows[j][i])]; ok {
								want = ink
							}
						}
						if got := c.GetPixel(px, py); got != want {
							t.Fatalf("anchor (%d,%d) scale %d pixel (%d,%d) = %06x, want %06x", x, y, scale, px, py, got, want)
						}
					}
				}
			}
		}
	}
}

func TestSpriteExtremeScale(t *testing.T) {
	s := sprite(t, []string{"RG", "GB"}, map[rune]graphics.Color{'R': graphics.Red, 'G': graphics.Green, 'B': graphics.Blue})
	c := canvas(t, 3, 3)
	c.DrawSprite(math.MinInt, math.MinInt, s, math.MaxInt)
	pixel(t, c, 0, 0, graphics.Blue)
	pixel(t, c, 2, 2, graphics.Blue)
	c.DrawSprite(1, 1, s, math.MaxInt)
	pixel(t, c, 0, 0, graphics.Blue)
	pixel(t, c, 2, 2, graphics.Red)
	c.DrawSprite(1-math.MaxInt, 0, s, math.MaxInt)
	pixel(t, c, 0, 2, graphics.Red)
	pixel(t, c, 1, 2, graphics.Green)
}

func TestSpriteDrawAllocations(t *testing.T) {
	c := canvas(t, 20, 20)
	s := sprite(t, []string{" *", "* "}, map[rune]graphics.Color{'*': graphics.Yellow})
	if n := testing.AllocsPerRun(1000, func() {
		for scale := 1; scale <= 5; scale++ {
			c.DrawSprite(1, 1, s, scale)
		}
		c.DrawSprite(-1, -1, s, 3)
	}); n != 0 {
		t.Fatalf("sprite draws allocated %g times", n)
	}
}

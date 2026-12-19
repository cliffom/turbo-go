package graphics_test

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/cliffom/turbo-go/graphics"
)

const (
	mountainScale  = 2
	mountainWidth  = spaceWidth / mountainScale
	mountainHeight = 74
	mountainY      = 524
	rearTicks      = 45
	frontTicks     = 19
	scrollCycle    = rearTicks * frontTicks
)

type mountainView struct {
	rear, front int
}

func viewAt(tick int) mountainView {
	return mountainView{tick / rearTicks, tick / frontTicks}
}

// Use the same stepped silhouettes and broken highlights at both resolutions.
func (v mountainView) draw(c *graphics.Canvas, top, scale int) {
	ridge := func(offset, base int, rock, light graphics.Color) {
		for x := 0; x < mountainWidth; x += 2 {
			u := x + offset
			peak := func(period int) int {
				d := u%period - period/2
				return max(d, -d) / 2
			}
			h := peak(126) + peak(54) + peak(22)
			y := base - h + (u*13%7)/3
			highlight := 1
			if u%126 >= 63 {
				highlight += (h * 2 / 3) * (u%16 + 8) / 23
			}
			column := func(start, end int, ink graphics.Color) {
				c.FillRectangle(x*scale, top+start*scale, (x+2)*scale-1, top+end*scale-1, ink)
			}
			column(y, mountainHeight, rock)
			column(y, y+highlight, light)
			if u%8 < 4 {
				column(y+highlight+2, y+highlight+4, light)
			}
		}
	}
	ridge(v.rear, 49, graphics.Blue, graphics.LightBlue)
	ridge(v.front+101, 67, graphics.Black, graphics.Blue)
}

type mountains struct {
	art       *graphics.Canvas
	snapshot  *graphics.Sprite
	view      mountainView
	refreshes int
}

func (m *mountains) refresh(view mountainView, snapshot bool) {
	m.refreshes++
	m.view = view
	m.art.ClearTransparent()
	view.draw(m.art, 0, 1)
	if snapshot {
		m.snapshot = m.art.Sprite()
	}
}

func (m *mountains) draw(screen *graphics.Canvas, tick int) {
	view := viewAt(tick)
	if m.art == nil {
		view.draw(screen, mountainY, mountainScale)
		return
	}
	if m.view != view {
		m.refresh(view, m.snapshot != nil)
	}
	if m.snapshot != nil {
		screen.DrawSprite(0, mountainY, m.snapshot, mountainScale)
	} else {
		screen.DrawCanvas(0, mountainY, m.art, mountainScale)
	}
}

// Start with the cached view at start and count only the following 855 draws.
func (m *mountains) scroll(screen *graphics.Canvas, start int) int {
	before := m.refreshes
	for tick := start + 1; tick <= start+scrollCycle; tick++ {
		m.draw(screen, tick)
	}
	return m.refreshes - before
}

func TestMountainDrawing(t *testing.T) {
	var direct mountains
	cached := mountains{art: canvas(t, mountainWidth, mountainHeight)}
	cached.refresh(viewAt(0), false)
	got, want := canvas(t, spaceWidth, spaceHeight), canvas(t, spaceWidth, spaceHeight)
	for _, tick := range []int{0, 1, frontTicks, rearTicks, scrollCycle} {
		background := graphics.Color(tick) + graphics.LightRed
		got.Clear(background)
		want.Clear(background)
		direct.draw(want, tick)
		cached.draw(got, tick)
		for y := mountainY; y < spaceHeight; y++ {
			for x := range spaceWidth {
				if got.GetPixel(x, y) != want.GetPixel(x, y) {
					t.Fatalf("tick %d at (%d,%d) differs from direct drawing", tick, x, y)
				}
			}
		}
	}
	// AllocsPerRun warms up once. Continue scrolling across that boundary
	// so the measured cycle doesn't include a refresh to rewind to tick zero.
	cached.draw(got, 0)
	tick, refreshes := 0, 0
	if n := testing.AllocsPerRun(1, func() {
		refreshes = cached.scroll(got, tick)
		tick += scrollCycle
	}); n != 0 {
		t.Fatalf("scrolling allocated %g objects", n)
	}
	// The rear moves 19 times and the front 45, sharing the last refresh.
	if refreshes != 63 {
		t.Fatalf("got %d refreshes in %d ticks, want 63", refreshes, scrollCycle)
	}
}

func BenchmarkMountains(b *testing.B) {
	for _, path := range []struct {
		name             string
		cached, snapshot bool
	}{
		{"Direct", false, false},
		{"Sprite", true, true},
		{"Canvas", true, false},
	} {
		b.Run(path.name, func(b *testing.B) {
			var m mountains
			if path.cached {
				b.Run("Setup", func(b *testing.B) {
					for b.Loop() {
						art, err := graphics.New(mountainWidth, mountainHeight)
						if err != nil {
							b.Fatal(err)
						}
						m.art = art
						m.refresh(viewAt(0), path.snapshot)
					}
				})
				m.art = canvas(b, mountainWidth, mountainHeight)
				m.refresh(viewAt(0), path.snapshot)
			}
			screen := canvas(b, spaceWidth, spaceHeight)
			for _, tc := range []struct {
				name string
				step int
			}{
				{"Still", 0}, {"Scrolling", 1}, {"Refresh", frontTicks},
			} {
				b.Run(tc.name, func(b *testing.B) {
					m.draw(screen, 0)
					tick := 0
					for b.Loop() {
						tick += tc.step
						m.draw(screen, tick)
					}
				})
			}
			b.Run("FullCycle", func(b *testing.B) {
				refreshes := 0
				for b.Loop() {
					b.StopTimer()
					m.draw(screen, 0)
					b.StartTimer()
					refreshes += m.scroll(screen, 0)
				}
				b.ReportMetric(float64(refreshes)/float64(b.N), "refreshes/op")
			})
		})
	}
}

func BenchmarkDrawCanvas(b *testing.B) {
	compare := func(name string, screen, art *graphics.Canvas, x, y, scale int) {
		s := art.Sprite()
		b.Run(fmt.Sprintf("%s/%dx", name, scale), func(b *testing.B) {
			b.Run("Sprite", func(b *testing.B) {
				for b.Loop() {
					screen.DrawSprite(x, y, s, scale)
				}
			})
			b.Run("Canvas", func(b *testing.B) {
				for b.Loop() {
					screen.DrawCanvas(x, y, art, scale)
				}
			})
		})
	}
	for _, tc := range []struct {
		name                string
		side, spacing, x, y int
	}{
		{"Small", 5, 1, 0, 0},
		{"Dense", 32, 1, 0, 0},
		{"Sparse", 32, 16, 0, 0},
		{"Clipped", 32, 1, -15, -9},
	} {
		art := canvas(b, tc.side, tc.side)
		art.ClearTransparent()
		for y := range tc.side {
			for x := 0; x < tc.side; x += tc.spacing {
				art.Pixel(x, y, graphics.Yellow)
			}
		}
		for scale := 1; scale <= 4; scale++ {
			screen := canvas(b, tc.side*scale, tc.side*scale)
			compare(tc.name, screen, art, tc.x, tc.y, scale)
		}
	}

	screen := canvas(b, spaceWidth, spaceHeight)
	m := mountains{art: canvas(b, mountainWidth, mountainHeight)}
	m.refresh(viewAt(0), false)
	compare("Mountain", screen, m.art, 0, mountainY, mountainScale)

	// The same mask is used for both methods, outside the timed loop.
	masked := func(name string, w, h int, visible func(x, y int) bool) {
		art := canvas(b, w, h)
		art.ClearTransparent()
		for y := range h {
			for x := range w {
				if visible(x, y) {
					art.Pixel(x, y, graphics.Green)
				}
			}
		}
		compare(name, screen, art, 1, 1, 2)
	}

	// A shelter with an open arch and scattered holes from damage.
	rng := rand.New(rand.NewPCG(1, 2))
	masked("Shelter", 48, 24, func(x, y int) bool {
		return (y < 14 || x < 14 || x >= 34) && rng.IntN(5) != 0
	})
	masked("Transparent", mountainWidth-1, mountainHeight, func(int, int) bool { return false })
	masked("Checkerboard", mountainWidth-1, mountainHeight, func(x, y int) bool { return (x+y)%2 == 0 })

	// Exercise partial groups on both narrow and mountain-sized rows.
	irregular := func(int, int) bool { return rng.IntN(2) == 0 }
	masked("Irregular", mountainWidth-1, mountainHeight, irregular)
	for _, width := range []int{3, 4, 7, 8, 11, 12, 13, 14, 15, 16, 19} {
		masked(fmt.Sprintf("Width%d", width), width, 12, irregular)
		masked(fmt.Sprintf("Sparse%d", width), width, 12, func(x, y int) bool { return x == 0 })
	}
}

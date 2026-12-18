package graphics_test

import (
	"fmt"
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
	art      *graphics.Canvas
	snapshot *graphics.Sprite
	view     mountainView
}

func (m *mountains) refresh(view mountainView, snapshot bool) {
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
	// Count a whole cycle as one operation so periodic allocations cannot round down.
	if n := testing.AllocsPerRun(1, func() {
		cached.draw(got, 0)
		for tick := 1; tick <= scrollCycle; tick++ {
			cached.draw(got, tick)
		}
	}); n != 0 {
		t.Fatalf("scrolling allocated %g objects", n)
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
				for b.Loop() {
					b.StopTimer()
					m.draw(screen, 0)
					b.StartTimer()
					for tick := 1; tick <= scrollCycle; tick++ {
						m.draw(screen, tick)
					}
				}
			})
		})
	}
}

func BenchmarkDrawCanvas(b *testing.B) {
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
		s := art.Sprite()
		for scale := 1; scale <= 4; scale++ {
			screen := canvas(b, tc.side*scale, tc.side*scale)
			b.Run(fmt.Sprintf("%s/%dx", tc.name, scale), func(b *testing.B) {
				b.Run("Sprite", func(b *testing.B) {
					for b.Loop() {
						screen.DrawSprite(tc.x, tc.y, s, scale)
					}
				})
				b.Run("Canvas", func(b *testing.B) {
					for b.Loop() {
						screen.DrawCanvas(tc.x, tc.y, art, scale)
					}
				})
			})
		}
	}
}

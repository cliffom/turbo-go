package ide

import (
	"fmt"
	"image"
	"maps"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func layoutApp(t *testing.T, w, h, n int) *app {
	t.Helper()
	a := setup(t, w, h)
	dir := t.TempDir()
	for i := 1; i <= n; i++ {
		openPath(t, a, fixture(t, dir, fmt.Sprintf("file%d.go", i)))
	}
	return a
}

func checkCursor(t *testing.T, a *app, rect image.Rectangle) {
	t.Helper()
	x, y, shown := a.screen.(tcell.SimulationScreen).GetCursor()
	if !shown || !image.Pt(x, y).In(rect.Inset(1)) {
		t.Fatalf("cursor %d,%d shown=%v outside %v\n%s", x, y, shown, rect, screenText(a))
	}
}

func TestTiledAndCascadedWindows(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		for _, n := range []int{2, 3} {
			t.Run(fmt.Sprintf("%dx%d/%d", size[0], size[1], n), func(t *testing.T) {
				a := layoutApp(t, size[0], size[1], n)
				press(a, tcell.KeyCtrlP, "w")
				typeText(a, "t")
				area := a.desktop()
				rects := a.restored(area)
				if !a.tiled || a.maximized || len(rects) != n {
					t.Fatal(screenText(a))
				}
				total := 0
				for d, r := range rects {
					if !r.In(area) || r.Dx() < minWidth || r.Dy() < minHeight {
						t.Fatal(r)
					}
					total += r.Dx() * r.Dy()
					for other, s := range rects {
						if other != d && r.Overlaps(s) {
							t.Fatal("overlapping tiles", r, s)
						}
					}
				}
				if total != area.Dx()*area.Dy() {
					t.Fatal("unused desktop space")
				}
				for range n {
					press(a, tcell.KeyCtrlQ, tcell.KeyDown)
					text := screenText(a)
					checkCursor(t, a, rects[a.current()])
					for d, r := range rects {
						corner, _, _ := a.screen.Get(r.Min.X, r.Min.Y)
						if !strings.Contains(text, d.name()) || (d == a.current() && corner != "╔") || (d != a.current() && corner != "┌") {
							t.Fatal(text)
						}
					}
				}
				press(a, tcell.KeyCtrlQ, "z")
				if text := screenText(a); !a.maximized || strings.Count(text, "package main") != 1 {
					t.Fatal(text)
				}
				press(a, tcell.KeyCtrlQ, "z")
				if a.maximized || !maps.Equal(rects, a.restored(area)) {
					t.Fatal("zoom lost original layout")
				}
				press(a, tcell.KeyCtrlP, "wa")
				cascaded := a.restored(area)
				for range n {
					press(a, tcell.KeyCtrlQ, tcell.KeyDown)
					a.draw()
					active := cascaded[a.current()]
					checkCursor(t, a, active)
					for _, r := range cascaded {
						if !r.In(area) || !r.Overlaps(active) {
							t.Fatal("invalid cascade", active, r)
						}
					}
					corner, _, _ := a.screen.Get(active.Min.X, active.Min.Y)
					if corner != "╔" || !maps.Equal(cascaded, a.restored(area)) {
						t.Fatal(screenText(a))
					}
				}
			})
		}
	}
}

func TestTileRecoveryAndDebugPanel(t *testing.T) {
	a := layoutApp(t, 80, 25, 3)
	press(a, tcell.KeyCtrlP, "wt")
	before := screenText(a)
	s := a.screen.(tcell.SimulationScreen)
	s.SetSize(40, 14)
	if text := screenText(a); !strings.Contains(text, "Too small to tile") || strings.Contains(text, "file2.go") {
		t.Fatal(text)
	}
	checkCursor(t, a, a.desktop())
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	if !strings.Contains(screenText(a), "file1.go") {
		t.Fatal("fallback blocked cycling")
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyUp, tcell.KeyEsc)
	s.SetSize(80, 25)
	if text := screenText(a); text != before {
		t.Fatal("terminal recovery lost tiles", text)
	}
	a.paused = &debug.Stop{Path: a.current().path, Line: 1, Locals: []string{"i = 23"}}
	if text := screenText(a); !strings.Contains(text, "i = 23") || !strings.Contains(text, "▶") {
		t.Fatal(text)
	}
	checkCursor(t, a, a.desktop())
	a.paused = nil
	if text := screenText(a); text != before {
		t.Fatal("debugger lost layout", text)
	}
}

func TestWindowAdjustment(t *testing.T) {
	a := layoutApp(t, 80, 25, 2)
	d := a.current()
	press(a, tcell.KeyCtrlP, "wa")
	area := a.desktop()
	before := screenText(a)
	orig := a.restored(area)[d]
	press(a, tcell.KeyCtrlP, "ws", tcell.KeyLeft, tcell.KeyUp, tcell.KeyTab, tcell.KeyLeft, tcell.KeyCtrlQ, tcell.KeyDown)
	typeText(a, "x")
	if a.current() != d || d.dirty() || a.editable() || !strings.Contains(screenText(a), "Esc Cancel") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if text := screenText(a); text != before {
		t.Fatal("cancel changed geometry", text)
	}
	press(a, tcell.KeyCtrlP, "w")
	typeText(a, "s")
	press(a, tcell.KeyLeft, tcell.KeyUp)
	a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
	press(a, tcell.KeyTab, tcell.KeyUp, tcell.KeyEnter)
	want := orig.Sub(image.Pt(1, 1))
	want.Max = want.Max.Sub(image.Pt(1, 1))
	if got := a.restored(area)[d]; got != want || !a.editable() {
		t.Fatal(got, want, screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "z", tcell.KeyCtrlQ, "z")
	s := a.screen.(tcell.SimulationScreen)
	s.SetSize(40, 14)
	a.draw()
	checkCursor(t, a, a.desktop())
	s.SetSize(80, 25)
	if got := a.restored(area)[d]; got != want {
		t.Fatal(got, want)
	}
	press(a, tcell.KeyCtrlP, "ws")
	for range 100 {
		press(a, tcell.KeyLeft, tcell.KeyUp)
	}
	press(a, tcell.KeyTab)
	for range 100 {
		press(a, tcell.KeyLeft, tcell.KeyUp)
	}
	press(a, tcell.KeyEnter)
	if got := a.restored(area)[d]; got != image.Rect(0, 1, minWidth, 1+minHeight) {
		t.Fatal(got)
	}
	if text := screenText(a); !strings.Contains(text, "File  Edit") || !strings.Contains(text, "Ctrl+P Menu") {
		t.Fatal(text)
	}
	checkCursor(t, a, a.restored(area)[d])
	press(a, tcell.KeyCtrlW)
	if len(a.custom) != 0 {
		t.Fatal("closed window retained geometry")
	}
}

func TestShrinkDuringAdjustment(t *testing.T) {
	a := layoutApp(t, 80, 25, 3)
	press(a, tcell.KeyCtrlP, "wt", tcell.KeyCtrlQ, "z")
	before := screenText(a)
	press(a, tcell.KeyCtrlP, "ws", tcell.KeyLeft)
	pending := a.draft.rect
	s := a.screen.(tcell.SimulationScreen)
	s.SetSize(40, 14)
	press(a, tcell.KeyEnter)
	if text := screenText(a); !strings.Contains(text, "Enlarge terminal") || a.draft == nil {
		t.Fatal(text)
	}
	s.SetSize(80, 25)
	a.draw()
	checkCursor(t, a, pending)
	press(a, tcell.KeyEsc)
	if text := screenText(a); text != before || !a.maximized {
		t.Fatal(text)
	}
}

func TestWindowClipping(t *testing.T) {
	a := layoutApp(t, 80, 25, 2)
	back, front := a.windows[0], a.windows[1]
	back.Insert("\t  界" + strings.Repeat("B", 80) + "\n" + strings.Repeat("leak\n", 30))
	back.Move(0, 0)
	front.Insert("\t" + strings.Repeat("界", 40) + "\n" + strings.Repeat("hello\n", 40))
	front.Move(0, 0)
	a.layout = layout{custom: map[*document]image.Rectangle{
		back:  image.Rect(0, 1, 80, 24),
		front: image.Rect(15, 2, 59, 13),
	}}
	a.draw()
	// The background tab and spaces end at x=14, so 界 would straddle the top-left corner.
	for point, want := range map[image.Point]string{
		{14, 2}: " ", {15, 2}: "╔", {16, 3}: " ", {25, 3}: " ", {29, 3}: "界", {58, 3}: "█", {58, 12}: "╝",
	} {
		if got, _, _ := a.screen.Get(point.X, point.Y); got != want {
			t.Fatalf("%v got %q want %q\n%s", point, got, want, screenText(a))
		}
	}
	r := a.custom[front]
	press(a, tcell.KeyEnd)
	a.draw()
	checkCursor(t, a, r)
	if front.left == 0 {
		t.Fatal("wide line did not scroll")
	}
	press(a, tcell.KeyPgDn)
	if front.Row() != r.Dy()-3 {
		t.Fatal("wrong page height")
	}
	press(a, tcell.KeyPgDn)
	a.draw()
	checkCursor(t, a, r)
	if front.top == 0 {
		t.Fatal("short window did not scroll")
	}
}

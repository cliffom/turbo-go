package ide

import (
	"image"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func mouse(a *app, x, y int, buttons tcell.ButtonMask) {
	a.draw()
	a.inputEvent(tcell.NewEventMouse(x, y, buttons, 0))
}

func click(a *app, x, y int) {
	mouse(a, x, y, tcell.Button1)
	mouse(a, x, y, 0)
}

func TestMouseOverlap(t *testing.T) {
	a := layoutApp(t, 80, 25, 2)
	press(a, tcell.KeyCtrlP, "wa")
	back, front := a.windows[0], a.windows[1]
	click(a, 62, 0)
	if !strings.Contains(screenText(a), "Next Window") {
		t.Fatal(screenText(a))
	}
	mouse(a, 10, 2, tcell.Button1)
	mouse(a, 15, 1, tcell.Button1)
	mouse(a, 19, 3, 0)
	if a.menu != -1 || a.current() != front || back.Col() != 0 || len(a.custom) != 0 {
		t.Fatal("dismissal leaked")
	}
	click(a, defaultSourceX+5, 2)
	if a.current() != back || back.Col() != 5 {
		t.Fatal(screenText(a))
	}
	mouse(a, 28, 1, tcell.Button1)
	mouse(a, 31, 3, tcell.Button1)
	if len(a.custom) != 0 {
		t.Fatal("unaccepted move saved")
	}
	mouse(a, 31, 3, 0)
	if a.custom[back] != image.Rect(3, 3, 79, 24) {
		t.Fatal(a.custom, screenText(a))
	}
	click(a, 3+defaultSourceX+6, 4)
	if a.current() != back || back.Col() != 6 || front.Col() != 0 {
		t.Fatal("covered window received click")
	}
	a.screen.(tcell.SimulationScreen).SetSize(132, 43)
	click(a, 85, 4)
	if a.current() != front || front.Col() != len("package main") || back.dirty() || front.dirty() {
		t.Fatal(screenText(a))
	}
}

func TestMouseMenusAndHints(t *testing.T) {
	a := setup(t, 80, 25)
	for _, x := range []int{1, 6} {
		click(a, x, 0)
		if a.menu != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	for _, x := range []int{1, 34} {
		click(a, 2, 0)
		click(a, x, 2)
		if a.prompt != "" {
			t.Fatal("dropdown border ran New")
		}
		press(a, tcell.KeyEsc)
	}
	for _, x := range []int{2, 33} {
		click(a, 2, 0)
		click(a, x, 2)
		if a.prompt != "new" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	click(a, 8, 0)
	click(a, 12, 2)
	if a.menu != 1 || !strings.Contains(screenText(a), "Nothing to undo") {
		t.Fatal(screenText(a))
	}
	click(a, 54, 0)
	mouse(a, 54, 2, tcell.Button1)
	mouse(a, 54, 2, tcell.Button1)
	mouse(a, 1, 24, tcell.Button1)
	mouse(a, 1, 24, 0)
	if !a.highlight || a.menu != 7 {
		t.Fatal("release outside activated command")
	}
	click(a, 54, 2)
	if a.highlight || a.menu >= 0 || a.view != "" || a.current().Col() != 0 {
		t.Fatal("repeated command")
	}
	for _, x := range []int{0, 12} {
		click(a, x, 24)
		if !a.editable() {
			t.Fatal(screenText(a))
		}
	}
	for _, x := range []int{1, 11} {
		click(a, x, 24)
		if a.menu != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if !a.editable() {
			t.Fatal(screenText(a))
		}
	}
	s := a.screen.(tcell.SimulationScreen)
	s.SetSize(40, 14)
	if strings.Contains(screenText(a), "Ctrl+O Open") {
		t.Fatal(screenText(a))
	}
	click(a, 39, 13)
	if a.prompt != "" || a.exiting {
		t.Fatal("invisible hint fired")
	}
	click(a, 26, 0)
	if !strings.Contains(screenText(a), "Next Window") {
		t.Fatal(screenText(a))
	}
	s.SetSize(20, 7)
	click(a, 5, 2)
	if a.menu != 8 || !strings.Contains(screenText(a), "Resize") {
		t.Fatal(screenText(a))
	}
	s.SetSize(132, 43)
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	click(a, 10, 42)
	if a.menu != 0 {
		t.Fatal(screenText(a))
	}
}

func TestMouseWindowList(t *testing.T) {
	a := layoutApp(t, 40, 14, 3)
	a.palette = limitedPalette()
	click(a, 26, 0)
	press(a, tcell.KeyEnd)
	if !strings.Contains(screenText(a), "file3.go") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyUp)
	click(a, 34, 11)
	if a.current() != a.windows[1] || a.menu >= 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	if a.current() != a.windows[2] {
		t.Fatal("opening order changed")
	}
}

func TestMouseSourceCells(t *testing.T) {
	a := setup(t, 80, 25)
	d := a.current()
	d.Insert("\t界e\u0301x" + strings.Repeat("a", 100) + "\n")
	d.Move(0, 0)
	d.ToggleBreakpoint()
	before := d.Text()
	for _, tc := range []struct{ x, col, cursor int }{
		{1, 0, 0}, {4, 0, 0}, {6, 0, 0}, {7, 0, 0}, {8, 0, 0},
		{11, 0, 0}, {12, 1, 4}, {13, 1, 4}, {14, 2, 6}, {15, 4, 7},
	} {
		click(a, tc.x, 2)
		a.draw()
		x, y, on := a.screen.(tcell.SimulationScreen).GetCursor()
		if d.Col() != tc.col || !on || x != defaultSourceX+tc.cursor || y != 2 || !d.Marked(1) || d.Text() != before {
			t.Fatal(tc, x, y, d.Col(), screenText(a))
		}
	}
	press(a, tcell.KeyEnd)
	a.draw()
	left := d.left
	click(a, defaultSourceX+1, 2)
	if left == 0 || d.Col() != left+1-3 {
		t.Fatal(left, d.Col(), screenText(a))
	}
	press(a, tcell.KeyCtrlZ)
	if d.dirty() {
		t.Fatal("pointer changed undo history")
	}
}

func TestMouseScroll(t *testing.T) {
	a := setup(t, 80, 25)
	d := a.current()
	mouse(a, 12, 2, tcell.WheelDown)
	if d.top != 0 || strings.Contains(screenText(a), "░") {
		t.Fatal(screenText(a))
	}
	d.Insert(strings.Repeat("row\n", 190))
	d.Move(0, 2)
	before := d.Text()
	mouse(a, 12, 2, tcell.WheelDown)
	a.draw()
	if d.top != 3 || d.Row() != 3 || d.Col() != 2 {
		t.Fatal(screenText(a))
	}
	click(a, defaultSourceX+1, 4)
	if d.Row() != 5 || d.Col() != 1 {
		t.Fatal(screenText(a))
	}
	mouse(a, 12, 2, tcell.WheelUp)
	click(a, 79, 22)
	if d.top != 21 || d.Row() != 21 {
		t.Fatal(screenText(a))
	}
	click(a, 79, 2)
	if d.top != 0 {
		t.Fatal(screenText(a))
	}
	mouse(a, 79, 2, tcell.Button1)
	mouse(a, 5, 30, tcell.Button1)
	mouse(a, 5, 30, 0)
	a.draw()
	if d.top != d.Len()-21 || d.Row() != d.top || d.Text() != before {
		t.Fatal(screenText(a))
	}
	if cell, _, _ := a.screen.Get(79, 22); cell != "█" {
		t.Fatal(screenText(a))
	}
	mouse(a, 79, 22, tcell.Button1)
	mouse(a, 79, 0, 0)
	if d.top != 0 || d.Row() != 20 {
		t.Fatal(screenText(a))
	}
	typeText(a, "!")
	if d.Line(20) != "r!ow" {
		t.Fatal(screenText(a))
	}
}

func TestMouseDragCancellation(t *testing.T) {
	a := setup(t, 80, 25)
	d := a.current()
	for _, interrupt := range []string{"escape", "resize", "focus", "key"} {
		mouse(a, 79, 23, tcell.Button1)
		mouse(a, 40, 15, tcell.Button1)
		if a.draft == nil || len(a.custom) != 0 {
			t.Fatal(screenText(a))
		}
		s := a.screen.(tcell.SimulationScreen)
		switch interrupt {
		case "escape":
			press(a, tcell.KeyEsc)
		case "resize":
			s.SetSize(40, 14)
		case "focus":
			a.inputEvent(tcell.NewEventFocus(false))
		case "key":
			press(a, tcell.KeyRight)
		}
		mouse(a, 20, 6, 0)
		s.SetSize(80, 25)
		if !a.maximized || a.draft != nil || len(a.custom) != 0 {
			t.Fatal(interrupt, screenText(a))
		}
	}
	mouse(a, 79, 23, tcell.Button1)
	mouse(a, -40, -20, 0)
	want := image.Rect(0, 1, minWidth, minHeight+1)
	if a.maximized || a.custom[d] != want {
		t.Fatal(screenText(a))
	}
	mouse(a, 12, 1, tcell.Button1)
	mouse(a, 120, 60, 0)
	press(a, tcell.KeyCtrlQ, "z", tcell.KeyCtrlQ, "z")
	if a.restored(a.desktop())[d] != image.Rect(48, 17, 80, 24) {
		t.Fatal(screenText(a))
	}
}

func TestMouseModalOwnership(t *testing.T) {
	a := layoutApp(t, 80, 25, 2)
	press(a, tcell.KeyCtrlP, "wa")
	d := a.current()
	d.Insert(strings.Repeat("row\n", 50))
	d.Move(0, 0)
	for _, id := range []commandID{cmdHelp, cmdScreen, cmdMessages, cmdRecent, cmdFind, cmdAdjust, cmdExit} {
		a.items = []string{"one", "two"}
		a.execute(id)
		before := screenText(a)
		click(a, 10, 2)
		click(a, 2, 0)
		if a.view != "" && a.prompt == "" {
			if a.menu != 0 || a.item != 0 {
				t.Fatal("heading click did not open File", screenText(a))
			}
			press(a, tcell.KeyEsc, tcell.KeyEsc)
		}
		mouse(a, 16, 10, tcell.WheelDown)
		if screenText(a) != before || a.current() != d || d.top != 0 || a.exiting {
			t.Fatal(id, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	clickHint(t, a, "Esc Cancel")
	if !a.editable() || !d.dirty() || a.exiting {
		t.Fatal(screenText(a))
	}
	a.inputEvent(tcell.NewEventPaste(true))
	click(a, 2, 0)
	typeText(a, "x")
	a.inputEvent(tcell.NewEventPaste(false))
	if d.Line(0) != "xrow" || a.menu >= 0 {
		t.Fatal(screenText(a))
	}
}

func TestMouseFallback(t *testing.T) {
	for _, disabled := range []bool{true, false} {
		a := setup(t, 80, 25)
		a.enableMouse(disabled) // SimulationScreen reports no hardware mouse.
		click(a, 2, 0)
		click(a, 3, 24)
		if !a.editable() {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlP, tcell.KeyEnter, tcell.KeyEnter)
		if a.prompt != "new" {
			t.Fatal(screenText(a))
		}
	}
}

func TestMouseRestore(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	path := writeFixture(t, root, "shared/long.go", "package shared\n"+strings.Repeat("// text\n", 90))
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	d := openPath(t, a, path)
	press(a, tcell.KeyCtrlP, "wt")
	mouse(a, 79, 23, tcell.Button1)
	mouse(a, 74, 17, 0)
	mouse(a, 50, 1, tcell.Button1)
	mouse(a, 46, 4, 0)
	click(a, 10, 3)
	mouse(a, 47, 5, tcell.WheelDown)
	bounds := a.custom[d]
	if bounds != image.Rect(36, 4, 71, 21) || d.top != 3 || a.current() != d || a.target.Label() != "./cmd/two" {
		t.Fatal(screenText(a))
	}
	exitSession(t, a)
	b := restoreWorkspace(t, root, 80, 25)
	waitDiscovery(t, b)
	doc := b.current()
	if b.custom[doc] != bounds || doc.top != 3 || doc.Row() != d.Row() || doc.path != d.path || b.target != a.target {
		t.Fatal(screenText(b))
	}
}

func TestMouseInterruptedMotion(t *testing.T) {
	a := setup(t, 80, 25)
	mouse(a, 79, 23, tcell.Button1)
	mouse(a, 60, 15, tcell.Button1)
	a.inputEvent(tcell.NewEventFocus(false))
	a.inputEvent(tcell.NewEventFocus(true))
	mouse(a, 2, 24, tcell.Button1)
	mouse(a, 2, 24, 0)
	if !a.editable() || !a.maximized || len(a.custom) != 0 {
		t.Fatal(screenText(a))
	}
	click(a, 2, 24)
	if a.menu != 0 {
		t.Fatal(screenText(a))
	}
}

func TestMouseEnlargeAtEnd(t *testing.T) {
	a := setupWithProgram(t, 40, 14)
	d := a.current()
	d.Insert(strings.Repeat("abc\n", 9))
	mouse(a, 39, 11, tcell.Button1)
	mouse(a, 39, 11, 0)
	if d.top == 0 {
		t.Fatal(screenText(a))
	}
	a.screen.(tcell.SimulationScreen).SetSize(80, 25)
	a.draw()
	if d.top != 0 || strings.Contains(screenText(a), "░") {
		t.Fatal(screenText(a))
	}
}

func TestMouseFocusAfterShrink(t *testing.T) {
	a := layoutApp(t, 132, 43, 2)
	d := a.windows[0]
	d.Insert(strings.Repeat(strings.Repeat("z", 90)+"\n", 60))
	d.Move(45, 80)
	press(a, tcell.KeyCtrlP, "wt")
	a.screen.(tcell.SimulationScreen).SetSize(80, 25)
	click(a, defaultSourceX+3, 3)
	a.draw()
	x, y, on := a.screen.(tcell.SimulationScreen).GetCursor()
	// After shrinking, column 80 occupies the last source cell in a 40-cell tile.
	const first = 80 - (40 - defaultSourceX - 2)
	if a.current() != d || !on || x != defaultSourceX+3 || y != 3 || d.Row() != 26 || d.Col() != first+3 {
		t.Fatal(x, y, d.Row(), d.Col(), screenText(a))
	}
}

func TestMousePendingDiagnostic(t *testing.T) {
	a := setup(t, 80, 25)
	path := writeFixture(t, t.TempDir(), "other.go", "package main")
	a.messages(path + ":1:2: example")
	press(a, tcell.KeyEnter)
	click(a, 2, 2)
	click(a, 79, 24)
	waitSource(t, a)
	if a.current().name() != "other.go" || a.current().Col() != 1 {
		t.Fatal(screenText(a))
	}
}

func TestMenuHoverRedraw(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		isolateState(t)
		a := setup(t, size[0], size[1])
		press(a, tcell.KeyCtrlP, "f")
		a.draw()
		area := a.mouse.listArea
		x, y := area.Min.X+2, area.Min.Y+1
		event := func(x, y int, button tcell.ButtonMask) bool {
			return a.dispatchInput(tcell.NewEventMouse(x, y, button, 0))
		}
		if a.mouse.trackingMenu == nil || event(x, y, tcell.ButtonNone) {
			t.Fatal("repeated hover repainted the same row")
		}
		for i := range 100 {
			if event(x+i%4, y, tcell.ButtonNone) {
				t.Fatal("passive motion needed a redraw")
			}
		}
		if !event(x, y+1, tcell.ButtonNone) {
			t.Fatal("new selection missed a redraw")
		}
		a.draw()
		if event(x, y+1, tcell.ButtonNone) {
			t.Fatal("new selection did not settle")
		}
		if !event(x, y+1, tcell.Button1) {
			t.Fatal("lost press")
		}
		a.draw()
		if !event(x, y+1, tcell.ButtonNone) {
			t.Fatal("lost release")
		}
		if !a.dispatchInput(tcell.NewEventKey(tcell.KeyEsc, 0, 0)) {
			t.Fatal("lost Esc")
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlP, "f")
		a.draw()
		a.screen.(tcell.SimulationScreen).SetSize(size[0]+1, size[1]+1)
		if !event(x, y, tcell.ButtonNone) {
			t.Fatal("skipped resize recovery")
		}
	}
}

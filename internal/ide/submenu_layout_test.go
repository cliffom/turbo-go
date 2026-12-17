package ide

import (
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestSubmenuLayout(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	for _, colors := range []palette{classicPalette(), limitedPalette()} {
		a := setup(t, 40, 14)
		a.palette = colors
		press(a, tcell.KeyCtrlP, "e", tcell.KeyEnd)
		parent := screenText(a)
		if !strings.Contains(parent, "› Tools") || !strings.Contains(parent, "►") {
			t.Fatal(parent)
		}
		press(a, tcell.KeyRight, tcell.KeyEnd)
		child := screenText(a)
		if !strings.Contains(child, "Edit → Tools") || !strings.Contains(child, "← Back") || a.offset == 0 || strings.Contains(child, "►") {
			t.Fatal(child)
		}
		pos := a.menuPosition
		for w := 40; w <= 132; w++ {
			a.screen.SetSize(w, 25)
			s := screenText(a)
			r := a.mouse.listArea
			if r.Min.X < 1 || r.Max.X+shadowWidth(w) > w-2 || r.Max.Y > 24 || !strings.Contains(s, "› Syntax Colors") || a.menuPosition != pos {
				t.Fatal(w, r, s)
			}
			if strings.Contains(s, "►") {
				x, y := modalPosition(t, a, "►")
				if w < 78 || x >= r.Min.X-shadowWidth(w) || y <= r.Min.Y+1 || r.Max.Y != 24 || !strings.Contains(s, "› Tools") {
					t.Fatal(w, r, s)
				}
			} else if w >= 78 || !strings.Contains(s, "Edit → Tools") || !strings.Contains(s, "← Back") {
				t.Fatal(w, s)
			}
		}
		a.screen.SetSize(132, 43)
		_, y := modalPosition(t, a, "►")
		if a.mouse.listArea.Min.Y != y-1 {
			t.Fatal("misaligned", screenText(a))
		}
		a.screen.SetSize(39, 13)
		a.draw()
		press(a, "s", tcell.KeyEnter)
		mouse(a, 5, 2, tcell.ButtonNone)
		click(a, 5, 2)
		if len(a.mouse.controls) != 0 || !a.highlight || a.menuPosition != pos {
			t.Fatal("hidden control")
		}
		a.screen.SetSize(40, 14)
		if s := screenText(a); s != child {
			t.Fatal("child changed", s)
		}
		x, y := modalPosition(t, a, "← Back")
		click(a, x, y)
		if s := screenText(a); s != parent {
			t.Fatal("Back lost parent", s)
		}
	}
}

func TestSubmenuLeftPlacement(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Help")
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "ho")
	x, y := modalPosition(t, a, "►")
	if r := a.mouse.listArea; r.Max.X >= x || r.Min.Y != y-1 {
		t.Fatal(r, screenText(a))
	}
	press(a, tcell.KeyDown)
	if !strings.Contains(footerText(a), "Use Find first") {
		t.Fatal(screenText(a))
	}
}

func TestSubmenuPointer(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "e")
	x, y := modalPosition(t, a, "►")
	mouse(a, x, y, 0)
	if a.menuParent != nil || a.item != a.menuSize()-1 {
		t.Fatal("hover opened submenu")
	}
	mouse(a, x, y, tcell.Button1)
	if a.menuParent != nil {
		t.Fatal("press opened submenu")
	}
	mouse(a, x, y, 0)
	fx, fy := modalPosition(t, a, "Find…")
	if a.menuParent == nil || fy == 2 {
		t.Fatal("click did not cascade")
	}
	px, py := modalPosition(t, a, "Undo")
	for _, c := range a.mouse.controls {
		if image.Pt(px, py).In(c.rect) {
			t.Fatal("inactive parent registered")
		}
	}
	mouse(a, px, py, 0)
	mouse(a, px, py, tcell.WheelDown)
	if a.item != 0 {
		t.Fatal("inactive parent moved child")
	}
	mouse(a, fx, fy+1, 0)
	if a.item != 1 {
		t.Fatal("hover missed child")
	}
	click(a, fx, fy+1)
	if a.item != 1 || a.menuParent == nil || !strings.Contains(footerText(a), "Use Find first") {
		t.Fatal("disabled click")
	}
	mouse(a, fx, fy, tcell.Button1)
	mouse(a, fx, fy+1, tcell.Button1)
	mouse(a, fx, fy+1, 0)
	if a.prompt != "" || a.item != 1 {
		t.Fatal("drag activated Find")
	}
	click(a, 2, 0)
	if a.menu != 0 || a.item != 0 || a.menuParent != nil {
		t.Fatal("heading retained child")
	}
	press(a, tcell.KeyCtrlP, tcell.KeyCtrlP, "eo")
	a.screen.SetSize(40, 14)
	fx, fy = modalPosition(t, a, "Find…")
	mouse(a, fx, fy, tcell.WheelUp)
	if a.item != a.menuSize()-1 || !strings.Contains(screenText(a), "Syntax Colors") {
		t.Fatal("wheel did not wrap")
	}
	x, y = modalPosition(t, a, "↑")
	click(a, x, y)
	if a.item != a.menuSize()-2 {
		t.Fatal("scroll arrow")
	}
	press(a, tcell.KeyHome)
	click(a, fx, fy)
	if a.prompt != "find" || a.menu >= 0 {
		t.Fatal("Find missed")
	}
}

func TestSubmenuStalePress(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	for _, change := range []string{"resize", "scroll", "parent", "heading", "build", "pause"} {
		t.Run(change, func(t *testing.T) {
			a := setup(t, 40, 14)
			d := a.current()
			d.path = "main.go"
			pause := func() { a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: d.path, Line: 1}}}) }
			if change == "build" || change == "pause" {
				j := simulatedJob(t, a)
				j.action, j.running = "build", false
				if change == "pause" {
					pause()
				}
			}
			press(a, tcell.KeyCtrlP, "eo")
			x, y := modalPosition(t, a, "Find…")
			mouse(a, x, y, tcell.Button1)
			switch change {
			case "resize":
				a.screen.SetSize(80, 25)
				a.draw()
				a.screen.SetSize(40, 14)
			case "scroll":
				mouse(a, x, y, tcell.WheelDown)
			case "parent":
				press(a, tcell.KeyEsc)
			case "heading":
				a.focusMenu(0, 0)
			case "build":
				a.update(update{done: true})
			case "pause":
				pause()
			}
			mouse(a, x, y, 0)
			if a.menu < 0 || a.prompt != "" || d.dirty() {
				t.Fatal("release changed owner", screenText(a))
			}
		})
	}
}

func TestSubmenuUnderlines(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 80, 25)
	for _, label := range []string{"Toggle &Breakpoint", "Clear &Breakpoint"} {
		press(a, tcell.KeyCtrlP, "eo", tcell.KeyEnd, tcell.KeyUp)
		for _, marked := range []string{label, "Find &Next"} {
			x, y := modalPosition(t, a, strings.ReplaceAll(marked, "&", ""))
			for i := range len(marked) - 1 {
				_, style, _ := a.screen.Get(x+i, y)
				_, _, attrs := style.Decompose()
				if (attrs&tcell.AttrUnderline != 0) != (i == strings.IndexByte(marked, '&')) {
					t.Fatal(marked, i)
				}
			}
		}
		if !slices.Contains(a.mouse.menuRows, a.item) || !strings.Contains(screenText(a), "Ctrl+K, T") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEnter)
	}
}

func TestSubmenuClipping(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "eo")
	cmds := a.activeMenu().commands
	cmds[7] = bind("definition", "Go to the selected symbol’s source &Definition", 0)
	x, y := modalPosition(t, a, "Definition")
	_, style, _ := a.screen.Get(x, y)
	_, _, attrs := style.Decompose()
	r := a.mouse.listArea
	edge, _, _ := a.screen.Get(r.Max.X-1, y)
	if attrs&tcell.AttrUnderline == 0 || edge != "│" || strings.Contains(strings.Split(screenText(a), "\n")[y], "Ctrl+Q") {
		t.Fatal(screenText(a))
	}
	click(a, r.Max.X, y)
	if a.prompt != "" || a.navigation != nil || a.current().dirty() {
		t.Fatal("shadow received action")
	}
}

func TestMenuHoverAfterResize(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ route, label string }{
		{"e", "Duplicate"},
		{"eo", "Find Previous"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			if tc.route == "eo" {
				submenuFixture(t, "Edit")
			}
			a := setupWithProgram(t, 80, 25)
			press(a, tcell.KeyCtrlP, tc.route, tcell.KeyEnd)
			a.draw()
			a.screen.SetSize(40, 14)
			x, y := modalPosition(t, a, tc.label)
			rows := slices.Clone(a.mouse.menuRows)
			press(a, tcell.KeyUp)
			a.draw()
			if !slices.Equal(rows, a.mouse.menuRows) {
				t.Errorf("Up scrolled a visible row: %v → %v", rows, a.mouse.menuRows)
			}
			press(a, tcell.KeyEnd)
			mouse(a, x, y, tcell.ButtonNone)
			if _, after := modalPosition(t, a, tc.label); after != y || !slices.Equal(rows, a.mouse.menuRows) {
				t.Error("hover moved the row", screenText(a))
			}
			click(a, x, y)
			if tc.route == "e" {
				if !strings.HasPrefix(a.current().Text(), "package main\npackage main\n") {
					t.Fatal("expected Duplicate", a.current().Text())
				}
			} else if a.menuParent == nil || a.prompt != "" || a.status != "Use Find first" {
				t.Fatal("expected disabled Find Previous", screenText(a))
			}
		})
	}
}

func TestMenuQueuedClick(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ change, route, label string }{
		{"scroll", "e", "Complete"},
		{"parent", "eo", "Go to Line"},
		{"heading", "e", "Undo"},
		{"child", "e", "Undo"},
	} {
		t.Run(tc.change, func(t *testing.T) {
			if tc.change == "parent" || tc.change == "child" {
				submenuFixture(t, "Edit")
			}
			a := setup(t, 40, 14)
			press(a, tcell.KeyCtrlP, tc.route)
			x, y := modalPosition(t, a, tc.label)
			var change tcell.Event
			switch tc.change {
			case "scroll":
				change = tcell.NewEventMouse(x, y, tcell.WheelUp, 0)
			case "parent", "heading":
				change = tcell.NewEventKey(tcell.KeyLeft, 0, 0)
			case "child":
				change = tcell.NewEventKey(tcell.KeyRune, 'o', 0)
			}
			// The entire click was queued against the previous painted row.
			down := tcell.NewEventMouse(x, y, tcell.Button1, 0)
			up := tcell.NewEventMouse(x, y, 0, 0)
			a.inputEvent(change)
			before := screenText(a)
			a.inputEvent(down)
			a.draw()
			a.inputEvent(up)
			if after := screenText(a); before != after || a.current().dirty() {
				t.Fatal("queued click reached a different row", after)
			}
			click(a, x, y)
			if a.menu >= 0 {
				t.Fatal("fresh click lost", screenText(a))
			}
		})
	}
}

func TestSubmenuCompactPath(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	rows := menus[1].commands
	last := &rows[len(rows)-1]
	*last = submenu("Selecti&on and Bookmarks", last.child.commands...)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "eo")
	for _, size := range [][2]int{{40, 14}, {40, 18}, {72, 18}} {
		a.screen.SetSize(size[0], size[1])
		s := screenText(a)
		if !strings.Contains(s, "Edit → Selection and Bookmarks") || !strings.Contains(s, "← Back") {
			t.Error(size, s)
		}
	}
}

func TestMenuQueuedWheel(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "e")
	x, y := modalPosition(t, a, "Complete")
	// Wheel ticks navigate the same dropdown even when its rows scroll.
	for _, e := range []*tcell.EventMouse{
		tcell.NewEventMouse(x, y, tcell.WheelUp, 0),
		tcell.NewEventMouse(x, y, tcell.WheelUp, 0),
	} {
		a.inputEvent(e)
		a.draw()
	}
	if a.item != a.menuSize()-2 {
		t.Fatal("lost wheel tick", screenText(a))
	}
}

func TestSubmenuHelpPress(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "eo?")
	clickHint(t, a, "Esc Back")
	if a.topic != nil || a.menuParent == nil {
		t.Fatal("underlying menu interfered with help", screenText(a))
	}
}

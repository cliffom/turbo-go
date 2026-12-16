package ide

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestMouseSelection(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	const src = "\t界e\u0301x\nsecond"
	d := newDocument("cells.go", src)
	a.add(d)
	a.clip.access = delayedClipboard
	press(a, tcell.KeyCtrlV)
	late := a.clip.reading
	mouse(a, defaultSourceX+7, 2, tcell.Button1)
	clipboardReply(t, late)
	mouse(a, defaultSourceX+3, 3, tcell.Button1)
	if d.Selection() != "x\nsec" || a.clip.reading != nil {
		t.Fatal(d.Selection(), screenText(a))
	}
	mouse(a, defaultSourceX+5, 2, tcell.Button1)
	if d.Selection() != "界e\u0301" {
		t.Fatal(d.Selection())
	}
	mouse(a, defaultSourceX+3, 2, 0)
	if d.Selection() != "\t界e\u0301" || d.dirty() || d.CanUndo() {
		t.Fatal(d.Selection())
	}
	a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
	press(a, tcell.KeyCtrlC, "Z")
	if a.clip.text != "\t界e\u0301" || d.Text() != "Zx\nsecond" {
		t.Fatal(a.clip.text, d.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if d.Text() != src || d.CanUndo() {
		t.Fatal(d.Text())
	}
}

func TestMouseSelectWord(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("word.go", "pkg.界π_2(e\u0301)\n"+strings.Repeat(".", 100)+"tail")
	a.add(d)
	for _, tc := range []struct {
		x    int
		want string
	}{{5, "界π_2"}, {3, ""}, {10, "e\u0301"}, {20, ""}} {
		click(a, defaultSourceX+tc.x, 2)
		click(a, defaultSourceX+tc.x, 2)
		if d.Selection() != tc.want {
			t.Fatalf("x=%d: %q", tc.x, d.Selection())
		}
	}
	click(a, defaultSourceX+1, 2)
	a.mouse.lastWhen = time.Now().Add(-time.Second)
	click(a, defaultSourceX+1, 2)
	if d.Selected() {
		t.Fatal("slow clicks selected a word")
	}
	press(a, tcell.KeyDown, tcell.KeyEnd)
	a.draw()
	left := d.left
	mouse(a, defaultSourceX+3, 3, tcell.Button1)
	mouse(a, 0, 3, 0)
	if d.Col() != left || d.Selection() != "..." {
		t.Fatal("drag selected text before the viewport", d.Col(), left, d.Selection())
	}
	click(a, 2, 3)
	if d.Col() != 0 || d.Selected() {
		t.Fatal("gutter click did not move to the start")
	}
	press(a, tcell.KeyEnd)
	a.draw()
	x := defaultSourceX + 100 - d.left
	click(a, x, 3)
	click(a, x, 3)
	if d.left == 0 || d.Selection() != "tail" {
		t.Fatal(d.Selection(), screenText(a))
	}
}

func TestMouseSelectRightEdge(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("long.go", strings.Repeat("x", 80))
	a.add(d)
	mouse(a, defaultSourceX, 2, tcell.Button1)
	mouse(a, 39, 2, tcell.Button1)
	mouse(a, 39, 2, 0)
	const visible = 40 - defaultSourceX - 1
	if d.Col() != visible || len(d.Selection()) != visible {
		t.Fatal("release extended past the last visible cell", d.Col())
	}
}

func TestMouseSelectOwner(t *testing.T) {
	isolateState(t)
	for _, layout := range []string{"wt", "wa"} {
		a := layoutApp(t, 80, 25, 2)
		press(a, tcell.KeyCtrlP, layout)
		back, front := a.windows[0], a.windows[1]
		mouse(a, defaultSourceX, 2, tcell.Button1)
		mouse(a, 78, 2, tcell.Button1)
		mouse(a, 78, 2, 0)
		if a.current() != back || back.Selection() != "package main" || front.Selected() || front.Col() != 0 || len(a.custom) != 0 {
			t.Fatal(layout, back.Selection(), screenText(a))
		}
		mouse(a, defaultSourceX+3, 2, tcell.Button1)
		mouse(a, -5, -8, 0)
		if back.Selection() != "pac" || a.menu >= 0 {
			t.Fatal(back.Selection(), screenText(a))
		}
	}
}

func TestMouseSelectInterrupt(t *testing.T) {
	isolateState(t)
	for _, interrupt := range []string{"resize", "focus", "escape", "window", "job", "disabled"} {
		a := setup(t, 80, 25)
		d := a.current()
		if interrupt == "disabled" {
			a.enableMouse(true)
		}
		mouse(a, defaultSourceX, 2, tcell.Button1)
		mouse(a, defaultSourceX+3, 2, tcell.Button1)
		switch interrupt {
		case "resize":
			a.screen.(tcell.SimulationScreen).SetSize(40, 14)
		case "focus":
			a.inputEvent(tcell.NewEventFocus(false))
		case "escape":
			press(a, tcell.KeyEsc)
		case "window":
			a.add(newDocument("other.go", "different"))
		case "job":
			simulatedJob(t, a)
		}
		before := d.Selection()
		mouse(a, defaultSourceX+6, 2, tcell.Button1)
		mouse(a, defaultSourceX+7, 2, 0)
		if d.Selection() != before || (interrupt == "disabled" || interrupt == "escape" || interrupt == "window") && a.current().Selected() {
			t.Fatal(interrupt, d.Selection(), screenText(a))
		}
		if interrupt == "job" {
			press(a, tcell.KeyCtrlC)
			if !a.job.stopping || a.clip.text != "" {
				t.Fatal("Ctrl+C did not stop the job")
			}
		}
	}
}

func TestSelectionAtTabStops(t *testing.T) {
	isolateState(t)
	for _, width := range []int{2, 4, 8} {
		a := setup(t, 80, 25)
		d := newDocument("tabs.go", "\t界e\u0301_2.ok")
		a.add(d)
		press(a, tcell.KeyCtrlP, "ot", strconv.Itoa(width), tcell.KeyEnter)
		a.draw()
		v := a.mouse.windows[len(a.mouse.windows)-1]
		x, y := v.start+width, v.rect.Min.Y+1
		mouse(a, x-1, y, tcell.Button1)
		mouse(a, x+3, y, tcell.ButtonNone)
		if d.Selection() != "\t界e\u0301" {
			t.Fatalf("width %d drag selected %q", width, d.Selection())
		}
		click(a, x+1, y)
		click(a, x+1, y)
		if d.Selection() != "界e\u0301_2" || d.dirty() || d.CanUndo() {
			t.Fatalf("width %d double-click selected %q", width, d.Selection())
		}
	}
}

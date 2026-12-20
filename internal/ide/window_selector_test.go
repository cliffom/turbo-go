package ide

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestWindowSelector(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {60, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		press(a, "π")
		a.add(newDocument("/src/client/main.go", ""))
		a.add(newDocument("/src/server/main.go", ""))
		press(a, "draft")
		a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
		a.target.Dir = "/src/client"
		a.layout = layout{tiled: true}
		before, target, d := a.bookmark(), a.target, a.current()
		a.key(tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModCtrl))
		s := screenText(a)
		for _, part := range []string{"Window Selector", "Filter", "1  NONAME.GO *", "2  client/main.go", "› ✓  3  server/main.go *", "1–9", "↑↓", "Enter", "Esc"} {
			if !strings.Contains(s, part) {
				t.Fatalf("missing %q\n%s", part, s)
			}
		}
		press(a, tcell.KeyUp, tcell.KeyCtrlP, "?")
		if name, body := a.helpContent(); name != "Window Selector" || !strings.Contains(body, "/src/client/main.go") {
			t.Fatal(name, body)
		}
		press(a, tcell.KeyEsc, "9")
		if a.current() != d || a.windowIndex != 1 || a.prompt != "windowSelector" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.prompt != "" || a.bookmark() != before || d.Selection() != "t" || a.target != target {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlP, "ww", "Mn.g", "1")
		if !slices.Equal(a.windowRows, []int{1, 2}) || a.current() != d {
			t.Fatal(screenText(a))
		}
		press(a, "2")
		if a.prompt != "" || a.current() != a.windows[1] || !a.tiled || a.target != target || d.Text() != "draft" || !d.dirty() {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlQ, "/window selector", tcell.KeyEnter, "SVR", tcell.KeyEnter)
		if a.current() != d || d.Selection() != "t" || a.prompt != "" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlP, "w1", tcell.KeyCtrlQ, tcell.KeyDown)
		if a.current() != a.windows[1] {
			t.Fatal(screenText(a))
		}
	}
}

func TestWindowSelectorLongList(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for i := 2; i <= 12; i++ {
		a.add(newDocument(fmt.Sprintf("/src/界%d.go", i), ""))
	}
	a.raise(a.windows[0])
	press(a, tcell.KeyCtrlP, "ww", tcell.KeyPgDn, tcell.KeyPgDn, tcell.KeyPgDn, tcell.KeyDown, tcell.KeyDown)
	s := screenText(a)
	if !strings.Contains(s, "12  界12.go") || a.listTop == 0 || a.current() != a.windows[0] {
		t.Fatal(s)
	}
	a.screen.SetSize(39, 13)
	press(a, "1", tcell.KeyEnter)
	a.screen.SetSize(80, 25)
	if a.prompt != "windowSelector" || !strings.Contains(screenText(a), "12 / 12") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	if a.current() != a.windows[11] || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ww", "zzz", tcell.KeyEnter, "2")
	if !strings.Contains(screenText(a), "No matching windows") || a.current() != a.windows[11] {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU)
	if a.windowIndex != 11 {
		t.Fatal(screenText(a))
	}
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "界2")
	a.inputEvent(tcell.NewEventPaste(false))
	if !slices.Equal(a.windowRows, []int{1, 11}) || string(a.input) != "界2" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyTab, tcell.KeyEnd, tcell.KeyBacktab, tcell.KeyUp, tcell.KeyEnter)
	if a.current() != a.windows[1] || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestWindowSelectorShortcut(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, seq := range []string{"\x1b[46;5u", "\x1b[27;5;46~"} {
		events := make(chan tcell.Event, 16)
		tcell.NewInputProcessor(events).ScanUTF8([]byte(seq))
		if len(events) != 1 {
			t.Fatalf("%q generated %d events", seq, len(events))
		}
		a.inputEvent(<-events)
		if a.prompt != "windowSelector" || a.current().dirty() {
			t.Fatalf("%q\n%s", seq, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, ".w", tcell.KeyCtrlQ, ".")
	if a.prompt != "" || a.current().Text() != ".w" || a.prefix.notice != "Use Find first" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "hh/Ctrl+.")
	s := screenText(a)
	if !strings.Contains(s, "Window → Window Selector") || !strings.Contains(s, "Ctrl+P, W, W") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	j := simulatedJob(t, a)
	a.status = "Running"
	a.key(tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModCtrl))
	if a.prompt != "" || a.status != "Running" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlC)
	if !j.stopping {
		t.Fatal(screenText(a))
	}
}

func TestWindowSelectorDraftNames(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.addOpened(newDocument("/src/NONAME.GO", ""))
	press(a, tcell.KeyCtrlN, tcell.KeyCtrlP, "ww")
	s := screenText(a)
	if !strings.Contains(s, "1  src/NONAME.GO") || !strings.Contains(s, "2  NONAME.GO") {
		t.Fatal(s)
	}
	press(a, "src", tcell.KeyEnter)
	if a.current().path != "/src/NONAME.GO" || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

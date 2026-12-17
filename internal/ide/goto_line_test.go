package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func openLinePrompt(a *app) {
	a.key(tcell.NewEventKey(tcell.KeyRune, 'j', tcell.ModCtrl))
}

func TestGoToLine(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		a.target.Dir = t.TempDir()
		target := a.target
		other := a.current()
		d := newDocument("long.go", strings.Repeat("text\n", 118)+"last")
		a.add(d)
		a.execute("tile")
		d.Insert("needle\n")
		d.Move(24, 2)
		d.ToggleBreakpoint()
		a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
		a.lastFind = search{query: "needle"}
		a.draw()
		origin, src := a.bookmark(), d.Text()
		press(a, tcell.KeyCtrlJ)
		if s := screenText(a); !strings.Contains(s, "Valid range 1 to 120") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEsc)
		press(a, tcell.KeyCtrlP, "s")
		if s := screenText(a); !strings.Contains(s, "Go to Line") || !strings.Contains(s, "Ctrl+J") {
			t.Fatal(s)
		}
		typeText(a, "l")
		if s := screenText(a); !strings.Contains(s, "1 to 120") {
			t.Fatal(s)
		}
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "120")
		a.inputEvent(tcell.NewEventPaste(false))
		press(a, tcell.KeyEnter)
		s := screenText(a)
		checkCursor(t, a, a.restored(a.desktop())[d])
		if !strings.Contains(s, "last") || d.Row() != 119 || d.Col() != 0 || d.Selected() || a.current() != d || other.top != 0 || !a.editable() {
			t.Fatal(s)
		}
		if d.Text() != src || !d.Marked(25) || a.target != target || !d.CanUndo() {
			t.Fatal("jump changed editor state")
		}
		press(a, tcell.KeyCtrlQ, "p")
		if a.bookmark() != origin {
			t.Fatal("Back lost selection or scroll position")
		}
		press(a, tcell.KeyCtrlQ, "o")
		if d.Row() != 119 {
			t.Fatal("Forward lost destination")
		}
		press(a, tcell.KeyCtrlL)
		if d.Row() != 0 || d.Col() != 0 {
			t.Fatal("Find Next lost query")
		}
		press(a, tcell.KeyCtrlZ)
		if d.dirty() {
			t.Fatal("undo did not reverse insertion")
		}
	}
}

func TestGoToLineHistory(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	jump := func(n string) {
		openLinePrompt(a)
		typeText(a, n)
		press(a, tcell.KeyEnter)
	}
	d.Move(0, 0)
	jump("2")
	a.execute("back")
	jump("1")
	if !a.editable() || len(a.lang.back) != 0 || len(a.lang.forward) != 1 {
		t.Fatal("duplicate jump changed history")
	}
	d.Move(0, 1)
	a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
	jump("1")
	if d.Selected() || len(a.lang.forward) != 0 {
		t.Fatal("selection-only jump")
	}
	a.execute("back")
	if !d.Selected() {
		t.Fatal("Back lost selection")
	}
	d.Move(0, 2)
	jump("1")
	a.execute("back")
	if d.Col() != 2 {
		t.Fatal("Back lost column")
	}
}

func TestGoToLineValidation(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	d := newDocument("", strings.Repeat(strings.Repeat("x", 130)+"\n", 60))
	a.add(d)
	d.Move(34, 100)
	a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
	a.draw()
	origin := a.bookmark()
	a.lang.forward = []visit{origin}
	openLinePrompt(a)
	for _, input := range []string{"", "x", "0", "-1", "62", "18446744073709551617"} {
		press(a, tcell.KeyCtrlU)
		typeText(a, input)
		press(a, tcell.KeyEnter)
		if s := screenText(a); !strings.Contains(s, "! Enter a line from 1 to 61") || string(a.input) != input || a.bookmark() != origin {
			t.Fatalf("%q: %s", input, s)
		}
	}
	for _, size := range [][2]int{{80, 25}, {30, 8}, {132, 43}} {
		a.screen.SetSize(size[0], size[1])
		a.draw()
	}
	press(a, tcell.KeyEsc)
	a.draw()
	if !a.editable() || a.bookmark() != origin || len(a.lang.back) != 0 || len(a.lang.forward) != 1 {
		t.Fatal("cancel changed origin or history")
	}
	a.add(newDocument("empty.go", ""))
	openLinePrompt(a)
	typeText(a, "12")
	press(a, tcell.KeyEnter, tcell.KeyBackspace2, tcell.KeyEnter)
	if !a.editable() || a.current().Row() != 0 || a.current().Text() != "" {
		t.Fatal(screenText(a))
	}
}

func TestGoToLineAvailability(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	a.lang.preview = newDocument("preview.go", "first\nlast")
	openLinePrompt(a)
	if s := screenText(a); a.prompt != "goToLine" || !strings.Contains(s, "Valid range 1 to 2") {
		t.Fatal(s)
	}
	press(a, "2", tcell.KeyEnter)
	if a.lang.preview == nil || a.active().Row() != 1 || d.Row() != 0 {
		t.Fatal("jump escaped preview")
	}
	press(a, tcell.KeyEsc)
	simulatedJob(t, a)
	openLinePrompt(a)
	press(a, "3", tcell.KeyEnter)
	if a.prompt != "" || d.Row() != 2 || len(a.lang.back) != 0 {
		t.Fatal("jump during job", screenText(a))
	}
}

func TestGoToLinePasteSeparators(t *testing.T) {
	isolateState(t)
	for _, separator := range []tcell.Key{tcell.KeyEnter, tcell.KeyCtrlJ, tcell.KeyTab} {
		t.Run(keyName(separator), func(t *testing.T) {
			a := setup(t, 80, 25)
			a.add(newDocument("lines.go", strings.Repeat("text\n", 12)))
			origin := a.bookmark()
			openLinePrompt(a)
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "1")
			press(a, separator)
			typeText(a, "2")
			a.inputEvent(tcell.NewEventPaste(false))
			press(a, tcell.KeyEnter)
			if a.prompt != "goToLine" || a.problem == "" || a.bookmark() != origin || len(a.lang.back) != 0 {
				t.Fatalf("paste joined separate numbers: row=%d input=%q", a.current().Row(), string(a.input))
			}

			press(a, tcell.KeyCtrlU)
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "12")
			press(a, tcell.KeyEnter)
			a.inputEvent(tcell.NewEventPaste(false))
			press(a, tcell.KeyEnter)
			if !a.editable() || a.current().Row() != 11 {
				t.Fatal(screenText(a))
			}
		})
	}
}

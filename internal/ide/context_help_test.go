package ide

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestContextHelpEndsWithPicker(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.dialogState = dialogState{prompt: "target", picker: &picker{}}
	press(a, tcell.KeyCtrlP, "??")
	a.applyListing(listing{err: errors.New("discovery failed")})
	if s := screenText(a); a.topic != nil || !strings.Contains(s, "discovery failed") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	if !a.editable() {
		t.Fatal(screenText(a))
	}
}

func TestContextHelp(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := newDocument("main.go", strings.Repeat("line\n", 120))
		a.add(d)
		d.Move(60, 0)
		d.Insert("draft")
		d.top = 49
		a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
		before := a.bookmark()
		press(a, tcell.KeyCtrlP, "fa")
		typeText(a, "partial")
		press(a, tcell.KeyLeft)
		dialog := screenText(a)
		press(a, tcell.KeyCtrlP, "?")
		if s := screenText(a); !strings.Contains(s, "Help • Save As") || !strings.Contains(s, "Ctrl+P, F, A") {
			t.Fatal(s)
		}
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "ignored")
		a.inputEvent(tcell.NewEventPaste(false))
		press(a, tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEnter)
		if dialog != screenText(a) {
			t.Fatal("Back did not restore the draft", screenText(a))
		}
		press(a, tcell.KeyCtrlP, "?")
		clickHint(t, a, "? Shortcuts")
		if !strings.Contains(screenText(a), "Ctrl+P") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyPgDn, tcell.KeyEsc)
		clickHint(t, a, "Esc Back")
		if dialog != screenText(a) || string(a.input) != "partial" || a.caret != 6 || a.bookmark() != before {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlW)
		clickHint(t, a, "Ctrl+P, ? Help")
		typeText(a, "d")
		press(a, tcell.KeyTab)
		if a.prompt != "discard" || !strings.Contains(screenText(a), "Earlier saves stand") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
		if a.batch != nil || a.bookmark() != before || !d.dirty() {
			t.Fatal("lost review state")
		}
		press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter, tcell.KeyDown, "?")
		click(a, 12, 2)
		if !strings.Contains(screenText(a), "Nothing to redo") || a.item != 1 || a.menu != 1 {
			t.Fatal(screenText(a))
		}
		screen := a.screen.(tcell.SimulationScreen)
		screen.SetSize(40, 14)
		press(a, tcell.KeyPgDn)
		a.draw()
		screen.SetSize(size[0], size[1])
		press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
		if a.bookmark() != before || !a.editable() {
			t.Fatal(screenText(a))
		}
	}
}

func TestContextStop(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	a.paused = &debug.Stop{Line: 1}
	a.source = a.current()
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter, "?")
	if !strings.Contains(screenText(a), "Stop the current job first") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?")
	clickHint(t, a, "Ctrl+C Stop")
	if a.topic != nil || a.menu >= 0 || !j.stopping || a.paused != nil {
		t.Fatal(screenText(a))
	}
}

func TestPromptTopics(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.bookmarkAction = "setBookmark"
	check := func(id promptID) {
		a.prompt = id
		if title, text := a.helpTopic(); title == "" || text == "" {
			t.Fatal(id)
		}
	}
	for id := range prompts {
		check(id)
	}
	for _, id := range []promptID{promptBookmarks, promptTarget, promptConfirmReplace, promptOpen, promptQuick, promptRecent} {
		check(id)
	}
}

func TestScanHelp(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, id := range []promptID{promptQuick, promptFindFiles} {
		a.prompt = id
		if _, text := a.helpTopic(); !strings.Contains(text, ".gitignore") || !strings.Contains(text, "Ctrl+O") {
			t.Fatal(id, text)
		}
	}
}

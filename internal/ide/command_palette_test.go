package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestCommandPalette(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		press(a, "/α")
		a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
		before := a.bookmark()
		for _, open := range []func(){
			func() { a.key(tcell.NewEventKey(tcell.KeyRune, '/', tcell.ModCtrl)) },
			func() { press(a, "\x1f") },
			func() { press(a, tcell.KeyCtrlQ, "/") },
			func() { press(a, tcell.KeyCtrlP, "sk") },
		} {
			open()
			if a.prompt != "palette" || a.focus != 0 || !strings.Contains(screenText(a), "Command Palette") {
				t.Fatal(screenText(a))
			}
			press(a, "SaVe")
			s := screenText(a)
			if !strings.Contains(s, "› File → Save ") || !strings.Contains(s, "Ctrl+S") || !strings.Contains(s, "Save As") || strings.Contains(s, "Viewport") {
				t.Fatal(s)
			}
			press(a, tcell.KeyDown, tcell.KeyRight)
			if string(a.input) != "Save As" || a.caret != 7 || a.prompt != "palette" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "?", tcell.KeyEsc, tcell.KeyEsc)
			if a.prompt != "palette" || string(a.input) != "Save As" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			if a.prompt != "" || a.bookmark() != before || a.current().Selection() != "α" {
				t.Fatal(screenText(a))
			}
		}
	}
}

func TestCommandPaletteExecute(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, "sample")
	a.key(tcell.NewEventKey(tcell.KeyHome, 0, tcell.ModShift))
	for _, tc := range []struct{ query, prompt string }{
		{"find", "find"}, {"repl", "replace"}, {"Ctrl+P, F, A", "save"}, {"exit", "discard"},
	} {
		press(a, tcell.KeyCtrlQ, "/"+tc.query, tcell.KeyEnter)
		if a.prompt != tc.prompt || a.current().Selection() != "sample" {
			t.Fatalf("%s\n%s", tc.query, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyCtrlQ, "/brkp", tcell.KeyEnter)
	if !a.current().Marked(1) || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "/brkp", tcell.KeyRight)
	if string(a.input) != "Clear Breakpoint" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "debug breakpoint", tcell.KeyEnter)
	if a.current().Marked(1) {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "/gutter", tcell.KeyEnter)
	if a.lineNumbers {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "/Ctrl+K, T", tcell.KeyEnter)
	if !a.current().Marked(1) {
		t.Fatal(screenText(a))
	}
}

func TestCommandPaletteInput(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlQ, "/")
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "界?/", tcell.KeyEnter)
	a.inputEvent(tcell.NewEventPaste(false))
	press(a, tcell.KeyEnter)
	if a.prompt != "palette" || string(a.input) != "界?/" || !strings.Contains(screenText(a), "No matching commands") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "step into", tcell.KeyEnter)
	if a.prompt != "palette" || !strings.Contains(screenText(a), "Pause at a breakpoint") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "save", tcell.KeyLeft, tcell.KeyRight)
	if a.caret != 4 || a.current().dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	j := simulatedJob(t, a)
	press(a, tcell.KeyCtrlQ, "/stop")
	if a.prompt != "palette" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlC)
	if !j.stopping || a.current().dirty() {
		t.Fatal(screenText(a))
	}
}

func TestCommandPaletteTerminalKeys(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, seq := range []string{"\x1f", "\x1b[47;5u", "\x1b[27;5;47~"} {
		events := make(chan tcell.Event, 16)
		tcell.NewInputProcessor(events).ScanUTF8([]byte(seq))
		if len(events) != 1 {
			t.Fatalf("%q generated %d events", seq, len(events))
		}
		a.inputEvent(<-events)
		if a.prompt != "palette" || a.current().dirty() {
			t.Fatalf("%q\n%s", seq, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, "/")
	if a.prompt != "" || !strings.HasPrefix(a.current().Text(), "/") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "hh/Ctrl+/")
	if s := screenText(a); !strings.Contains(s, "Search → Command Palette") || !strings.Contains(s, "Ctrl+Q, /") || !strings.Contains(s, "Ctrl+P, S, K") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEnter)
	if a.view != "Help" || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestCommandPaletteMouse(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "s")
	clickModalText(t, a, "Command Palette")
	press(a, "find")
	clickModalText(t, a, "Find Next")
	if !strings.Contains(screenText(a), "Use Find first") {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "Fill")
	if string(a.input) != "Find Next" || a.focus != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "find")
	x, y := modalPosition(t, a, "Find in Files")
	click(a, x, y)
	click(a, x, y)
	if a.prompt != "findFiles" {
		t.Fatal(screenText(a))
	}
}

package ide

import (
	"context"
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
	for _, tc := range []struct {
		query  string
		prompt promptID
	}{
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

func TestCommandPaletteDiscovery(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ query, route string }{
		{"Ctrl+C", "Enter"}, {"Ctrl+C", "Run button"}, {"Ctrl+C", "double-click"}, {"Ctrl+C", "held click"}, {"Ctrl+C", "queued release"},
		{"copy", "Enter"}, {"copy", "Run mnemonic"}, {"copy", "held click"}, {"copy", "queued release"},
	} {
		t.Run(tc.query+"/"+tc.route, func(t *testing.T) {
			a := setupWithProgram(t, 80, 25)
			a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
			a.discovery = make(chan discovery)
			selected := "Run → Stop"
			if tc.query == "copy" {
				selected = "Edit → Copy"
			}
			press(a, tcell.KeyCtrlA, tcell.KeyUS, tc.query)
			x, y := modalPosition(t, a, "› "+selected)
			var queued []tcell.Event
			switch tc.route {
			case "Enter":
				queued = append(queued, tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			case "Run mnemonic":
				press(a, tcell.KeyTab)
				queued = append(queued, tcell.NewEventKey(tcell.KeyRune, 'r', 0))
			case "Run button":
				x, y = modalPosition(t, a, "« Run »")
				mouse(a, x, y, tcell.Button1)
			case "double-click":
				for range 2 {
					queued = append(queued, tcell.NewEventMouse(x, y, tcell.Button1, 0), tcell.NewEventMouse(x, y, 0, 0))
				}
			case "held click", "queued release":
				click(a, x, y)
				mouse(a, x, y, tcell.Button1)
				if tc.route == "queued release" {
					queued = append(queued, tcell.NewEventMouse(x, y, tcell.ButtonNone, 0))
				}
			}
			a.discovered(discovery{})
			for _, event := range queued {
				a.draw()
				a.inputEvent(event)
			}
			if tc.route == "Run button" || tc.route == "held click" {
				mouse(a, x, y, 0)
			}
			if screen := screenText(a); a.prompt != "palette" || a.clip.writing != nil || a.clip.text != "" ||
				!strings.Contains(screen, "› "+selected) || string(a.input) != tc.query {
				t.Fatal("discovery redirected a stale action", screen)
			}
			// A new gesture can still choose Copy after discovery.
			if tc.route == "Enter" || tc.route == "Run mnemonic" {
				if tc.query == "Ctrl+C" {
					press(a, tcell.KeyUp)
				}
				press(a, tcell.KeyEnter)
			} else {
				x, y = modalPosition(t, a, "Edit → Copy")
				click(a, x, y)
				click(a, x, y)
			}
			if a.prompt != "" || a.clip.text != a.current().Text() {
				t.Fatal("fresh Copy lost", screenText(a))
			}
		})
	}
}

func TestCommandPaletteStablePress(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ route, label string }{
		{"held", "«Run»"}, {"queued release", "«Run»"},
		{"queued footer release", "Enter Run"}, {"queued double-click release", "› Search → Find"},
	} {
		t.Run(tc.route, func(t *testing.T) {
			a := setup(t, 40, 14)
			a.discovery = make(chan discovery)
			press(a, tcell.KeyUS, "find")
			x, y := modalPosition(t, a, tc.label)
			if tc.route == "queued double-click release" {
				click(a, x, y)
			}
			mouse(a, x, y, tcell.Button1)
			if tc.route == "held" {
				a.discovered(discovery{})
				mouse(a, x, y, tcell.ButtonNone)
			} else {
				release := tcell.NewEventMouse(x, y, tcell.ButtonNone, 0)
				a.discovered(discovery{})
				a.draw()
				a.inputEvent(release)
			}
			if a.prompt != "find" {
				t.Fatal("discovery cancelled an unchanged action", screenText(a))
			}
		})
	}
}

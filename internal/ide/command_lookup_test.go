package ide

import (
	"errors"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestCommandLookup(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {60, 14}, {80, 25}} {
		a := setup(t, size[0], size[1])
		press(a, tcell.KeyCtrlP, "hh", tcell.KeyDown)
		help := screenText(a)
		requireHint(t, a, "/ Search")
		press(a, "/")
		for _, tc := range []struct {
			query, path, keys, detail string
		}{
			{"Arguments", "Run → Arguments", "Ctrl+P, R, A", "Unavailable"},
			{"args", "Run → Arguments", "Ctrl+P, R, A", "Enter arguments"},
			{"toggle break", "Debug → Toggle Breakpoint", "Ctrl+K, T", "Set or clear"},
			{"Ctrl+K, T", "Debug → Toggle Breakpoint", "Ctrl+P, D, B", "Available"},
			{"ctrl k t", "Debug → Toggle Breakpoint", "Ctrl+K, T", "Available"},
			{"Line Numbers", "Options → Line Numbers", "Ctrl+P, O, L", "Line numbers start"},
			{"gutter", "Options → Line Numbers", "Ctrl+P, O, L", "Available"},
			{"Options → Line", "Options → Line Numbers", "Ctrl+P, O, L", "Available"},
			{"Ctrl+Q, ,", "Search → Find Previous", "Ctrl+Q, ,", "Use Find first"},
			{"ctrl+f", "Search → Find", "Ctrl+Q, F", "Available"},
			{"Go to Definition", "Search → Go to Definition", "Ctrl+Q, G", "gopls unavailable"},
			{"Go Documentation", "Help → Go Documentation", "Ctrl+Q, H", "gopls unavailable"},
			{"version", "Help → About", "Ctrl+P, H, A", "Available"},
			{"Complete", "Edit → Complete", "Ctrl+K, M", "gopls unavailable"},
			{"Find References", "Browse → Find References", "Ctrl+P, B, R", "gopls unavailable"},
			{"usages", "Browse → Find References", "Ctrl+P, B, R", "gopls unavailable"},
			{"Organize Imports", "Edit → Organize Imports", "Ctrl+P, E, Z", "gopls unavailable"},
		} {
			press(a, tcell.KeyCtrlU, tc.query)
			screen := screenText(a)
			for _, want := range []string{tc.path, tc.keys, tc.detail} {
				if !strings.Contains(screen, want) {
					t.Fatalf("query %q missing %q\n%s", tc.query, want, screen)
				}
			}
		}
		press(a, tcell.KeyCtrlU, "arguments", tcell.KeyPgDn, tcell.KeyPgDn, tcell.KeyPgDn)
		if !strings.Contains(screenText(a), "forget") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlU, "gutter", tcell.KeyCtrlR, tcell.KeyCtrlP, tcell.KeyEnter)
		if !a.lineNumbers || a.job != nil || screenText(a) != help {
			t.Fatal("Enter ran a command or changed Help", screenText(a))
		}
	}
}

func TestCommandLookupCatalog(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "hh/ctrl+p, e, o, b")
	for _, w := range []int{40, 60, 80, 40} {
		a.screen.SetSize(w, 14)
		s := screenText(a)
		if !strings.Contains(s, "Edit → Tools → Toggle Breakpoint") || !strings.Contains(s, "Ctrl+P, E, O, B") {
			t.Fatal(s)
		}
	}
	press(a, tcell.KeyCtrlU, "save")
	for _, want := range []string{"File → Save", "File → Save As"} {
		if !strings.Contains(screenText(a), want) {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyDown)
	}
	press(a, " all")
	if !strings.Contains(screenText(a), "File → Save All") {
		t.Fatal(screenText(a))
	}
}

func TestCommandLookupRestoresDraft(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, "/?")
	a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
	before := a.bookmark()
	press(a, tcell.KeyCtrlF, "draft", tcell.KeyLeft)
	dialog := screenText(a)
	press(a, tcell.KeyCtrlP, "??", tcell.KeyDown)
	page := screenText(a)
	clickHint(t, a, "/ Search")
	press(a, "界?/", tcell.KeyDown)
	if s := screenText(a); !strings.Contains(s, "No matching commands") || string(a.topic.lookup.query.input) != "界?/" || !strings.Contains(s, "Ctrl+U clears") {
		t.Fatal(s)
	}
	press(a, tcell.KeyCtrlU)
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "args", tcell.KeyEnter)
	a.inputEvent(tcell.NewEventPaste(false))
	if !strings.Contains(screenText(a), "Run → Arguments") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if screenText(a) != page {
		t.Fatal("lost shortcut position", screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if screenText(a) != dialog || a.bookmark() != before {
		t.Fatal("changed selection or dialog", screenText(a))
	}
}

func TestCommandLookupPasteOwner(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.dialogState = dialogState{prompt: "target", picker: &picker{}}
	press(a, tcell.KeyCtrlP, "??/")
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "args")
	a.applyListing(listing{err: errors.New("target discovery failed")})
	press(a, " tail", tcell.KeyEnter)
	a.inputEvent(tcell.NewEventPaste(false))
	if a.topic != nil || a.pasting || a.current().dirty() {
		t.Fatal("lookup paste escaped after its owner closed", screenText(a))
	}
}

func TestCommandLookupInputAndStop(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	j := simulatedJob(t, a)
	a.view = "User Screen"
	press(a, "draft", tcell.KeyCtrlP, "hh/exit")
	if s := screenText(a); !strings.Contains(s, "Ctrl+P, F, X") || strings.Contains(s, "Ctrl+Q, Q") {
		t.Fatal(s)
	}
	for _, tc := range []struct{ query, route, inactive string }{
		{"user screen", "Ctrl+P, W, U", "Ctrl+Q, U"},
		{"live problems", "Ctrl+P, C, P", "Ctrl+K, P"},
		{"jump to bookmark", "Ctrl+P, S, J", "Ctrl+D"},
	} {
		press(a, tcell.KeyCtrlU, tc.query)
		if s := screenText(a); !strings.Contains(s, tc.route) || strings.Contains(s, tc.inactive) {
			t.Errorf("inactive binding during input\n%s", s)
		}
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if !a.acceptingInput() || string(j.line.input) != "draft" || len(j.input) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "??/stop", tcell.KeyCtrlC)
	if !j.stopping || a.topic != nil {
		t.Fatal("Stop lost to lookup", screenText(a))
	}
}

func TestCommandLookupFromMessages(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.items, a.view = []string{"Build complete"}, "Messages"
	press(a, tcell.KeyCtrlP, "hh/toggle breakpoint")
	if s := screenText(a); !strings.Contains(s, "Ctrl+P, D, B") || strings.Contains(s, "Ctrl+K, T") || !strings.Contains(s, "Available") {
		t.Fatal(s)
	}
	press(a, tcell.KeyCtrlU, "live problems")
	if s := screenText(a); !strings.Contains(s, "Ctrl+K, P") {
		t.Fatal("active prefix missing from Messages", s)
	}
}

func TestCommandLookupNonGo(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.add(newDocument("notes.txt", "plain text"))
	press(a, tcell.KeyCtrlP, "hh/")
	for _, name := range []string{"Go to Definition", "Go Documentation", "Complete"} {
		press(a, tcell.KeyCtrlU, name)
		if s := screenText(a); !strings.Contains(s, "Focus Go source") {
			t.Fatal(name, s)
		}
	}
}

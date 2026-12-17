package ide

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestCommandCatalog(t *testing.T) {
	checkCommandCatalog(t)
	t.Run("submenu", func(t *testing.T) {
		isolateState(t)
		submenuFixture(t, "Edit")
		checkCommandCatalog(t)
	})
}

func checkCommandCatalog(t *testing.T) {
	t.Helper()
	a := setup(t, 80, 25)
	keys, ids, access := map[string]bool{}, map[commandID]bool{}, map[rune]bool{}
	help := strings.Join(a.helpRows(80), "\n")
	for _, m := range menus {
		if access[m.mnemonic()] {
			t.Fatalf("duplicate menu letter %c", m.mnemonic())
		}
		access[m.mnemonic()] = true
		letters := map[[2]rune]bool{}
		for opener, c := range m.entries {
			local := [2]rune{opener.mnemonic, c.mnemonic}
			if letters[local] || !strings.ContainsRune(strings.ToLower(c.label), c.mnemonic) || unicode.ToLower(rune(c.label[c.underline])) != c.mnemonic {
				t.Fatalf("conflicting or missing mnemonic: %+v", c)
			}
			letters[local] = true
			if c.child != nil {
				if opener.child != nil || len(c.child.commands) == 0 || c.id != "" || c.shortcut() != "" || !strings.Contains(help, c.menuKeys()) {
					t.Fatalf("invalid submenu: %+v", c)
				}
				continue
			}
			if effects[c.id] == "" {
				t.Errorf("no help for %s", c.id)
			}
			binding := c.shortcut()
			if binding == "" {
				if c.key != 0 || !strings.Contains(help, c.menuKeys()) {
					t.Fatalf("menu-only command missing from help: %v", c)
				}
				binding = c.menuKeys()
			}
			if c.id == "stop" {
				if binding != "Ctrl+C" || !keys[binding] {
					t.Fatal("expected shared Copy/Stop binding")
				}
				binding += " (active)"
				a.job = &job{}
			}
			if c.id == "" || ids[c.id] || keys[binding] {
				t.Fatalf("conflicting or missing binding: %+v", c)
			}
			ids[c.id] = true
			keys[binding] = true
			if c.key == 0 {
				if !strings.Contains(help, binding) {
					t.Errorf("missing two-stroke binding: %v", c)
				}
				continue
			}
			if c.id == "stepIn" || c.id == "next" {
				a.paused = &debug.Stop{}
			}
			if c.bookmarkChoice() {
				if a.shortcut(c.keyEvent()) != "" {
					t.Fatal("bookmark shortcut intercepted normal typing")
				}
				press(a, tcell.KeyCtrlD)
			}
			if !strings.Contains(help, c.shortcut()) || a.shortcut(c.keyEvent()) != c.id {
				t.Errorf("help or shortcut mismatch: %v", c)
			}
			if c.bookmarkChoice() {
				press(a, tcell.KeyEsc)
			}
			a.job = nil
			a.paused = nil
		}
	}
	// Check the reverse direction too. A stale lookup key or secondary
	// shortcut can survive even when every menu row has help.
	for _, s := range sequences {
		if !ids[s.id] {
			t.Errorf("%s refers to unknown command %q", s.name(), s.id)
		}
	}
	for id := range commandTerms {
		if !ids[id] {
			t.Errorf("lookup terms for unknown command %q", id)
		}
	}
	for id := range groupStart {
		if !ids[id] {
			t.Errorf("menu group starts at unknown command %q", id)
		}
	}
}

func TestMenuFocus(t *testing.T) {
	a := setup(t, 80, 25)
	for i, m := range menus {
		press(a, tcell.KeyCtrlP, string(unicode.ToUpper(m.mnemonic())))
		if a.menu != i {
			t.Fatal(m.name)
		}
		press(a, tcell.KeyUp)
		if a.item != a.menuSize()-1 {
			t.Fatal("menu did not wrap")
		}
		s := screenText(a)
		for _, c := range m.commands {
			if !strings.Contains(s, c.label) || !strings.Contains(s, a.menuShortcut(c)) {
				t.Fatal(m.name, s)
			}
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
		if a.menu != -1 || !a.editable() {
			t.Fatal("focus lost")
		}
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "d")
	press(a, tcell.KeyDown)
	if s := screenText(a); !strings.Contains(s, "Pause at a breakpoint") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEnter)
	if a.menu < 0 || a.job != nil {
		t.Fatal("disabled item executed")
	}
	typeText(a, "b")
	if !a.current().Marked(1) || a.menu != -1 {
		t.Fatal("breakpoint mnemonic failed")
	}
}

func TestPromptRecovery(t *testing.T) {
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "fn")
	dir := t.TempDir()
	typeText(a, dir)
	press(a, tcell.KeyEnter)
	if a.problem == "" || string(a.input) != dir {
		t.Fatal("path lost on retry")
	}
	typeText(a, "/dmo")
	press(a, tcell.KeyLeft, tcell.KeyLeft)
	typeText(a, "e")
	press(a, tcell.KeyEnter)
	if filepath.Base(filepath.Dir(a.current().path)) != "demo" {
		t.Fatal(screenText(a))
	}
	typeText(a, "// edited")
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	press(a, tcell.KeyEsc)
	if a.exiting || !a.current().dirty() {
		t.Fatal("cancel lost edits")
	}
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	typeText(a, "s")
	if !a.exiting || a.current().dirty() {
		t.Fatal("save before exit failed")
	}
}

func TestResponsiveScreen(t *testing.T) {
	a := setup(t, 80, 25)
	s := a.screen.(tcell.SimulationScreen)
	for _, size := range [][2]int{{80, 25}, {132, 43}, {40, 14}, {20, 7}, {80, 25}} {
		s.SetSize(size[0], size[1])
		text := screenText(a)
		if size[0] < 40 {
			if !strings.Contains(text, "Resize") {
				t.Fatal(text)
			}
			continue
		}
		if !strings.Contains(text, "Ctrl+P Menu") || !strings.Contains(text, "NONAME.GO") {
			t.Fatal(text)
		}
		press(a, tcell.KeyCtrlP, "?")
		text = screenText(a)
		if !strings.Contains(text, "Ctrl+P") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlP, tcell.KeyEnter)
		text = screenText(a)
		if !strings.Contains(text, "New Project") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
	}
}

func TestHelpReturnsToDiagnostic(t *testing.T) {
	a := setup(t, 80, 25)
	a.messages("main.go:8:2: typo")
	press(a, tcell.KeyCtrlP, "?", tcell.KeyPgDn, tcell.KeyEsc)
	if a.view != "Messages" || a.selected != 0 {
		t.Fatal("help lost the diagnostic", screenText(a))
	}
}

func TestFooterFitsAndUsesBindings(t *testing.T) {
	a := setup(t, 80, 25)
	for _, w := range []int{40, 80, 132} {
		a.screen.(tcell.SimulationScreen).SetSize(w, 25)
		lines := strings.Split(screenText(a), "\n")
		strip := lines[24]
		for _, id := range []commandID{cmdHelp, cmdRun, cmdSave, cmdOpen, cmdBuild, cmdExit} {
			c := commandByID(id)
			if w < 80 && id != "run" && id != "build" || w < 132 && (id == "exit" || id == "open") {
				continue
			}
			if !strings.Contains(strip, commandHint(c.id).key+" "+commandHint(id).label) {
				t.Errorf("%d missing %s in %q", w, id, strip)
			}
		}
	}
}

func TestPasteNeverDispatchesCommands(t *testing.T) {
	a := setup(t, 80, 25)
	a.pasting = true
	typeText(a, "// pasted")
	press(a, tcell.KeyEnter, tcell.KeyCtrlQ, tcell.KeyCtrlB)
	if a.job != nil || a.exiting || a.paste.String() != "// pasted\n" {
		t.Fatal("paste reached the command handler")
	}
}

func focusSelectNextWord(a *app) {
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter, tcell.KeyEnd)
	for menus[a.menu].commands[a.item].id != "selectWordRight" && a.item > 0 {
		press(a, tcell.KeyUp)
	}
}

func TestWordCommands(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("", "pkg.π_2(x)\n"+strings.Repeat("\n", 50)+"\t"+strings.Repeat("東", 80))
	a.add(d)
	a.target.Dir = t.TempDir()
	target := a.target
	screen := a.screen.(tcell.SimulationScreen)
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		screen.SetSize(size[0], size[1])
		d.Move(0, 4)
		focusSelectNextWord(a)
		if s := screenText(a); !strings.Contains(strings.Join(strings.Fields(s), " "), "Select Next Word Ctrl+Q, Shift+→") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEnter)
		if d.Selection() != "π_2" {
			t.Fatal(d.Selection())
		}
		a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
		if d.Selection() != "π_" {
			t.Fatal(d.Selection())
		}
		press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
		typeText(a, "s")
		if d.Selected() || d.Col() != 4 {
			t.Fatal(d.Selection(), d.Col())
		}
		d.Move(0, 10)
		press(a, tcell.KeyCtrlQ, tcell.KeyRight)
		a.draw()
		x, y, on := screen.GetCursor()
		if !on || x >= size[0]-1 || y >= size[1]-2 || d.top == 0 || d.left == 0 || d.Col() != 81 || d.Row() != 51 {
			t.Fatal(x, y, screenText(a))
		}
		if d.dirty() || d.CanUndo() || a.target != target {
			t.Fatal("navigation changed document or target")
		}
	}
	d.Move(0, 4)
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
	clickModalText(t, a, "Select Next Word")
	if d.Selection() != "π_2" {
		t.Fatal(screenText(a))
	}
}

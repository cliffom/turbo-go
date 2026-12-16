package ide

import (
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

func TestCommandCatalog(t *testing.T) {
	a := setup(t, 80, 25)
	keys, ids, access := map[string]bool{}, map[string]bool{}, map[rune]bool{}
	help := strings.Join(a.helpRows(80), "\n")
	for _, m := range menus {
		if access[m.mnemonic()] {
			t.Fatalf("duplicate menu letter %c", m.mnemonic())
		}
		access[m.mnemonic()] = true
		letters := map[rune]bool{}
		for _, c := range m.commands {
			// Option may produce text. Restart gopls is infrequent maintenance
			// with a dedicated offline menu hint, so it alone needs no direct alias.
			if c.key == tcell.KeyRune && c.mod&tcell.ModAlt != 0 && c.alternate == 0 && c.sequence() == "" && c.id != "restart" {
				t.Errorf("%s needs a direct shortcut without Alt", c.label)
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
			if ids[c.id] || keys[binding] || letters[c.mnemonic] || !strings.ContainsRune(strings.ToLower(c.label), c.mnemonic) {
				t.Fatalf("conflicting or missing binding: %+v", c)
			}
			ids[c.id] = true
			letters[c.mnemonic] = true
			keys[binding] = true
			if c.key == 0 {
				if !strings.Contains(help, binding) {
					t.Errorf("missing two-stroke binding: %v", c)
				}
				continue
			}
			if c.bookmarkChoice() {
				if a.shortcut(tcell.NewEventKey(c.key, c.mnemonic, c.mod)) != "" {
					t.Fatal("bookmark shortcut intercepted normal typing")
				}
				press(a, tcell.KeyCtrlD)
			}
			if !strings.Contains(help, c.shortcut()) || a.shortcut(tcell.NewEventKey(c.key, c.mnemonic, c.mod)) != c.id {
				t.Errorf("help or shortcut mismatch: %v", c)
			}
			if c.bookmarkChoice() {
				press(a, tcell.KeyEsc)
			}
			a.job = nil
			if c.alternate != 0 {
				key := keyName(c.alternate)
				if keys[key] || !strings.Contains(help, key) || a.shortcut(tcell.NewEventKey(c.alternate, 0, tcell.ModCtrl)) != c.id {
					t.Error("bad alias", key)
				}
				keys[key] = true
			}
		}
	}
}

func TestMenuFocus(t *testing.T) {
	a := setup(t, 80, 25)
	for i, m := range menus {
		a.key(tcell.NewEventKey(tcell.KeyRune, unicode.ToUpper(m.mnemonic()), tcell.ModAlt))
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
	press(a, tcell.KeyCtrlN)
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
		if !strings.Contains(text, "F10 Menu") || !strings.Contains(text, "package main") {
			t.Fatal(text)
		}
		press(a, tcell.KeyF1)
		text = screenText(a)
		if !strings.Contains(text, "Ctrl+P") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc, tcell.KeyF10, tcell.KeyEnter)
		text = screenText(a)
		if !strings.Contains(text, "New Program") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
	}
}

func TestHelpReturnsToDiagnostic(t *testing.T) {
	a := setup(t, 80, 25)
	a.messages("main.go:8:2: typo")
	press(a, tcell.KeyF1, tcell.KeyPgDn, tcell.KeyEsc)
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
		for _, id := range []string{"help", "run", "save", "open", "build", "exit"} {
			c := commandByID(id)
			if w < 80 && id != "help" && id != "run" {
				continue
			}
			if !strings.Contains(strip, c.shortcut()+" "+commandHint(id).label) {
				t.Errorf("%d missing %s in %q", w, id, strip)
			}
		}
	}
}

func TestPasteNeverDispatchesCommands(t *testing.T) {
	a := setup(t, 80, 25)
	a.pasting = true
	typeText(a, "// pasted")
	press(a, tcell.KeyEnter, tcell.KeyCtrlQ, tcell.KeyF9)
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
		if s := screenText(a); !strings.Contains(s, "Select Next Word Ctrl+Opt+Shift+→") {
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
		a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModCtrl|tcell.ModAlt))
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
	click(a, 42, 16)
	if d.Selection() != "π_2" {
		t.Fatal(screenText(a))
	}
}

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
			// macOS terminals can turn Option+letter into text. Restart gopls
			// predates the requirement for a direct shortcut without Alt.
			if c.key == tcell.KeyRune && c.mod&tcell.ModAlt != 0 && c.alternate == 0 && c.id != "restart" {
				t.Errorf("%s needs a direct shortcut without Alt", c.label)
			}
			binding := c.shortcut()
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
			if !strings.Contains(help, c.shortcut()) || a.shortcut(tcell.NewEventKey(c.key, c.mnemonic, c.mod)) != c.id {
				t.Errorf("help or shortcut mismatch: %v", c)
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
			if !strings.Contains(s, c.label) || !strings.Contains(s, c.shortcut()) {
				t.Fatal(m.name, s)
			}
		}
		press(a, tcell.KeyEsc)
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
	press(a, tcell.KeyCtrlQ, tcell.KeyEsc)
	if a.exiting || !a.current().dirty() {
		t.Fatal("cancel lost edits")
	}
	press(a, tcell.KeyCtrlQ)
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
		press(a, tcell.KeyEsc, tcell.KeyF10)
		text = screenText(a)
		if !strings.Contains(text, "New Program") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc)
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
			if !strings.Contains(strip, c.shortcut()+" "+c.label) {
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

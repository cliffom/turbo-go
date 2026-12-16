package main

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
)

type probe struct {
	chord, action string
	key           tcell.Key
	char          rune
	mod           tcell.ModMask
}

func probes() []probe {
	var list []probe
	for i, letter := range "fesdohg" {
		action := []string{"File menu", "Edit menu", "Search menu", "Debug menu", "Options menu", "Help menu", "Restart gopls"}[i]
		list = append(list, probe{"Option+" + strings.ToUpper(string(letter)), action, tcell.KeyRune, letter, tcell.ModAlt})
	}
	list = append(list, probe{"Ctrl+Space", "Complete", tcell.KeyCtrlSpace, 0, tcell.ModCtrl})
	for _, alt := range []bool{false, true} {
		for _, shift := range []bool{false, true} {
			prefix, mod, action := "Ctrl+", tcell.ModCtrl, "Move one word"
			if alt {
				prefix += "Option+"
				mod |= tcell.ModAlt
			}
			if shift {
				prefix += "Shift+"
				mod |= tcell.ModShift
				action = "Select one word"
			}
			for _, k := range []tcell.Key{tcell.KeyLeft, tcell.KeyRight} {
				list = append(list, probe{prefix + tcell.KeyNames[k], action, k, 0, mod})
			}
		}
	}
	for i, letter := range "PBRSQKL" {
		action := []string{"Menu bar", "Build", "Run / Continue", "Save", "Quick prefix", "Editing prefix", "Find Next"}[i]
		list = append(list, probe{"Ctrl+" + string(letter), action, tcell.KeyCtrlA + tcell.Key(letter-'A'), 0, tcell.ModCtrl})
	}
	functions := []probe{
		{"F1", "Help", tcell.KeyF1, 0, 0},
		{"F7", "Step Into", tcell.KeyF7, 0, 0},
		{"F8", "Step Over", tcell.KeyF8, 0, 0},
		{"F9", "Build", tcell.KeyF9, 0, 0},
		{"F10", "Menu bar", tcell.KeyF10, 0, 0},
		{"Ctrl+F6", "Replace", tcell.KeyF6, 0, tcell.ModCtrl},
		{"Ctrl+F7", "Find Next", tcell.KeyF7, 0, tcell.ModCtrl},
		{"Ctrl+F8", "Toggle Breakpoint", tcell.KeyF8, 0, tcell.ModCtrl},
		{"Ctrl+F9", "Run / Continue", tcell.KeyF9, 0, tcell.ModCtrl},
		{"Option+F7", "Previous Error", tcell.KeyF7, 0, tcell.ModAlt},
		{"Option+F8", "Next Error", tcell.KeyF8, 0, tcell.ModAlt},
		{"Shift+F7", "Tile", tcell.KeyF7, 0, tcell.ModShift},
		{"Shift+F8", "Cascade", tcell.KeyF8, 0, tcell.ModShift},
		{"Shift+F9", "Select Target", tcell.KeyF9, 0, tcell.ModShift},
	}
	list = append(list, functions...)
	for _, p := range functions {
		p.chord = "Fn+" + p.chord
		list = append(list, p)
	}
	return list
}

func selectProbes(only string) ([]probe, error) {
	all := probes()
	if only == "" {
		return all, nil
	}
	var result []probe
	for name := range strings.SplitSeq(only, ",") {
		found := false
		for _, p := range all {
			if strings.EqualFold(strings.TrimSpace(name), p.chord) {
				result = append(result, p)
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("unknown chord %q (use -list)", name)
		}
	}
	return result, nil
}

// Compare the decoded event, keeping its original representation in the report.
// The IDE also accepts some terminal-specific aliases in app.shortcut.
func (p probe) match(e *tcell.EventKey) string {
	k, m := e.Key(), e.Modifiers()
	if k == p.key && (k != tcell.KeyRune || e.Rune() == p.char) && (m == p.mod || k >= tcell.KeyCtrlA && k <= tcell.KeyCtrlZ && m == 0) {
		return "Match"
	}
	if p.key == tcell.KeyCtrlSpace && (k == tcell.KeyNUL || k == tcell.KeyRune && e.Rune() == ' ' && m == tcell.ModCtrl || k == tcell.KeyCtrlSpace && m == 0) {
		return "Alias"
	}
	if p.key >= tcell.KeyF1 && p.key <= tcell.KeyF10 && m == 0 {
		if p.mod == tcell.ModShift && k == p.key+12 || p.mod == tcell.ModCtrl && k == p.key+24 || p.mod == tcell.ModAlt && k == p.key+48 {
			return "Alias"
		}
	}
	return "Different"
}

func describe(e *tcell.EventKey) string {
	if e.Rune() == 0 {
		return fmt.Sprintf("%s  rune -  mods %d", e.Name(), e.Modifiers())
	}
	return fmt.Sprintf("%s  rune %q  mods %d", e.Name(), e.Rune(), e.Modifiers())
}

const quickAudit = "Ctrl+Q,Ctrl+K,Ctrl+P,Ctrl+Space,Ctrl+Left,Ctrl+Right,Option+S,Option+G"

func (p probe) section() string {
	if strings.HasPrefix(p.chord, "Fn+") {
		return "Function keys  /  HOLD Fn"
	}
	if p.key >= tcell.KeyF1 && p.key <= tcell.KeyF10 {
		return "Function keys  /  WITHOUT Fn"
	}
	return "Keyboard shortcuts"
}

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
	list = append(list, probe{"Ctrl+Space", "Complete", tcell.KeyCtrlSpace, 0, tcell.ModCtrl})
	for i, letter := range "PBRSQKL" {
		action := []string{"Menu bar", "Build", "Run / Continue", "Save", "Navigation prefix", "Editing prefix", "Find Next"}[i]
		list = append(list, probe{"Ctrl+" + string(letter), action, tcell.KeyCtrlA + tcell.Key(letter-'A'), 0, tcell.ModCtrl})
	}
	list = append(list,
		probe{"Left", "Word left after Ctrl+Q", tcell.KeyLeft, 0, 0},
		probe{"Right", "Word right after Ctrl+Q", tcell.KeyRight, 0, 0},
		probe{"Shift+Left", "Select after Ctrl+Q", tcell.KeyLeft, 0, tcell.ModShift},
		probe{"Shift+Right", "Select after Ctrl+Q", tcell.KeyRight, 0, tcell.ModShift},
		probe{"Up", "Previous window after Ctrl+Q", tcell.KeyUp, 0, 0},
		probe{"Down", "Next window after Ctrl+Q", tcell.KeyDown, 0, 0},
		probe{"Comma", "Previous match after Ctrl+Q", tcell.KeyRune, ',', 0},
		probe{"Period", "Next match after Ctrl+Q", tcell.KeyRune, '.', 0},
		probe{"?", "Help after Ctrl+P", tcell.KeyRune, '?', 0},
		probe{"I", "Step Into while paused", tcell.KeyRune, 'i', 0},
		probe{"O", "Step Over while paused", tcell.KeyRune, 'o', 0})
	for _, k := range []tcell.Key{tcell.KeyLeft, tcell.KeyRight} {
		name := tcell.KeyNames[k]
		list = append(list,
			probe{"Ctrl+" + name, "Move one word", k, 0, tcell.ModCtrl},
			probe{"Ctrl+Shift+" + name, "Select one word", k, 0, tcell.ModCtrl | tcell.ModShift})
	}
	// Delivery controls are intentionally unbound in the IDE.
	for _, r := range "sg" {
		list = append(list, probe{"Option+" + strings.ToUpper(string(r)), "Text or no command", tcell.KeyRune, r, tcell.ModAlt})
	}
	functions := []probe{
		{"F1", "No command", tcell.KeyF1, 0, 0},
		{"F7", "No command", tcell.KeyF7, 0, 0},
		{"F8", "No command", tcell.KeyF8, 0, 0},
		{"F9", "No command", tcell.KeyF9, 0, 0},
		{"F10", "No command", tcell.KeyF10, 0, 0},
		{"Ctrl+F6", "No command", tcell.KeyF6, 0, tcell.ModCtrl},
		{"Ctrl+F7", "No command", tcell.KeyF7, 0, tcell.ModCtrl},
		{"Ctrl+F8", "No command", tcell.KeyF8, 0, tcell.ModCtrl},
		{"Ctrl+F9", "No command", tcell.KeyF9, 0, tcell.ModCtrl},
		{"Option+F7", "No command", tcell.KeyF7, 0, tcell.ModAlt},
		{"Option+F8", "No command", tcell.KeyF8, 0, tcell.ModAlt},
		{"Shift+F7", "No command", tcell.KeyF7, 0, tcell.ModShift},
		{"Shift+F8", "No command", tcell.KeyF8, 0, tcell.ModShift},
		{"Shift+F9", "No command", tcell.KeyF9, 0, tcell.ModShift},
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
// Alias describes delivery only. Function keys have no IDE binding.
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

const quickAudit = "Ctrl+Q,Ctrl+K,Ctrl+P,Ctrl+Space,Ctrl+L,Left,Right,Shift+Left,Shift+Right,Up,Down,Comma,Period,?,I,O,Option+S,Option+G"

func (p probe) section() string {
	if strings.HasPrefix(p.chord, "Fn+") {
		return "Function keys  /  HOLD Fn"
	}
	if p.key >= tcell.KeyF1 && p.key <= tcell.KeyF10 {
		return "Function keys  /  WITHOUT Fn"
	}
	return "Keyboard shortcuts"
}

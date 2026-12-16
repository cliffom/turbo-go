package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestRetiredKeys(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, dialog := range []bool{false, true} {
		if dialog {
			press(a, tcell.KeyCtrlF, "draft")
		}
		before := screenText(a)
		for key := tcell.KeyF1; key <= tcell.KeyF64; key++ {
			for _, mod := range []tcell.ModMask{0, tcell.ModCtrl, tcell.ModShift, tcell.ModAlt} {
				event := tcell.NewEventKey(key, 0, mod)
				if a.shortcut(event) != "" {
					t.Fatal(event)
				}
				a.key(event)
			}
		}
		for _, r := range "abcdefghijklmnopqrstuvwxyz" {
			a.key(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModAlt))
		}
		if screenText(a) != before || a.exiting || a.job != nil {
			t.Fatal(screenText(a))
		}
	}
}

func TestLocalNavigation(t *testing.T) {
	isolateState(t)
	for prompt, letters := range map[string]string{"find": "todsr", "replace": "tnodsr", "open": "pf", "quick": "fp", "findFiles": "to"} {
		a := setup(t, 80, 25)
		a.dialogState = dialogState{prompt: prompt, picker: &picker{root: "/repo"}}
		if prompt != "quick" && prompt != "open" {
			a.picker = nil
		}
		a.input = []rune("é?")
		a.caret = 1
		for i, r := range letters {
			press(a, tcell.KeyCtrlP, "??", tcell.KeyEsc, tcell.KeyEsc)
			a.screen.SetSize(40, 14)
			if !a.localNav || !strings.Contains(footerText(a), "? Help") {
				t.Fatal(prompt, screenText(a))
			}
			press(a, string(r))
			if a.focus != i || a.prompt != prompt || a.localNav || a.caret != 1 || string(a.input) != "é?" || a.searchOptions != (search{}) {
				t.Fatal(prompt, i, screenText(a))
			}
			press(a, tcell.KeyCtrlP, "!", tcell.KeyCtrlP, tcell.KeyEsc, tcell.KeyCtrlP, tcell.KeyCtrlP)
			if a.focus != i || a.localNav || a.menu >= 0 {
				t.Fatal(prompt, i)
			}
		}
	}
}

func TestPendingHelpAndAliases(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlQ, "?", tcell.KeyEsc, "f", "?ß©")
	if a.prompt != "find" || string(a.input) != "?ß©" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "o?")
	a.inputEvent(tcell.NewEventPaste(false))
	if a.localNav || string(a.input) != "?ß©o?" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, tcell.KeyTab)
	if a.prompt != "findFiles" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	for _, key := range []tcell.Key{tcell.KeyEsc, tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyCtrlQ} {
		press(a, tcell.KeyCtrlQ, key)
		if a.prompt != "" || a.prefix.first != 0 || a.exiting || a.current().dirty() {
			t.Fatal(key)
		}
	}
}

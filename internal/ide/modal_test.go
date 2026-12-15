package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestModalDecisions(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, fixture(t, t.TempDir(), "file.go"))
	typeText(a, "draft")
	original := d.Text()
	for _, tc := range []struct {
		id     string
		letter rune
	}{{"reload", 'r'}, {"discard", 'd'}, {"endings", 'w'}} {
		if tc.id == "discard" {
			a.beginBatch("close", "")
		} else {
			a.dialogState = dialogState{prompt: tc.id}
		}
		for _, mod := range []tcell.ModMask{tcell.ModCtrl, tcell.ModAlt, tcell.ModMeta} {
			a.key(tcell.NewEventKey(tcell.KeyRune, tc.letter, mod))
		}
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "drslw")
		a.inputEvent(tcell.NewEventPaste(false))
		if a.prompt != tc.id || a.current() != d || d.Text() != original || !d.dirty() {
			t.Fatal(tc.id, screenText(a))
		}
		if tc.id == "discard" {
			press(a, tcell.KeyBacktab)
		}
		press(a, tcell.KeyEnter)
		if a.prompt != "" || a.batch != nil || !d.dirty() || d.Text() != original {
			t.Fatal(tc.id, screenText(a))
		}
	}
}

func TestModalResizeRecovery(t *testing.T) {
	isolateState(t)
	t.Chdir(t.TempDir())
	for _, palette := range []palette{classicPalette(), limitedPalette()} {
		a := setup(t, 80, 25)
		a.palette = palette
		for _, id := range []string{"new", "newFile", "save", "copy", "project", "openWorkspace", "goToLine", "find", "replace"} {
			a.dialogState = dialogState{prompt: id}
			typeText(a, "draftcafé")
			press(a, tcell.KeyTab)
			before := screenText(a)
			for _, size := range [][2]int{{132, 43}, {40, 14}, {24, 8}, {80, 25}} {
				a.screen.SetSize(size[0], size[1])
				s := screenText(a)
				if size[0] < 40 {
					if !strings.Contains(s, "Resize to") {
						t.Fatal(s)
					}
					press(a, tcell.KeyEnter)
					continue
				}
				if !strings.Contains(s, "▶") || !strings.Contains(s, "Cancel") || !strings.Contains(s, "draftcafé") || string(a.input) != "draftcafé" {
					t.Fatal(id, s)
				}
			}
			if screenText(a) != before {
				t.Fatal(id, screenText(a))
			}
			press(a, tcell.KeyEsc)
		}
	}
}

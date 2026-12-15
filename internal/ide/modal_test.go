package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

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

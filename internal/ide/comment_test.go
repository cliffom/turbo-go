package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestToggleCommentMenu(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := newDocument("main.go", "\tπ()\nlast()")
		a.add(d)
		a.clip.text = "keep"
		press(a, tcell.KeyCtrlP, "e", tcell.KeyEnd, "?")
		if _, help := a.helpTopic(); !strings.Contains(help, "Ctrl+P, E, O") || !strings.Contains(help, "//") {
			t.Fatal(help)
		}
		press(a, tcell.KeyEsc, tcell.KeyEnter)
		if d.Text() != "\t// π()\nlast()" || a.clip.text != "keep" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlZ, tcell.KeyCtrlA, tcell.KeyCtrlP, "eo")
		if d.Selection() != "\t// π()\n// last()" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlZ)
		a.lang.preview = newDocument("preview.go", "read only")
		a.execute("toggleComment")
		if a.disabled("toggleComment") == "" || a.lang.preview.dirty() || d.dirty() {
			t.Fatal(screenText(a))
		}
	}
}

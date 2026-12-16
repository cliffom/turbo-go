package ide

import (
	"os"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestReopenClosed(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root := t.TempDir()
	one := writeFixture(t, root, "a/main.go", strings.Repeat("line\n", 80))
	two := writeFixture(t, root, "b/main.go", "original")
	open := func(path string) *document {
		t.Helper()
		if err := a.workspace.open(path); err != nil {
			t.Fatal(err)
		}
		return a.current()
	}
	d := open(one)
	d.Move(54, 3)
	d.top = 45
	a.target.Dir = root
	other := open(two)
	other.Insert("discard")
	press(a, tcell.KeyCtrlP, "wo", tcell.KeyEsc)
	if len(a.closed) != 0 || a.current() != other || !other.dirty() {
		t.Fatal("cancelled close")
	}
	press(a, tcell.KeyCtrlW)
	typeText(a, "d")
	press(a, tcell.KeyCtrlP)
	typeText(a, "fe")
	waitSource(t, a)
	if a.current().Text() != "original" || a.current().CanUndo() || a.target.Dir != root {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "wo")
	if len(a.closed) != 2 {
		t.Fatal(a.closed)
	}
	press(a, tcell.KeyCtrlP, "fe", tcell.KeyEsc)
	if a.navigation != nil || len(a.closed) != 2 {
		t.Fatal("cancelled reopen")
	}
	if err := os.Remove(two); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "fe")
	waitSource(t, a)
	if !strings.Contains(a.status, "Cannot open") || len(a.closed) != 1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fe")
	waitSource(t, a)
	a.draw()
	d = a.current()
	if d.Row() != 54 || d.Col() != 3 || d.top != 45 || len(a.windows) != 1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlW)
	writeFixture(t, root, "a/main.go", "a")
	press(a, tcell.KeyCtrlP, "fe")
	waitSource(t, a)
	a.draw()
	if a.current().Row() != 0 || a.current().Col() != 1 || a.current().top != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlW)
	d = open(one)
	d.Insert("dirty")
	press(a, tcell.KeyCtrlP, "fe")
	if d != a.current() || !d.dirty() || d.Col() != 1 || d.Text() != "dirtya" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlW)
	typeText(a, "d")
	press(a, tcell.KeyCtrlP, "fp")
	finishSwitch(t, a)
	if len(a.closed) != 0 || a.disabled("reopen") == "" {
		t.Fatal(a.closed)
	}
}

func TestReopenBound(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlW)
	if len(a.closed) != 0 {
		t.Fatal("recorded scratch")
	}
	d := newDocument("named.go", strings.Repeat("\n", 25))
	for i := range 25 {
		d.Move(i, 0)
		a.rememberClosed(d)
	}
	if len(a.closed) != 20 || a.closed[0].row != 5 {
		t.Fatal(a.closed)
	}
}

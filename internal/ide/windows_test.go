package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestWindowOrderAndClose(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	first := openPath(t, a, fixture(t, dir, "first.go"))
	second := openPath(t, a, fixture(t, dir, "second.go"))
	third := openPath(t, a, fixture(t, dir, "third.go"))
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	if a.current() != first {
		t.Fatal("cycle did not wrap")
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyUp)
	if a.current() != third {
		t.Fatal("reverse cycle did not wrap")
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyUp)
	if a.current() != second {
		t.Fatal("terminal alias missed previous window")
	}
	typeText(a, "// edited")
	press(a, tcell.KeyCtrlW)
	if a.prompt != "discard" || !strings.Contains(screenText(a), "second.go") {
		t.Fatal("wrong close target")
	}
	press(a, tcell.KeyEsc)
	if a.current() != second || !second.dirty() {
		t.Fatal("cancel lost focus")
	}
	press(a, tcell.KeyCtrlW)
	typeText(a, "d")
	if a.current() != third || len(a.windows) != 2 {
		t.Fatal("did not reveal last focused window")
	}
	press(a, tcell.KeyCtrlW, tcell.KeyCtrlW)
	if !a.editable() || len(a.windows) != 1 || a.current().path != "" {
		t.Fatal("last window did not recover")
	}
}

func TestWindowMenu(t *testing.T) {
	a := setup(t, 80, 25)
	root := t.TempDir()
	for _, dir := range []string{"alpha", "beta"} {
		path := filepath.Join(root, dir)
		if err := os.Mkdir(path, 0755); err != nil {
			t.Fatal(err)
		}
		openPath(t, a, fixture(t, path, "main.go"))
	}
	typeText(a, "// unsaved")
	press(a, tcell.KeyCtrlP, "w")
	s := screenText(a)
	for _, label := range []string{"2 open", "alpha/main.go", "beta/main.go *", "✓", "Next Window", "Ctrl+Q, ↑", "Ctrl+W"} {
		if !strings.Contains(s, label) {
			t.Fatal(label, s)
		}
	}
	typeText(a, "1")
	if a.menu != -1 || a.current() != a.windows[0] {
		t.Fatal("numeric switch failed")
	}
	press(a, tcell.KeyCtrlP, "w")
	press(a, tcell.KeyEnd, tcell.KeyEnter)
	if a.current() != a.windows[1] {
		t.Fatal("menu selection failed")
	}
	for i := 0; i < 16; i++ {
		openPath(t, a, fixture(t, root, fmt.Sprintf("file-%02d.go", i)))
	}
	a.screen.(tcell.SimulationScreen).SetSize(40, 14)
	press(a, tcell.KeyCtrlP, "w")
	press(a, tcell.KeyEnd)
	if s := screenText(a); !strings.Contains(s, "file-15.go") || !strings.Contains(s, "Focus this window") {
		t.Fatal(s)
	}
	press(a, tcell.KeyUp, tcell.KeyEnter)
	if a.current().name() != "file-14.go" {
		t.Fatal(a.current().path)
	}
}

func TestModalFocus(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	openPath(t, a, fixture(t, dir, "a.go"))
	active := openPath(t, a, fixture(t, dir, "b.go"))
	press(a, tcell.KeyCtrlO, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlW)
	typeText(a, "only in dialog")
	if a.current() != active || a.prompt != "open" || active.dirty() {
		t.Fatal("dialog leaked keys")
	}
	press(a, tcell.KeyEsc)
	a.messages("b.go:1:1: example")
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyCtrlO, tcell.KeyEsc)
	if a.view != "Help" || a.prompt != "" {
		t.Fatal("cancelled dialog lost the help page")
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEsc)
	if a.menu != -1 || a.view != "Help" {
		t.Fatal("menu lost previous layer")
	}
	press(a, tcell.KeyEsc)
	if a.view != "Messages" {
		t.Fatal("help lost previous layer")
	}
	press(a, tcell.KeyEsc)
	if a.current() != active || !a.editable() {
		t.Fatal("focus did not return to source")
	}
}

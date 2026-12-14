package ide

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestStepErrors(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := newDocument(writeFixture(t, root, "one/main.go", "π"), "π")
	d.Insert("a")
	a.add(d)
	other := writeFixture(t, root, "two/main.go", "line\nπx")
	a.messages("one/main.go:1:2: first\nheading\none/main.go:1:3: bad byte\nmissing.go:1:1: gone\ntwo/main.go:2:3: second")
	a.messageDir = root
	a.target.Dir = t.TempDir()
	target := a.target
	press(a, tcell.KeyEsc, tcell.KeyF56)
	for a.navigation != nil {
		waitSource(t, a)
	}
	second := a.current()
	if second.path != other || second.Col() != 1 || a.selected != 4 || !strings.Contains(screenText(a), "Messages 5/5") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyF56)
	if a.current() != d || !strings.Contains(a.status, "wrapped") {
		t.Fatal(a.status)
	}
	press(a, tcell.KeyF55)
	if a.current() != second || !strings.Contains(a.status, "wrapped") {
		t.Fatal(a.status)
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight)
	typeText(a, "n")
	if a.current() != d || d.Text() != "aπ" || a.target != target {
		t.Fatal(screenText(a))
	}
	a.lang.snapshotFile(d)
	d.problems = []lsp.Diagnostic{{Message: "first"}, {Message: "second"}}
	press(a, tcell.KeyCtrlK, tcell.KeyEsc, tcell.KeyF56)
	if a.lang.problem != 1 || a.selected != 0 || !strings.Contains(a.status, "Problems 2/2") {
		t.Fatal(a.status)
	}
	press(a, tcell.KeyEnd)
	typeText(a, "x")
	press(a, tcell.KeyF55)
	if !strings.Contains(a.status, "No usable") || d.Col() != 3 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlL, tcell.KeyEsc, tcell.KeyF56)
	if a.navigation == nil {
		t.Fatal("expected missing file lookup")
	}
	a.messages("new build\nmain.go:99:1: out of range")
	press(a, tcell.KeyEsc, tcell.KeyF56)
	if a.navigation != nil || a.current() != d || d.Col() != 3 || !strings.Contains(a.status, "No usable") {
		t.Fatal(screenText(a))
	}
}

func TestCancelErrorStep(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	root := t.TempDir()
	writeFixture(t, root, "other.go", "text")
	a.messages("header\nother.go:1:1: second")
	a.messageDir = root
	press(a, tcell.KeyEsc, tcell.KeyF55)
	if a.navigation == nil {
		t.Fatal("no lookup")
	}
	press(a, tcell.KeyEsc)
	if a.navigation != nil || a.selected != 1 || len(a.windows) != 1 {
		t.Fatal(screenText(a))
	}
}

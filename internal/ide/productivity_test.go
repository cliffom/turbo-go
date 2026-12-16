package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

func TestLineCommandRoutes(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	path := filepath.Join(t.TempDir(), "file.go")
	if err := os.WriteFile(path, []byte("α β\r\nlast"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := a.workspace.open(path); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	a.clip.text = "keep"
	a.target = project.Target{Dir: "selected"}
	a.clip.reading = make(chan clipResult)
	a.clip.dest = a.destination()
	typeText(a, "a")
	press(a, tcell.KeyCtrlK, tcell.KeyRight)
	if a.clip.reading != nil || d.Text() != "a β\nlast" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlK, tcell.KeyLeft, tcell.KeyCtrlZ, tcell.KeyCtrlZ, tcell.KeyCtrlZ)
	if d.dirty() {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "d")
	press(a, tcell.KeyCtrlS)
	if data, err := os.ReadFile(path); err != nil || string(data) != "α β\r\nα β\r\nlast" {
		t.Fatal(string(data), err)
	}
	press(a, tcell.KeyCtrlK, "l")
	if d.Text() != "α β\nlast" {
		t.Fatal(d.Text())
	}
	a.lang.preview = newDocument("preview.go", "\tread only")
	press(a, tcell.KeyCtrlK, "l", tcell.KeyCtrlK, "d", tcell.KeyCtrlK, tcell.KeyLeft, tcell.KeyCtrlK, tcell.KeyRight, tcell.KeyTab, tcell.KeyBacktab)
	if a.lang.preview.dirty() || d.Text() != "α β\nlast" || a.clip.text != "keep" || a.target.Dir != "selected" {
		t.Fatal(d.Text())
	}
}

func TestTabWithoutSelection(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "\tπx\n    next")
	a.add(d)
	d.Move(0, 2)
	d.ToggleBreakpoint()
	press(a, tcell.KeyTab, tcell.KeyBacktab)
	if d.dirty() || d.Col() != 2 || d.Selected() {
		t.Fatalf("Tab then Shift+Tab: %q at %d", d.Text(), d.Col())
	}
	press(a, tcell.KeyEnd, tcell.KeyBacktab)
	if d.Text() != "πx\n    next" || d.Col() != 2 || !d.Marked(1) {
		t.Fatalf("unindent: %q at %d", d.Text(), d.Col())
	}
	press(a, tcell.KeyCtrlZ)
	if d.dirty() || d.Col() != 3 {
		t.Fatal("undo", d.Text())
	}
	press(a, tcell.KeyCtrlY, tcell.KeyDown, tcell.KeyHome, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "n")
	if a.menu >= 0 || d.Text() != "πx\nnext" || d.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyBacktab, tcell.KeyCtrlZ)
	if d.Line(1) != "    next" {
		t.Fatal("no-op recorded an edit")
	}
	press(a, tcell.KeyCtrlF, tcell.KeyBacktab, tcell.KeyEsc, tcell.KeyCtrlP, "hh", tcell.KeyBacktab, tcell.KeyEsc)
	if d.Line(1) != "    next" {
		t.Fatal("Shift+Tab escaped modal input")
	}
}

func TestUnindentWithCursorInSpaces(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "    text")
	a.add(d)
	d.Move(0, 2)
	a.key(tcell.NewEventKey(tcell.KeyTab, 0, tcell.ModShift))
	if d.Text() != "text" || d.Col() != 0 || d.Selected() {
		t.Fatal(d.Text(), d.Col())
	}
}

func TestIndentRouting(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "a\nb")
	a.add(d)
	press(a, tcell.KeyCtrlA, tcell.KeyTab)
	if d.Selection() != "\ta\n\tb" {
		t.Fatal(d.Selection())
	}
	press(a, tcell.KeyBacktab)
	if d.dirty() {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "i")
	if d.Selection() != "\ta\n\tb" {
		t.Fatal(d.Selection())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyHome)
	a.lang.popup = popup{items: []lsp.Suggestion{{Label: "abc"}}}
	press(a, tcell.KeyTab)
	if d.Text() != "a\n\tb" || a.lang.popup.visible() {
		t.Fatal(d.Text())
	}
	a.lang.popup = popup{items: []lsp.Suggestion{{Label: "abc"}}}
	press(a, tcell.KeyBacktab)
	if d.dirty() || a.lang.popup.visible() || d.Col() != 0 {
		t.Fatal("Shift+Tab with completion", d.Text())
	}
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyEsc, tcell.KeyCtrlP, "hh", tcell.KeyTab, tcell.KeyEsc)
	if d.dirty() || d.Selection() != "a\nb" {
		t.Fatal(d.Text())
	}
}

func TestBracketRoutes(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "{\n"+strings.Repeat("// }\n", 5000)+"}")
	a.add(d)
	press(a, tcell.KeyCtrlP, "wt", tcell.KeyEnd, tcell.KeyGS)
	a.draw()
	if d.Row() != 5001 || d.top == 0 || d.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "m")
	a.draw()
	if d.Row() != 0 || d.top != 0 || d.CanUndo() {
		t.Fatal(screenText(a))
	}
	d.Move(1, 0)
	press(a, tcell.KeyCtrlRightSq)
	if d.Row() != 1 || d.top != 0 || !strings.Contains(a.status, "No matching") {
		t.Fatal(a.status)
	}
}

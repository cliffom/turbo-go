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
	press(a, tcell.KeyF36)
	if a.clip.reading != nil || d.Text() != "a β\nlast" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyF35, tcell.KeyCtrlZ, tcell.KeyCtrlZ, tcell.KeyCtrlZ)
	if d.dirty() {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight)
	typeText(a, "o")
	press(a, tcell.KeyF2)
	if data, err := os.ReadFile(path); err != nil || string(data) != "α β\r\nα β\r\nlast" {
		t.Fatal(string(data), err)
	}
	press(a, tcell.KeyF34)
	if d.Text() != "α β\nlast" {
		t.Fatal(d.Text())
	}
	a.lang.preview = newDocument("preview.go", "read only")
	press(a, tcell.KeyF34, tcell.KeyF22, tcell.KeyF35, tcell.KeyF36)
	if a.lang.preview.dirty() || d.Text() != "α β\nlast" || a.clip.text != "keep" || a.target.Dir != "selected" {
		t.Fatal(d.Text())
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
	press(a, tcell.KeyCtrlP, tcell.KeyRight)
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
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlA, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyEsc, tcell.KeyF1, tcell.KeyTab, tcell.KeyEsc)
	if d.dirty() || d.Selection() != "a\nb" {
		t.Fatal(d.Text())
	}
}

func TestBracketRoutes(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "{\n"+strings.Repeat("// }\n", 5000)+"}")
	a.add(d)
	press(a, tcell.KeyF19, tcell.KeyEnd, tcell.KeyGS)
	a.draw()
	if d.Row() != 5001 || d.top == 0 || d.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight)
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

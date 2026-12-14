package ide

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"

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

package ide

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestLiveOrganizeImports(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	a := setup(t, 80, 25)
	a.startLanguage(exe)
	d := a.current()
	const src = "package main\n\nimport (\n\toutput \"fmt\" // keep\n\t\"os\"\n)\n\nfunc main(){ output.Println(strings.ToUpper(\"🙂東京\")) }\n"
	const fixed = "package main\n\nimport (\n\toutput \"fmt\" // keep\n\t\"strings\"\n)\n\nfunc main(){ output.Println(strings.ToUpper(\"🙂東京\")) }\n"
	file := writeFixture(t, t.TempDir(), "main.go", "package main\n")
	for _, path := range []string{"", file} {
		d.path = path
		d.ReplaceText(src)
		d.Move(7, 16)
		press(a, tcell.KeyCtrlP, "og")
		press(a, tcell.KeyCtrlP, "ez")
		if a.lang.query.Method != "organizeImports" {
			t.Fatal(screenText(a))
		}
		waitLanguageQuery(t, a)
		if d.Text() != fixed || d.Row() != 7 || d.Col() != 16 {
			t.Fatal(screenText(a), a.status)
		}
		press(a, tcell.KeyCtrlP, "ez")
		waitLanguageQuery(t, a)
		if a.status != "Imports unchanged" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlZ)
		if d.Text() != src {
			t.Fatal(d.Text())
		}
		press(a, tcell.KeyCtrlY)
		if d.Text() != fixed {
			t.Fatal(d.Text())
		}
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "package main\n" {
		t.Fatal("unexpected disk edit", err, string(data))
	}
}

func TestOrganizeImportsCancellation(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := a.current()
	if a.disabled("organizeImports") == "" {
		t.Fatal("available without server")
	}
	a.lang.inbox = make(chan lsp.State, 1)
	for _, action := range []string{"esc", "type", "stale", "error", "bad position", "overlap", "late"} {
		press(a, tcell.KeyCtrlP, "ez")
		a.syncLanguage()
		id := a.lang.query.ID
		if id == 0 {
			t.Fatal(screenText(a))
		}
		e := lsp.Event{ID: id, ImportEdits: []lsp.Edit{{NewText: "bad"}}}
		switch action {
		case "esc":
			press(a, tcell.KeyEsc)
		case "type":
			typeText(a, "x")
		case "stale":
			d.Insert("stale")
		case "error":
			e.Err = errors.New("refused")
		case "bad position":
			e.ImportEdits = append(e.ImportEdits, lsp.Edit{Range: lsp.Range{Start: lsp.Position{Line: 999}}})
		case "overlap":
			e.ImportEdits = append(e.ImportEdits, e.ImportEdits[0])
		case "late":
			a.languageEvent(lsp.Event{Status: "gopls restarting"})
		}
		before := d.Text()
		a.languageEvent(e)
		if d.Text() != before || a.lang.query.ID != 0 {
			t.Fatal(action, screenText(a))
		}
		if action == "error" && !strings.Contains(a.status, "refused") {
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyCtrlP, "ez")
	a.syncLanguage()
	pending := a.lang.query.ID
	other := newDocument("other.go", "package other\n")
	a.add(other)
	a.languageEvent(lsp.Event{ID: pending, ImportEdits: []lsp.Edit{{NewText: "bad"}}})
	if pending == 0 || other.Text() != "package other\n" || strings.Contains(d.Text(), "bad") {
		t.Fatal(screenText(a))
	}
	a.closeCurrent()
	a.lang.preview = other
	if a.disabled("organizeImports") == "" {
		t.Fatal("available in preview")
	}
	a.lang.preview = nil
	d.path = "README.md"
	if a.disabled("organizeImports") == "" {
		t.Fatal("available for markdown")
	}
}

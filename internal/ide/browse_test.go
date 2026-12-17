package ide

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

func TestBrowseSymbols(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.Move(0, 7)
	d.SelectFrom(editor.Position{})
	origin := a.bookmark()
	press(a, tcell.KeyCtrlP, "bw")
	if a.prompt != promptWorkspaceSymbols || a.lang.query.Method != lsp.WorkspaceSymbols {
		t.Fatal(screenText(a))
	}
	_, y := modalPosition(t, a, "Filter")
	first := a.lang.query.ID
	press(a, "Ω?")
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "Run", tcell.KeyCtrlR)
	a.inputEvent(tcell.NewEventPaste(false))
	a.syncLanguage()
	state := <-a.lang.inbox
	if first == 0 || state.Query.Filter != "Ω?Run" || state.Query.ID == first || d.dirty() || a.job != nil {
		t.Fatal(state)
	}
	a.languageEvent(lsp.Event{ID: first, Err: errors.New("superseded")})
	if a.problem != "" || a.lang.query.ID != state.Query.ID {
		t.Fatal(screenText(a))
	}
	items := make([]lsp.BrowseItem, 40)
	for i := range items {
		items[i] = lsp.BrowseItem{Name: "Run", Kind: "func", Package: "app", Path: "/root/one/shared/main.go", Position: lsp.Position{Line: i}}
	}
	items[1].Path = "/root/two/shared/main.go"
	a.languageEvent(lsp.Event{ID: state.Query.ID, Browse: items, Truncated: true})
	if _, newY := modalPosition(t, a, "Filter"); y != newY {
		t.Fatal("filter moved as results arrived", screenText(a))
	}
	for _, size := range [][2]int{{80, 25}, {132, 43}, {40, 14}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		screen := screenText(a)
		for _, want := range []string{"Workspace Symbols", "Run", "func", "app", "1 / 40+", "Cancel"} {
			if !strings.Contains(screen, want) {
				t.Fatal(want, screen)
			}
		}
		if size[0] >= 80 && (!strings.Contains(screen, "one/") || !strings.Contains(screen, "two/")) {
			t.Fatal("indistinguishable paths", screen)
		}
		press(a, tcell.KeyPgDn)
		if a.browse.index != a.browseForm().list.page || a.focus != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyPgUp)
	}
	press(a, tcell.KeyCtrlP, "s", tcell.KeyEnd, tcell.KeyHome, tcell.KeyDown, tcell.KeyCtrlP, "?")
	if _, body := a.helpTopic(); a.topic == nil || !strings.Contains(body, items[1].Path) {
		t.Fatal(body, screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.focus != 1 || a.browse.index != 1 || string(a.input) != state.Query.Filter {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyBacktab, tcell.KeyCtrlU)
	last := a.lang.query.ID
	if a.focus != 0 || a.lang.query.Filter != "" || last == 0 || len(a.browse.items) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	a.syncLanguage()
	a.languageEvent(lsp.Event{ID: last, Browse: items})
	if (<-a.lang.inbox).Query.ID != 0 || a.prompt != "" || a.bookmark() != origin || len(a.lang.back) != 0 {
		t.Fatal(screenText(a))
	}
}

func TestBrowseReferences(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	a.target = project.Target{Dir: "/selected"}
	target := a.target
	d := a.current()
	d.Move(0, 7)
	d.SelectFrom(editor.Position{})
	other := newDocument("/lib/file.go", "package lib")
	const prefix = "var _ = \"🙂\" + "
	other.Insert(prefix + "Name\n")
	a.add(other)
	a.raise(d)
	origin := a.bookmark()
	press(a, tcell.KeyCtrlP, "br")
	q := a.lang.query
	if q.Method != "references" || q.Position.Character != 7 || a.references != nil {
		t.Fatal(q, screenText(a))
	}
	items := []lsp.BrowseItem{
		{Path: d.path, Declaration: true, Excerpt: "const Name"},
		{Path: other.path, Position: lsp.Position{Character: len([]rune(prefix)) + 1}, MatchByte: len(prefix), Excerpt: prefix + "Name"},
	}
	a.languageEvent(lsp.Event{ID: q.ID, Browse: items})
	for _, want := range []string{"Decl", "Use", "file.go:1", "const Name", prefix + "Name"} {
		if screen := screenText(a); !strings.Contains(screen, want) {
			t.Fatal(want, screen)
		}
	}
	press(a, tcell.KeyDown, tcell.KeyEnter)
	if a.prompt != "" || a.active() != other || !other.dirty() || other.Col() != len([]rune(prefix)) || len(a.windows) != 2 || a.target != target {
		t.Fatal(screenText(a))
	}
	a.execute("back")
	if a.bookmark() != origin {
		t.Fatal("lost original selection", screenText(a))
	}
	a.execute("forward")
	if a.active() != other || other.Col() != len([]rune(prefix)) {
		t.Fatal(screenText(a))
	}
	a.execute("references")
	id := a.lang.query.ID
	press(a, tcell.KeyEsc)
	a.languageEvent(lsp.Event{ID: id, Browse: items[:1]})
	press(a, tcell.KeyCtrlP, "bl")
	if a.prompt != "referenceResults" || a.browse.index != 1 || len(a.browse.items) != 2 || a.lang.query.ID != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	d.Insert("edit")
	a.syncLanguage()
	a.execute("referenceResults")
	press(a, tcell.KeyUp, tcell.KeyEnter)
	if !strings.Contains(screenText(a), "Stale") || a.prompt == "" || a.active() != other || a.target != target {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	a.reset()
	if a.disabled("referenceResults") == "" {
		t.Fatal("retained references across a workspace reset")
	}
}

func TestBrowseFileNavigation(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	root := t.TempDir()
	path := writeFixture(t, root, "lib.go", "package lib\nfunc Value() {}")
	origin := a.bookmark()
	press(a, tcell.KeyCtrlP, "bp", "Value")
	items := []lsp.BrowseItem{
		{Path: filepath.Join(root, "gone.go"), Name: "Value"},
		{Path: path, Name: "Value", Position: lsp.Position{Line: 1, Character: 5}, Library: true},
	}
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Browse: items})
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if !strings.Contains(screenText(a), "Cannot open") || a.bookmark() != origin || a.prompt != "packageSymbols" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyDown, tcell.KeyEnter, tcell.KeyEsc)
	if a.navigation != nil || a.browse == nil || a.browse.index != 1 || string(a.input) != "Value" || a.bookmark() != origin {
		t.Fatal("lost results after cancelling navigation", screenText(a))
	}
	x, y := modalPosition(t, a, "lib.go:2")
	click(a, x, y)
	click(a, x, y)
	waitSource(t, a)
	if a.prompt != "" || a.lang.preview == nil || a.active().Col() != 5 || len(a.windows) != 1 || len(a.recent) != 0 {
		t.Fatal(screenText(a))
	}
	a.execute("references")
	if a.lang.query.Path != a.lang.preview.path {
		t.Fatal("lookup lost the library preview", screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if a.bookmark() != origin || a.lang.preview != nil {
		t.Fatal(screenText(a))
	}
}

func TestBrowseChangedReference(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	origin := a.bookmark()
	file := writeFixture(t, t.TempDir(), "use.go", "package demo\n\tvar x = Value")
	a.execute("references")
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Browse: []lsp.BrowseItem{
		{Path: file, Position: lsp.Position{Line: 1, Character: 8}, MatchByte: 8, Excerpt: "var x = Value"},
	}})
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if !strings.Contains(screenText(a), "Stale") || a.bookmark() != origin || len(a.windows) != 1 || len(a.lang.back) != 0 {
		t.Fatal("jumped to an outdated reference", screenText(a))
	}

	press(a, tcell.KeyEsc)
	other := newDocument(file, "package demo")
	a.add(other)
	a.raise(origin.doc)
	a.execute("references")
	old := a.lang.query.ID
	other.Insert("// changed while pending\n")
	a.syncLanguage()
	a.languageEvent(lsp.Event{ID: old, Browse: []lsp.BrowseItem{{Path: file}}})
	if a.lang.query.ID != 0 || len(a.browse.items) != 0 || !a.references.stale() {
		t.Fatal("accepted an outdated reply", screenText(a))
	}
}

func TestBrowseUnavailable(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	origin := a.bookmark()
	a.execute("references")
	if a.prompt != "" || !strings.Contains(a.status, "unavailable") {
		t.Fatal(screenText(a))
	}
	a.lang.inbox = make(chan lsp.State, 1)
	for _, e := range []lsp.Event{{}, {Err: errors.New("unsupported")}, {Status: "gopls stopped", Failed: true}} {
		a.execute("references")
		e.ID = a.lang.query.ID
		a.languageEvent(e)
		press(a, tcell.KeyEnter)
		if a.browse == nil || a.browseForm().list.open != nil || a.references != nil || e.Err == nil && !e.Failed && !strings.Contains(screenText(a), "No references") {
			t.Fatal(e, screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.bookmark() != origin || !a.editable() {
			t.Fatal(screenText(a))
		}
	}
	a.lang.inbox = make(chan lsp.State, 1)
	a.execute("workspaceSymbols")
	q := a.lang.query
	simulatedJob(t, a)
	a.paused = &debug.Stop{}
	a.source = a.current()
	a.validateInput()
	a.languageEvent(lsp.Event{ID: q.ID, Browse: []lsp.BrowseItem{{Name: "old"}}})
	if a.prompt != "" || a.lang.query.ID != 0 || a.disabled("references") == "" || a.disabled("packageSymbols") == "" {
		t.Fatal(screenText(a))
	}
}

func TestLiveBrowse(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	path := writeFixture(t, root, "main.go", "package main\n")
	a := setup(t, 80, 25)
	if err := a.workspace.open(path); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	prefix := `func main() { println("` + strings.Repeat("🙂", 44) + `", `
	d.ReplaceText("package main\nconst LocalValue = 42\n" + prefix + "LocalValue) }\n")
	a.startLanguage(exe)
	press(a, tcell.KeyCtrlP, "bp", "LocalValue")
	waitLanguageQuery(t, a)
	press(a, tcell.KeyEnter)
	if a.prompt != "" || d.Row() != 1 || d.Col() != 6 {
		t.Fatal(screenText(a))
	}
	a.execute("restart")
	press(a, tcell.KeyCtrlP, "br")
	waitLanguageQuery(t, a)
	if a.references == nil || len(a.references.items) != 2 || !a.references.items[0].Declaration {
		t.Fatal(screenText(a))
	}
	if row := a.browse.referenceRow(1, 68); !strings.Contains(row, "LocalValue") {
		t.Fatal("clipped reference name", row)
	}
	press(a, tcell.KeyDown, tcell.KeyEnter)
	if a.active() != d || d.Row() != 2 || d.Col() != len([]rune(prefix)) || !d.dirty() {
		t.Fatal(screenText(a))
	}
}

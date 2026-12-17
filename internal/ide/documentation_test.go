package ide

import (
	"errors"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func checkDocumentationLinks(t *testing.T, a *app) {
	t.Helper()
	d := a.current()
	const unfinished = "package main\nimport \"log\"\nfunc main(){ log.Fatal("
	d.ReplaceText(unfinished)
	d.Move(2, len(d.Line(2)))
	press(a, tcell.KeyCtrlQ, "h")
	waitLanguageQuery(t, a)
	if s := screenText(a); !strings.Contains(s, "func log.Fatal") || !strings.Contains(s, "See also") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	if d.Text() != unfinished || d.Col() != len(d.Line(2)) {
		t.Fatal("documentation changed unfinished call")
	}
	const src = "package main\nimport \"log\"\nfunc main(){ log.Fatal(\"x\") }\n"
	d.ReplaceText(src)
	d.Move(2, 20)
	for _, completion := range []bool{false, true} {
		var list string
		if completion {
			press(a, tcell.KeyCtrlSpace)
			waitLanguageQuery(t, a)
			for i, item := range a.lang.popup.items {
				if item.Label == "Fatal" {
					a.lang.popup.index = i
					break
				}
			}
			list = screenText(a)
			if !strings.Contains(list, "›Fatal ") {
				t.Fatal(list)
			}
			press(a, tcell.KeyCtrlP, "?")
		} else {
			press(a, tcell.KeyCtrlQ, "h")
			waitLanguageQuery(t, a)
		}
		if s := screenText(a); !strings.Contains(s, "See also") || !strings.Contains(s, "Fatal is equivalent to Print") || !strings.Contains(s, "os.Exit(1).") || strings.Contains(s, "file:") || strings.Contains(s, "[Print]") {
			t.Fatal(s)
		}
		press(a, tcell.KeyTab)
		for i, name := range []string{"Print", "os.Exit"} {
			if i > 0 {
				press(a, tcell.KeyDown)
			}
			parent := screenText(a)
			if !strings.Contains(parent, "›"+name) || !strings.Contains(parent, "Enter Follow") {
				t.Fatal(parent)
			}
			press(a, tcell.KeyEnter)
			waitLanguageQuery(t, a)
			if s := screenText(a); !strings.Contains(s, "func "+strings.TrimPrefix(name, "os.")+"(") || strings.Contains(s, "file:") {
				t.Fatal(s)
			}
			press(a, tcell.KeyEsc)
			if s := screenText(a); s != parent {
				t.Fatal("lost parent selection", s)
			}
		}
		press(a, tcell.KeyEsc)
		if completion {
			if s := screenText(a); s != list {
				t.Fatal("lost completion selection", s)
			}
			press(a, tcell.KeyEsc)
		}
		if a.lang.popup.visible() || a.active() != d || d.Text() != src || d.Row() != 2 || d.Col() != 20 || len(a.lang.back) != 0 || a.lang.preview != nil {
			t.Fatal(screenText(a))
		}
	}
}

func TestDocumentationLinkArrows(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	press(a, tcell.KeyCtrlQ, "h")
	const doc = "func Read()\nSee [First] and [Last].\n[First]: file:///lib/go.go#1,6\n[Last]: file:///lib/go.go#9,6"
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Documentation: doc})
	original := screenText(a)
	press(a, tcell.KeyTab, tcell.KeyDown)
	if s := screenText(a); !strings.Contains(s, "›Last") || !strings.Contains(s, "↑↓ Select") {
		t.Fatal(s)
	}
	press(a, tcell.KeyDown, tcell.KeyEnter)
	q := a.lang.query
	if q.Target.Label != "Last" {
		t.Fatal("Down should stop at the last link", q)
	}
	press(a, tcell.KeyUp)
	a.languageEvent(lsp.Event{ID: q.ID, Documentation: "late reply"})
	if s := screenText(a); !strings.Contains(s, "›First") || a.lang.query.ID != 0 {
		t.Fatal(s)
	}
	press(a, tcell.KeyUp)
	if s := screenText(a); s != original || !strings.Contains(s, "↑↓ Scroll") {
		t.Fatal("Up from the first link should return to the text", s)
	}
	for _, key := range []tcell.Key{tcell.KeyPgUp, tcell.KeyPgDn} {
		press(a, tcell.KeyBacktab, key)
		if s := screenText(a); s != original {
			t.Fatal("paging should leave the links even when all text fits", s)
		}
	}
}

func TestDocumentationLinkViewport(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.lang.inbox = make(chan lsp.State, 1)
	press(a, tcell.KeyCtrlSpace)
	item := lsp.Suggestion{Label: "Read", Documentation: strings.Repeat("Text\n", 16) + "[A] [B] [C] [D] [E] [F] [G] [H] [I] [J]"}
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: []lsp.Suggestion{item}})
	press(a, tcell.KeyCtrlP, "?")
	a.draw()
	press(a, tcell.KeyDown)
	p := &a.lang.popup
	if p.scroll != 1 || p.selected != 0 {
		t.Fatal("Down should scroll before Tab")
	}
	press(a, tcell.KeyTab)
	for _, label := range "ABCDEFGHIJ" {
		if s := screenText(a); !strings.Contains(s, "›"+string(label)) {
			t.Fatal("selected link should stay visible", s)
		}
		press(a, tcell.KeyDown)
	}
	press(a, tcell.KeyTab)
	if s := screenText(a); !strings.Contains(s, "›A") {
		t.Fatal("Tab should wrap to the first link", s)
	}
	prev := p.scroll
	press(a, tcell.KeyPgDn)
	if p.selected != 0 || p.scroll <= prev || p.scroll != min(p.limit, prev+5) {
		t.Fatal("Page Down should scroll the text and clear link focus")
	}
	press(a, tcell.KeyTab)
	a.draw()
	prev = p.scroll
	press(a, tcell.KeyUp, tcell.KeyUp)
	if p.selected != 0 || p.scroll != prev-1 {
		t.Fatal("Up should resume scrolling after leaving the first link")
	}
	press(a, tcell.KeyBacktab)
	a.draw()
	prev = p.scroll
	press(a, tcell.KeyPgUp)
	if p.selected != 0 || p.scroll != prev-5 {
		t.Fatal("Page Up should scroll the text and clear link focus")
	}
}

func TestDocumentationHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	press(a, tcell.KeyCtrlQ, "h")
	doc := "func Read[T any](v []T)\n" + strings.Repeat("Wide 🙂 text\n", 18) + "See [First] and [Last].\n\n[Last]: file:///lib/go.go#9,6\n[First]: file:///lib/go.go#1,6"
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Documentation: doc})
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if size[0] == 40 {
			a.palette = limitedPalette()
		}
		press(a, tcell.KeyBacktab)
		if s := screenText(a); !strings.Contains(s, "›Last") || !strings.Contains(s, "Enter Follow") {
			t.Fatal(s)
		}
		press(a, tcell.KeyTab)
		parent := screenText(a)
		scroll := a.lang.popup.scroll
		if !strings.Contains(parent, "›First") || a.lang.popup.scroll == 0 {
			t.Fatal(parent)
		}
		press(a, tcell.KeyEnter)
		q := a.lang.query
		if q.Target.Path != "/lib/go.go" || q.Target.Position != (lsp.Position{Line: 0, Character: 5}) {
			t.Fatal(q)
		}
		press(a, tcell.KeyEsc)
		a.languageEvent(lsp.Event{ID: q.ID, Documentation: "Canceled"})
		if s := screenText(a); !strings.Contains(s, "›First") || a.lang.popup.scroll != scroll {
			t.Fatal(s)
		}
		press(a, tcell.KeyEnter)
		a.languageEvent(lsp.Event{ID: a.lang.query.ID, Err: errors.New("unavailable file:///private")})
		if s := screenText(a); !strings.Contains(s, "unavailable") || strings.Contains(s, "file:") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEnter)
		a.languageEvent(lsp.Event{ID: a.lang.query.ID, Documentation: "func First()\nFirst reads."})
		if s := screenText(a); !strings.Contains(s, "First reads.") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEsc)
		if s := screenText(a); !strings.Contains(s, "›First") || a.lang.popup.scroll != scroll {
			t.Fatal(s)
		}
		press(a, tcell.KeyPgUp)
	}
	press(a, tcell.KeyTab, tcell.KeyEnter)
	id := a.lang.query.ID
	typeText(a, "x")
	a.languageEvent(lsp.Event{ID: id, Documentation: "late"})
	if a.lang.popup.visible() {
		t.Fatal(screenText(a))
	}
}

func checkSelectorLinks(t *testing.T, a *app) {
	t.Helper()
	const header = `package main
import (
    "strings"
    lg "log"
)
type wrapper struct{*strings.Reader}
// Target holds the result.
type Target int
type Widget struct {
    // Field contains the [Target] value.
    Field Target
}
func main(){
`
	for _, tt := range []struct{ expr, name, link, want string }{
		{`r := strings.NewReader("x"); r.Si`, "Size", "Reader.ReadAt", "ReadAt implements"},
		{`r := wrapper{}; r.Si`, "Size", "Reader.ReadAt", "ReadAt implements"},
		{`r := strings.NewReader("x"); r.Re`, "Reset", "Reader", "A Reader implements"},
		{`strings.NewReader("x").Si`, "Size", "Reader.ReadAt", "ReadAt implements"},
		{`var readers []*strings.Reader; readers[0].Si`, "Size", "Reader.ReadAt", "ReadAt implements"},
		{`var w Widget; _ = w.Fie`, "Field", "Target", "Target holds the result"},
		{"lg.\n    Fat", "Fatal", "Print", "func Print("},
	} {
		t.Run(tt.expr, func(t *testing.T) {
			defer a.dismissLanguage()
			d := a.current()
			prefix := header + tt.expr
			src := prefix + "\n}\n"
			row := strings.Count(prefix, "\n")
			d.ReplaceText(src)
			col := len([]rune(d.Line(row)))
			d.Move(row, col)
			press(a, tcell.KeyCtrlSpace)
			waitLanguageQuery(t, a)
			for i, item := range a.lang.popup.items {
				if item.Label == tt.name {
					a.lang.popup.index = i
					break
				}
			}
			press(a, tcell.KeyCtrlP, "?", tcell.KeyTab)
			if s := screenText(a); !strings.Contains(s, "›"+tt.link) {
				t.Fatal(s)
			}
			press(a, tcell.KeyEnter)
			waitLanguageQuery(t, a)
			if !strings.Contains(a.lang.popup.doc, tt.want) {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc, tcell.KeyEsc)
			if d.Text() != src || d.Row() != row || d.Col() != col || !strings.Contains(screenText(a), "›"+tt.name+" ") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
		})
	}
}

func TestLiveVersionedCompletionLinks(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "go.mod", "module example.com/app\ngo 1.22\n")
	main := writeFixture(t, root, "main.go", "package main\n")
	const api = `// Target is the linked result.
type Target int
// Fetch returns a [Target].
func Fetch() Target { return 0 }
`
	writeFixture(t, root, "versioned/v2/api.go", "package versioned\n"+api)
	writeFixture(t, root, "other/v3/api.go", "package custom\n"+api)
	a := setup(t, 80, 25)
	if err := a.workspace.open(main); err != nil {
		t.Fatal(err)
	}
	a.startLanguage(exe)
	for _, tt := range []struct{ spec, qualifier string }{
		{`"example.com/app/versioned/v2"`, "versioned"},
		{`"example.com/app/other/v3"`, "custom"},
		{`alias "example.com/app/versioned/v2"`, "alias"},
	} {
		t.Run(tt.qualifier, func(t *testing.T) {
			defer a.dismissLanguage()
			d := a.current()
			line := "func main(){ " + tt.qualifier + ".Fet"
			src := "package main\nimport " + tt.spec + "\n" + line + " }\n"
			d.ReplaceText(src)
			d.Move(2, len(line))
			press(a, tcell.KeyCtrlSpace)
			waitLanguageQuery(t, a)
			if !strings.Contains(screenText(a), "›Fetch ") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "?", tcell.KeyTab, tcell.KeyEnter)
			waitLanguageQuery(t, a)
			if !strings.Contains(a.lang.popup.doc, "Target is the linked result") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc, tcell.KeyEsc)
			if d.Text() != src || d.Col() != len(line) || !strings.Contains(screenText(a), "›Fetch ") {
				t.Fatal(screenText(a))
			}
		})
	}
}

func TestCancelCompletionDocumentation(t *testing.T) {
	isolateState(t)
	const path = "example.com/widget/v2"
	for _, tt := range []struct {
		item   lsp.Suggestion
		method lsp.Method
		reply  lsp.Event
		want   lsp.DocLink
	}{
		{
			lsp.Suggestion{Label: "Fetch", Documentation: "See [Target]."},
			"resolve", lsp.Event{ImportPath: path},
			lsp.DocLink{Label: "Target", Owner: "Fetch", ImportPath: path},
		},
		{
			lsp.Suggestion{Label: "Size", Kind: 2, Documentation: "See [Reader.ReadAt]."},
			"typeDefinition", lsp.Event{Path: "/stdlib/reader.go", Receiver: "Reader"},
			lsp.DocLink{Label: "Reader.ReadAt", Owner: "Reader.Size", Path: "/stdlib/reader.go"},
		},
	} {
		t.Run(tt.item.Label, func(t *testing.T) {
			a := setup(t, 80, 25)
			a.lang.inbox = make(chan lsp.State, 1)
			press(a, tcell.KeyCtrlSpace)
			a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: []lsp.Suggestion{tt.item}})
			press(a, tcell.KeyCtrlP, "?", tcell.KeyTab)
			page := screenText(a)
			press(a, tcell.KeyEnter)
			q := a.lang.query
			if q.Method != tt.method {
				t.Fatal(q)
			}
			tt.reply.ID = q.ID
			a.languageEvent(tt.reply)
			pending := a.lang.query
			if pending.Method != "resolve" || pending.Target != tt.want || pending.ID == q.ID {
				t.Fatal(pending)
			}
			press(a, tcell.KeyEsc)
			a.languageEvent(lsp.Event{ID: pending.ID, Path: "/lib/api.go", Definition: &lsp.Position{}})
			if a.lang.query.ID != 0 || screenText(a) != page {
				t.Fatal(screenText(a))
			}
		})
	}
}

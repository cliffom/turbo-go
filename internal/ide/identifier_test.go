package ide

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestLiveIdentifierCompletion(t *testing.T) {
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
	writeFixture(t, root, "go.mod", "module example.com/demo\n")
	main := writeFixture(t, root, "main.go", `package main

import "fmt"

func main() {
    b := "Hello, world"
    fmt.Println(b)

}
`)
	helper := writeFixture(t, root, "helper.go", `package main

import "fmt"

// helper is a wrapper for fmt.Println.
func helper(text string) {
    fmt.Println(text)
}
`)
	a := setup(t, 80, 25)
	if err := a.workspace.open(main); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	a.startLanguage(exe)
	await := func(name string) {
		t.Helper()
		a.syncLanguage()
		timeout := time.After(45 * time.Second)
		for !a.lang.popup.visible() {
			select {
			case <-a.identifiers.due:
				a.checkIdentifier()
			case declaration := <-a.identifiers.checked:
				a.finishIdentifier(declaration)
			case e := <-a.lang.events:
				a.languageEvent(e)
			case <-timeout:
				t.Fatalf("missing %s\n%s", name, screenText(a))
			}
			a.syncLanguage()
		}
		a.draw()
	}
	complete := func(name string) {
		t.Helper()
		d.Move(7, 0)
		press(a, "    hel")
		await(name)
		if a.lang.popup.items[0].Label != name {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEnter)
		if d.Line(7) != "    "+name+"()" || d.Col() != 5+len(name) {
			t.Fatal(textWithCursor(d))
		}
		press(a, tcell.KeyCtrlZ)
		if d.Line(7) != "    hel" {
			t.Fatal(d.Text())
		}
		d.ReplaceText(strings.Replace(d.Text(), "    hel", "", 1))
	}
	complete("helper")
	if err := a.workspace.open(helper); err != nil {
		t.Fatal(err)
	}
	sibling := a.current()
	sibling.ReplaceText(strings.ReplaceAll(sibling.Text(), "helper", "helpUnsaved"))
	a.raise(d)
	complete("helpUnsaved")
	a.startLanguage(exe)
	complete("helpUnsaved")

	const scope = `package main
import "strings"
var globalName int
const fixedName = 1
type customType int
type namedInterface interface{}
func f(parameterName int) {
 localName := 1
 _ = strings.Clone("")
 _ =
}
`
	for _, name := range []string{"localName", "parameterName", "globalName", "fixedName", "customType", "namedInterface", "strings"} {
		d.ReplaceText(scope)
		d.Move(9, 4)
		press(a, name[:3])
		await(name)
		if !slices.ContainsFunc(a.lang.popup.items, func(s lsp.Suggestion) bool { return s.Label == name }) {
			t.Fatalf("missing %s\n%s", name, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
}

func TestIdentifierDismissal(t *testing.T) {
	isolateState(t)
	a := identifierApp(t)
	press(a, "ret", tcell.KeyEsc, "urnV")
	if a.identifiers.doc != nil {
		t.Error("keyword in the middle of a dismissed identifier")
	}
	press(a, " hel", tcell.KeyEsc, tcell.KeyCtrlK, tcell.KeyLeft, "hel")
	if a.identifiers.doc == nil {
		t.Error("new identifier after deleting the dismissed word")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlA, "hel")
	if a.identifiers.doc == nil {
		t.Error("replacing the selection failed to start completion")
	}
}

func TestIdentifierCancellation(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := identifierApp(t)
		press(a, "hel")
		<-a.identifiers.due
		a.checkIdentifier()
		obsolete := a.identifiers.checked
		press(a, "p")
		<-a.identifiers.due
		a.checkIdentifier()
		if obsolete != a.identifiers.checked {
			t.Fatal("overlapping scans")
		}
		a.finishIdentifier(<-obsolete)
		if a.lang.query.ID != 0 || a.identifiers.checked == nil {
			t.Fatal("obsolete parse sent a request")
		}
		a.finishIdentifier(<-a.identifiers.checked)
		if a.lang.query.Position.Character != 4 {
			t.Fatal("latest request lost")
		}
		press(a, tcell.KeyCtrlP, "oa")
		if a.autoIdentifiers || a.lang.query.ID != 0 {
			t.Fatal("toggle left an active request")
		}
		a.execute(cmdAutoIdentifiers)
		a.add(newDocument("plain.txt", ""))
		press(a, "hel")
		if a.identifiers.doc != nil {
			t.Fatal("completion outside Go")
		}
	})
}

func identifierApp(t *testing.T) *app {
	t.Helper()
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	a.syncLanguage()
	return a
}

func identifierReply(id int, names ...string) lsp.Event {
	e := lsp.Event{ID: id}
	for _, name := range names {
		e.Suggestions = append(e.Suggestions, lsp.Suggestion{Label: name, TextEdit: &lsp.Edit{Range: lsp.Range{End: lsp.Position{Character: 3}}, NewText: name}})
	}
	return e
}

func settleIdentifier(t *testing.T, a *app) int {
	t.Helper()
	if a.identifiers.due == nil {
		t.Fatal("missing debounce")
	}
	<-a.identifiers.due
	a.checkIdentifier()
	if a.identifiers.checked != nil {
		a.finishIdentifier(<-a.identifiers.checked)
	}
	a.syncLanguage()
	return a.lang.query.ID
}

func TestIdentifierBurst(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := identifierApp(t)
		press(a, "hé")
		if a.identifiers.due != nil {
			t.Fatal("two runes")
		}
		for _, r := range "lπ42" {
			press(a, string(r))
			a.syncLanguage()
			time.Sleep(149 * time.Millisecond)
			select {
			case <-a.identifiers.due:
				t.Fatal("early wakeup")
			default:
			}
			if a.lang.sent.Query.ID != 0 || a.lang.popup.visible() {
				t.Fatal("intermediate completion")
			}
		}
		before := time.Now()
		late := settleIdentifier(t, a)
		if time.Since(before) != time.Millisecond || late == 0 {
			t.Fatal("expected one request at 150 ms")
		}
		press(a, tcell.KeyBackspace2)
		a.syncLanguage()
		a.languageEvent(identifierReply(late, "stale"))
		if a.lang.sent.Query.ID != 0 || a.lang.popup.visible() {
			t.Fatal("stale completion")
		}
		id := settleIdentifier(t, a)
		if id == 0 || id == late {
			t.Fatal("missing broader request")
		}
		a.languageEvent(lsp.Event{ID: id})
		if a.status != "" || a.lang.popup.visible() {
			t.Fatal("no matches must be silent")
		}
		press(a, tcell.KeyBackspace, tcell.KeyBackspace, tcell.KeyBackspace)
		if a.identifiers.due != nil || a.current().Text() != "hé" {
			t.Fatal(a.current().Text())
		}
	})
}

func TestIdentifierSelection(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := identifierApp(t)
		press(a, "hel")
		e := identifierReply(settleIdentifier(t, a), "hel", "hello", "helper", "helpful")
		e.Suggestions[1].AdditionalTextEdits = []lsp.Edit{{NewText: "import"}}
		a.languageEvent(e)
		if len(a.lang.popup.items) != 2 || a.lang.popup.items[0].Label != "helper" {
			t.Fatal(a.lang.popup.items)
		}
		for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}, {80, 25}} {
			a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
			if s := screenText(a); !strings.Contains(s, "›helper") {
				t.Fatal(s)
			}
		}
		press(a, tcell.KeyDown, tcell.KeyCtrlP)
		a.syncLanguage()
		press(a, "?")
		if !strings.Contains(a.lang.popup.doc, "helpful") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.lang.popup.index != 1 || a.lang.popup.doc != "" {
			t.Fatal("lost selection")
		}
		press(a, tcell.KeyEsc, "p", tcell.KeyBackspace, "p")
		if a.identifiers.due != nil {
			t.Fatal("reopened after Esc")
		}
		press(a, " hel", tcell.KeyEsc, "p")
		if a.identifiers.due != nil {
			t.Fatal("Esc during delay")
		}
		press(a, " hel")
		id := settleIdentifier(t, a)
		press(a, tcell.KeyEsc, "p")
		a.languageEvent(identifierReply(id, "helper"))
		if id == 0 || a.identifiers.doc != nil || a.lang.popup.visible() {
			t.Fatal("Esc during query")
		}
		press(a, tcell.KeyCtrlSpace)
		if a.lang.query.Method != lsp.Completion {
			t.Fatal("manual override")
		}
	})
}

func TestIdentifierOwnership(t *testing.T) {
	isolateState(t)
	for _, action := range []string{"queued", "moved", "edited", "pending", "typed", "tab", "space", "dot", "paste", "focus", "offline", "toggle", "manual", "compact"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				a := identifierApp(t)
				d := a.current()
				press(a, "hel")
				id := settleIdentifier(t, a)
				enter := tcell.NewEventKey(tcell.KeyEnter, 0, 0)
				time.Sleep(time.Millisecond)
				if action != "pending" {
					a.languageEvent(identifierReply(id, "helper"))
					a.draw()
				}
				switch action {
				case "queued":
					a.key(enter)
				case "moved":
					d.Move(0, 2)
					press(a, tcell.KeyEnter)
				case "edited":
					d.ReplaceText("abc")
					d.Move(0, 3)
					press(a, tcell.KeyEnter)
				case "pending":
					press(a, tcell.KeyEnter)
					a.languageEvent(identifierReply(id, "helper"))
				case "typed":
					press(a, "p", tcell.KeyEnter)
				case "compact":
					a.screen.(tcell.SimulationScreen).SetSize(39, 13)
					a.draw()
					press(a, tcell.KeyEnter)
				case "tab":
					press(a, tcell.KeyTab)
				case "space":
					press(a, " ")
				case "dot":
					press(a, ".")
				case "paste":
					a.inputEvent(tcell.NewEventPaste(true))
					press(a, "foo")
					a.inputEvent(tcell.NewEventPaste(false))
				case "focus":
					a.inputEvent(tcell.NewEventFocus(false))
				case "offline":
					a.languageEvent(lsp.Event{Status: "offline", Failed: true})
					press(a, "p")
				case "toggle":
					press(a, tcell.KeyCtrlP, "oa", "p")
				case "manual":
					press(a, tcell.KeyCtrlK, "m")
				}
				if a.lang.popup.visible() || a.identifiers.doc != nil || strings.Contains(d.Text(), "helper") {
					t.Fatal(action, d.Text())
				}
				switch action {
				case "queued", "moved", "edited", "pending", "typed", "compact":
					if d.Len() != 2 {
						t.Fatal("lost newline", d.Text())
					}
				case "tab":
					if !strings.Contains(d.Text(), "\t") {
						t.Fatal(d.Text())
					}
				case "space":
					if d.Text() != "hel " {
						t.Fatal(d.Text())
					}
				case "paste":
					if d.Text() != "helfoo" {
						t.Fatal(d.Text())
					}
				case "dot", "manual":
					if a.lang.query.Method != lsp.Completion || a.lang.query.ID == id {
						t.Fatal(a.lang.query)
					}
				case "toggle":
					if a.autoIdentifiers {
						t.Fatal("option still on")
					}
				}
			})
		})
	}
}

func TestIdentifierOptions(t *testing.T) {
	isolateState(t)
	a := identifierApp(t)
	press(a, "hel", tcell.KeyCtrlP, "o")
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if s := screenText(a); !strings.Contains(s, "Automatic Identifier Completion ✓") {
			t.Fatal(s)
		}
	}
	press(a, "a", "p")
	if a.autoIdentifiers || a.identifiers.doc != nil {
		t.Fatal("option did not cancel")
	}
	for _, keys := range [][]any{{tcell.KeyCtrlSpace}, {tcell.KeyCtrlK, "m"}, {tcell.KeyCtrlP, "em"}, {"."}} {
		press(a, keys...)
		if a.lang.query.Method != lsp.Completion {
			t.Fatal(keys)
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyCtrlP, "oa", tcell.KeyEnter, "hel")
	if a.identifiers.due == nil {
		t.Fatal("not enabled")
	}
}

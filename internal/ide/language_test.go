package ide

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

func TestLanguageCommands(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct {
		id   commandID
		want lsp.Method
	}{
		{cmdCompletion, lsp.Completion},
		{cmdDefinition, lsp.Definition},
		{cmdHover, lsp.Hover},
		{cmdOrganizeImports, lsp.OrganizeImports},
		{cmdPackageSymbols, lsp.PackageSymbols},
		{cmdWorkspaceSymbols, lsp.WorkspaceSymbols},
		{cmdReferences, lsp.References},
	} {
		a := setupWithProgram(t, 80, 25)
		a.lang.inbox = make(chan lsp.State, 1)
		a.execute(tc.id)
		if q := a.lang.query; q.ID == 0 || q.Method != tc.want {
			t.Errorf("%s issued %+v, want %s", tc.id, q, tc.want)
		}
	}
}

func TestEmptyScratchDiagnostics(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	check := func(want int) {
		t.Helper()
		f := a.lang.snapshotFile(d)
		a.languageEvent(lsp.Event{Path: f.Path, Version: f.Version, Problems: []lsp.Diagnostic{{Message: "expected package"}}})
		if len(d.problems) != want {
			t.Fatal(screenText(a))
		}
	}
	check(0)
	press(a, "x")
	check(1)
	press(a, tcell.KeyCtrlZ)
	check(0)
	d.path = filepath.Join(t.TempDir(), "empty.go")
	check(1)
}

func TestDraftLanguageIdentity(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	press(a, "first", tcell.KeyCtrlN, "second")
	a.syncLanguage()
	state := <-a.lang.inbox
	first, second := a.windows[0], a.windows[1]
	if len(state.Files) != 2 || state.Files[0].Path == state.Files[1].Path {
		t.Fatal(state.Files)
	}
	a.askLanguage("definition", false)
	q := a.lang.query
	if q.Path != state.Files[1].Path {
		t.Fatal(q)
	}
	a.languageEvent(lsp.Event{ID: q.ID, Path: q.Path, Definition: &lsp.Position{Character: 2}})
	if a.current() != second || second.Col() != 2 {
		t.Fatal(screenText(a))
	}
	a.raise(first)
	event := lsp.Event{Path: q.Path, Version: second.snapshot.Version, Problems: []lsp.Diagnostic{{Message: "second only"}}}
	a.languageEvent(event)
	if len(first.problems) != 0 || len(second.problems) != 1 {
		t.Fatal(screenText(a))
	}
	a.raise(second)
	submitName(a, tcell.KeyCtrlS, filepath.Join(t.TempDir(), "second.go"))
	a.syncLanguage()
	a.languageEvent(event)
	if len(first.problems)+len(second.problems) != 0 || second.snapshot.Path != second.path || second.path == "" {
		t.Fatal(screenText(a))
	}
}

func TestLanguageSnapshots(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	a.syncLanguage()
	d := a.current()
	first := d.snapshot.Version
	typeText(a, "// edits")
	a.syncLanguage()
	typeText(a, ".")
	a.syncLanguage()
	q := a.lang.query
	if q.Method != "completion" {
		t.Fatal(q)
	}
	press(a, tcell.KeyEsc)
	a.syncLanguage()
	state := <-a.lang.inbox
	if len(state.Files) != 1 || state.Files[0].Text != d.Text() || state.Query.ID != 0 {
		t.Fatal(state)
	}
	a.languageEvent(lsp.Event{ID: q.ID, Documentation: "late"})
	a.languageEvent(lsp.Event{Version: first, Problems: []lsp.Diagnostic{{Message: "obsolete"}}})
	if a.lang.popup.visible() || len(d.problems) > 0 {
		t.Fatal("stale results applied")
	}

	a.messages("bad.go:12:5: old build")
	a.messageOffset = 3
	press(a, tcell.KeyEsc)
	d.Move(7, 1)
	d.ToggleBreakpoint()
	a.languageEvent(lsp.Event{Version: d.snapshot.Version, Problems: []lsp.Diagnostic{{Message: "a live error", Range: lsp.Range{Start: lsp.Position{Line: 7, Character: 1}}}}})
	if screen := screenText(a); !strings.Contains(screen, "●!") || !strings.Contains(screen, "a live error") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP)
	if screen := screenText(a); !strings.Contains(screen, " Problems ") || !strings.Contains(screen, ":8:5  a live error") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyEnter, tcell.KeyCtrlP)
	typeText(a, "cm")
	if a.view != "Messages" || a.messageOffset != 3 || len(a.items) != 1 || !strings.Contains(a.items[0], "old build") {
		t.Fatal(screenText(a))
	}
}

func TestLanguageLargeEditAndCancelledJump(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.Insert(strings.Repeat("// pasted text 🙂\n", 25000))
	a.syncLanguage()
	press(a, tcell.KeyCtrlQ, "g")
	a.syncLanguage()
	id := a.lang.query.ID
	press(a, tcell.KeyEsc)
	a.languageEvent(lsp.Event{ID: id, Definition: &lsp.Position{}})
	if id == 0 || d.Row() != 25000 || len(a.lang.back) != 0 {
		t.Fatal("cancelled jump changed position")
	}
	for range 12 {
		d.Insert(" ")
		a.syncLanguage()
	}
	latest := <-a.lang.inbox
	if len(latest.Files) != 1 || latest.Files[0].Text != d.Text() || latest.Query.ID != 0 {
		t.Fatal("did not coalesce pending updates")
	}
}

func TestLanguagePopup(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.Move(7, 6)
	a.syncLanguage()
	press(a, tcell.KeyCtrlQ, "h")
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Documentation: strings.Repeat("Wide 🙂 documentation.\n", 30)})
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if screen := screenText(a); !strings.Contains(screen, "Go Documentation") || !strings.Contains(screen, "Esc Back") {
			t.Fatal(screen)
		}
		press(a, tcell.KeyPgDn)
	}
	press(a, tcell.KeyEsc)
	if a.lang.popup.visible() || d.Col() != 6 {
		t.Fatal("lost cursor")
	}
	press(a, tcell.KeyCtrlSpace)
	item := lsp.Suggestion{Label: "Print", TextEdit: &lsp.Edit{Range: lsp.Range{Start: lsp.Position{Line: 7, Character: 5}, End: lsp.Position{Line: 7, Character: 12}}, NewText: "Print"}}
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: []lsp.Suggestion{item}})
	if screen := screenText(a); !strings.Contains(screen, "›Print") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyEnter)
	if !strings.Contains(d.Line(7), "fmt.Print(") {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if d.dirty() {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlSpace)
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: []lsp.Suggestion{item}})
	press(a, tcell.KeyTab)
	if !strings.Contains(d.Line(7), "P\trintln") {
		t.Fatal(d.Text())
	}
}

func TestCompletionTerminalKeys(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.ReplaceText("fmt.")
	d.Move(0, 4)
	for _, seq := range []string{"\x00", "\x1b[32;5u", "\x1b[27;5;32~", " "} {
		events := make(chan tcell.Event, 8)
		tcell.NewInputProcessor(events).ScanUTF8([]byte(seq))
		if len(events) != 1 {
			t.Fatalf("%q produced %d events", seq, len(events))
		}
		a.inputEvent(<-events)
		if seq == " " {
			if d.Text() != "fmt. " || a.lang.query.ID != 0 {
				t.Error("plain Space should insert a space")
			}
			continue
		}
		if a.lang.query.Method != "completion" || d.Text() != "fmt." || a.lang.automatic {
			t.Errorf("Ctrl+Space %q did not request completion at fmt.", seq)
		}
		press(a, tcell.KeyEsc)
	}
}

func TestCompletionBackspace(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.ReplaceText("fmt")
	d.Move(0, 3)
	typeText(a, ".app")
	reply := func(label string) {
		t.Helper()
		q := a.lang.query
		if q.Method != "completion" || q.Position.Character != d.Col() {
			t.Fatalf("missing request for %q: %+v", d.Text(), q)
		}
		a.languageEvent(lsp.Event{ID: q.ID, Suggestions: []lsp.Suggestion{{Label: label}}})
	}
	reply("Append")
	press(a, tcell.KeyBackspace)
	a.syncLanguage()
	if d.Text() != "fmt.ap" || !strings.Contains(screenText(a), " Complete ") {
		t.Error("Backspace should keep the popup open during refresh")
	}
	reply("Appendf")
	typeText(a, "zzz")
	a.languageEvent(lsp.Event{ID: a.lang.query.ID})
	if !strings.Contains(screenText(a), "No matches") {
		t.Fatal("lost completion after an unmatched prefix")
	}
	press(a, tcell.KeyBackspace2)
	late := a.lang.query.ID
	press(a, tcell.KeyBackspace, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyBackspace)
	a.syncLanguage()
	a.languageEvent(lsp.Event{ID: late, Suggestions: []lsp.Suggestion{{Label: "obsolete"}}})
	if d.Text() != "fmt." || late == 0 || len(a.lang.popup.items) != 0 {
		t.Fatal("rapid deletion accepted an obsolete suggestion")
	}
	reply("Println")
	if !strings.Contains(screenText(a), "›Println") {
		t.Fatal("missing suggestions at the dot")
	}
	press(a, tcell.KeyBackspace)
	if d.Text() != "fmt" || a.lang.popup.visible() || a.lang.query.ID != 0 {
		t.Fatal("deleting the dot should end completion")
	}
	typeText(a, ".界")
	press(a, tcell.KeyBackspace)
	reply("Append")
	typeText(a, "a")
	press(a, tcell.KeyEsc, tcell.KeyBackspace)
	if d.Text() != "fmt." || a.lang.popup.visible() || a.lang.query.ID != 0 {
		t.Fatal("Backspace reopened a dismissed completion")
	}
}

func TestCompletionHelp(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.Move(7, 5)
	before := d.Text()
	press(a, tcell.KeyCtrlSpace)
	edit := lsp.Edit{Range: lsp.Range{Start: lsp.Position{Line: 7, Character: 5}, End: lsp.Position{Line: 7, Character: 12}}, NewText: "Appendf"}
	items := []lsp.Suggestion{
		{Label: "Append", Detail: "func(b []byte, a ...any) []byte"},
		{Label: "Appendf", Detail: "func(b []byte, format string, a ...any) []byte", TextEdit: &edit,
			Documentation: "Appendf formats the result.\n" + strings.Repeat("More details.\n", 20)},
	}
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: items})
	click(a, 1, 24) // Ctrl+P, ? Help
	if s := screenText(a); !strings.Contains(s, "func Append(") || !strings.Contains(s, "No documentation available") {
		t.Fatal(s)
	}
	click(a, 1, 24) // Esc Back
	press(a, tcell.KeyDown)
	list := screenText(a)
	press(a, tcell.KeyCtrlP, "?")
	if s := screenText(a); !strings.Contains(s, "func Appendf(") || !strings.Contains(s, "Appendf formats") || !strings.Contains(s, "Esc Back") {
		t.Fatal(s)
	}
	press(a, tcell.KeyPgDn, tcell.KeyDown)
	if s := screenText(a); strings.Contains(s, "func Appendf(") || !strings.Contains(s, "More details.") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	if screenText(a) != list || !strings.Contains(list, "Ctrl+P, ? Help") || !strings.Contains(list, "›Appendf") {
		t.Fatal("lost completion selection or help hint", screenText(a))
	}
	if d.Text() != before || d.CanUndo() || d.Col() != 5 || d.Row() != 7 {
		t.Fatal("browsing help edited or moved the source")
	}
	press(a, tcell.KeyEnter)
	if !strings.Contains(d.Line(7), "fmt.Appendf(") {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlSpace)
	a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: items})
	press(a, tcell.KeyCtrlP, "?", tcell.KeyEsc, tcell.KeyEsc, tcell.KeyCtrlP, "hh")
	if a.lang.popup.visible() || a.view != "Help" || d.Text() != before {
		t.Fatal(screenText(a))
	}
}

func TestLanguageChangedUnderPopup(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	d.Move(7, 6)
	suggest := func() {
		press(a, tcell.KeyCtrlSpace)
		a.syncLanguage()
	}
	reply := func(id int) {
		a.languageEvent(lsp.Event{ID: id, Suggestions: []lsp.Suggestion{{Label: "old", TextEdit: &lsp.Edit{NewText: "old"}}}})
	}
	change := func() {
		d.ReplaceText(d.Text() + "// update elsewhere\n")
		a.syncLanguage()
	}
	suggest()
	id := a.lang.query.ID
	change()
	reply(id)
	if a.lang.popup.visible() {
		t.Fatal("accepted a reply for the previous version at an unchanged cursor")
	}
	for _, help := range []bool{false, true} {
		suggest()
		reply(a.lang.query.ID)
		if !a.lang.popup.visible() {
			t.Fatal("missing suggestion")
		}
		if help {
			press(a, tcell.KeyCtrlP, "?")
		}
		change()
		if a.lang.popup.visible() {
			t.Fatal("suggestion survived a document version change")
		}
	}
}

func TestDefinitionHistory(t *testing.T) {
	isolateState(t)
	root, rootErr := filepath.EvalSymlinks(t.TempDir())
	if rootErr != nil {
		t.Fatal(rootErr)
	}
	a := setupWithProgram(t, 80, 25)
	start := a.current()
	start.Move(7, 8)
	start.SelectFrom(editor.Position{Row: 7, Col: 5})
	other := newDocument(writeFixture(t, root, "other.go", "package p\n"), "package p\n")
	other.Insert("// unsaved\n")
	a.add(other)
	a.raise(start)
	pos := lsp.Position{Line: 1, Character: 1}
	a.definition(lsp.Event{Path: other.path, Definition: &pos})
	if a.current() != other || !other.dirty() {
		t.Fatal("open buffer replaced")
	}
	file := writeFixture(t, root, "lib.go", "package lib\nfunc F(){}\n")
	a.definition(lsp.Event{Path: file, Library: true, Definition: &pos})
	load := func() {
		select {
		case n := <-a.navigation:
			a.showLocation(n)
		case <-time.After(5 * time.Second):
			t.Fatal("navigation timeout")
		}
	}
	load()
	if a.lang.preview == nil || a.editable() || len(a.windows) != 2 || len(a.recent) != 0 {
		t.Fatal(screenText(a))
	}
	typeText(a, "x")
	press(a, tcell.KeyCtrlS)
	if a.active().dirty() || a.prompt != "" {
		t.Fatal("edited library")
	}
	a.execute("back")
	a.execute("back")
	if a.active() != start || start.Col() != 8 || !start.Selected() {
		t.Fatal("lost origin")
	}
	a.execute("forward")
	a.execute("forward")
	load()
	if a.active().path != file || a.lang.preview == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.active() != other {
		t.Fatal("Esc lost origin")
	}
	a.definition(lsp.Event{Path: filepath.Join(root, "missing.go"), Definition: &pos})
	load()
	if a.active() != other || len(a.lang.forward) != 1 {
		t.Fatal("failed jump changed history")
	}
}

func TestLiveLanguageWorkspace(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	root, rootErr := filepath.EvalSymlinks(t.TempDir())
	if rootErr != nil {
		t.Fatal(rootErr)
	}
	a := setup(t, 80, 25)
	a.startLanguage(exe)
	await := func(test func() bool) {
		t.Helper()
		timeout := time.After(45 * time.Second)
		for !test() {
			a.syncLanguage()
			select {
			case e := <-a.lang.events:
				if e.Err != nil {
					t.Fatalf("gopls: %v", e.Err)
				}
				a.languageEvent(e)
			case <-timeout:
				t.Fatalf("timeout: %s", screenText(a))
			}
		}
	}
	checkDocumentationLinks(t, a)
	checkSelectorLinks(t, a)
	scratch := a.current()
	scratch.ReplaceText("package main\n\nfunc main(){ strings.ToU }\n")
	scratch.Move(2, 24)
	press(a, tcell.KeyCtrlK)
	typeText(a, "m")
	await(func() bool { return a.lang.popup.visible() })
	press(a, tcell.KeyEsc)
	if a.lang.popup.visible() || scratch.Text() != "package main\n\nfunc main(){ strings.ToU }\n" {
		t.Fatal("cancelling completion changed scratch")
	}
	press(a, tcell.KeyCtrlSpace)
	await(func() bool { return a.lang.popup.visible() })
	found := false
	for i, item := range a.lang.popup.items {
		if item.Label == "ToUpper" {
			a.lang.popup.index = i
			found = true
			break
		}
	}
	if !found {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?", tcell.KeyEnter)
	if !strings.Contains(scratch.Text(), "\"strings\"") || !strings.Contains(scratch.Text(), "strings.ToUpper()") {
		t.Fatal(scratch.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if scratch.Text() != "package main\n\nfunc main(){ strings.ToU }\n" {
		t.Fatal(scratch.Text())
	}
	complete := func(source, label, want string) {
		t.Helper()
		before, after, _ := strings.Cut(source, "|")
		scratch.ReplaceText(before + after)
		scratch.Move(strings.Count(before, "\n"), len(before)-strings.LastIndexByte(before, '\n')-1)
		press(a, tcell.KeyCtrlSpace)
		await(func() bool { return a.lang.popup.visible() })
		for i, item := range a.lang.popup.items {
			if item.Label == label {
				a.lang.popup.index = i
				press(a, tcell.KeyEnter)
				break
			}
		}
		if got := textWithCursor(scratch); got != want {
			t.Fatalf("%s: got %q, want %q\n%s", label, got, want, screenText(a))
		}
	}
	const flags = "package main\nimport \"flag\"\nfunc main(){ flags := flag.NewFlagSet(\"test\", 0); "
	complete(flags+"flags.Us| }", "Usage", flags+"flags.Usage(|) }")
	complete(flags+"flags. /* field */\n Us| }", "Usage", flags+"flags. /* field */\n Usage(|) }")
	complete(flags+"flags.Us| = func(){} }", "Usage", flags+"flags.Usage| = func(){} }")
	complete(flags+"flag.Us| }", "Usage", flags+"flag.Usage(|) }")
	const callback = flags + "customUsage := func(){}; flags.Usage = "
	complete(callback+"customUs| }", "customUsage", callback+"customUsage| }")
	complete(flags+"if nil != flags.Us| {} }", "Usage", flags+"if nil != flags.Usage| {} }")
	complete(flags+"if nil ==\n flags.Us| {} }", "Usage", flags+"if nil ==\n flags.Usage| {} }")
	complete(flags+"flags.Us|,\n flag.Usage = nil, nil }", "Usage", flags+"flags.Usage|,\n flag.Usage = nil, nil }")
	const ready = "package main\nfunc main(){ isReady := func() bool { return true }; switch { case "
	complete(ready+"isRea|: } }", "isReady", ready+"isReady(|): } }")
	complete(ready+"\n isRea|: } }", "isReady", ready+"\n isReady(|): } }")
	const config = "package main\ntype Config struct{ Handle func() }\nvar _ = Config{"
	complete(config+"Han|}", "Handle", config+"Handle|}")
	complete(config+"Han|: nil}", "Handle", config+"Handle|: nil}")
	const callbacks = "package main\ntype Config struct{ Handle func() }\nfunc register(f func()) {}\nfunc main(){ cleanup := func(){}; "
	complete(callbacks+"register(clea|) }", "cleanup", callbacks+"register(cleanup|) }")
	complete(callbacks+"_ = []func(){clea|} }", "cleanup", callbacks+"_ = []func(){cleanup|} }")
	const send = callbacks + "ch := make(chan func(), 1); ch <- "
	complete(send+"clea| }", "cleanup", send+"cleanup| }")
	complete(callbacks+"_ = Config{clea|} }", "cleanup", callbacks+"_ = Config{cleanup|} }")
	complete(callbacks+"_ = Config{Handle: clea|} }", "cleanup", callbacks+"_ = Config{Handle: cleanup|} }")
	complete(callbacks+"a, b, c := cleanup,\n cleanup,\n clea| }", "cleanup", callbacks+"a, b, c := cleanup,\n cleanup,\n cleanup| }")
	const indexed = callbacks + "handlers := []Config{}; nextIndex := func() int {return 0}; if nil != handlers["
	complete(indexed+"nextInd|].Handle {} }", "nextIndex", indexed+"nextIndex(|)].Handle {} }")
	const local = "package main\nfunc main(){ handle := func(n int){}; "
	complete(local+"han| }", "handle", local+"handle(|) }")
	complete("package main\n// Pri|\nfunc Print() {}\n", "Print", "package main\n// Print|\nfunc Print() {}\n")
	complete("package main\nfunc Clone[T any](v T) T { return v }\nfunc main(){ Clo|[int](1) }\n", "Clone", "package main\nfunc Clone[T any](v T) T { return v }\nfunc main(){ Clone[int](|1) }\n")
	complete("package main\nimport \"fmt\"\nfunc main(){ fmt.Pr| /* log */(1) }\n", "Print", "package main\nimport \"fmt\"\nfunc main(){ fmt.Print /* log */(|1) }\n")
	complete("package main\nimport \"fmt\"\nfunc main(){ fmt.Fpr| }\n", "Fprintln", "package main\nimport \"fmt\"\nfunc main(){ fmt.Fprintln(|) }\n")
	press(a, "w)")
	if scratch.Line(2) != "func main(){ fmt.Fprintln(w) }" || scratch.Col() != 28 {
		t.Fatal(scratch.Text())
	}
	// Verify diagnostics from a fresh server before opening the saved modules.
	press(a, tcell.KeyCtrlP)
	typeText(a, "og")
	scratch.ReplaceText("package main\nfunc main(){ scratchAfterRestart() }\n")
	await(func() bool {
		return len(scratch.problems) > 0 && strings.Contains(scratch.problems[0].Message, "scratchAfterRestart")
	})
	var docs []*document
	for _, name := range []string{"first", "second"} {
		path, err := project.New(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		d := newDocument(path, project.Starter())
		d.ReplaceText("package main\nfunc main(){ " + name + "() }\n")
		docs = append(docs, d)
		a.add(d)
	}
	a.setTarget(project.NewProgramTarget(docs[0].path))
	target := a.target
	check := func() bool {
		return len(docs[0].problems) > 0 && strings.Contains(docs[0].problems[0].Message, "first") && len(docs[1].problems) > 0 && strings.Contains(docs[1].problems[0].Message, "second")
	}
	await(check)
	press(a, tcell.KeyCtrlP)
	typeText(a, "og")
	scratch.ReplaceText("package main\nfunc scratchAfterRestart() { missing() }\n")
	typeText(a, "// recovery")
	press(a, tcell.KeyEnter)
	await(check)
	a.raise(scratch)
	scratch.Move(1, 7)
	press(a, tcell.KeyCtrlQ, "h")
	waitLanguageQuery(t, a)
	if !strings.Contains(a.lang.popup.doc, "scratchAfterRestart") {
		t.Fatal("missing unsaved scratch declaration after restart", a.lang.popup.doc, a.status)
	}
	press(a, tcell.KeyEsc)
	if scratch.path != "" || !scratch.dirty() {
		t.Fatal("restart persisted scratch")
	}
	if a.target != target || !strings.HasPrefix(docs[1].Text(), "// recovery") {
		t.Fatal("lost edits or target")
	}
	saved, err := os.ReadFile(docs[1].path)
	if err != nil || string(saved) != project.Starter() {
		t.Fatal("unexpected write", err)
	}
	press(a, tcell.KeyCtrlP, "fa")
	typeText(a, filepath.Join(root, "loose.go"))
	press(a, tcell.KeyEnter)
	if scratch.path == "" || a.current() != scratch {
		t.Fatal(screenText(a))
	}
	a.syncLanguage()
	await(func() bool { return len(scratch.problems) > 0 })
}

func TestLiveLanguageWorkFile(t *testing.T) {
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
	writeFixture(t, root, "go.work", "go 1.22\nuse (\n ./one\n ./two\n)\n")
	writeFixture(t, root, "one/go.mod", "module local.test/one\ngo 1.22\n")
	writeFixture(t, root, "two/go.mod", "module local.test/two\ngo 1.22\n")
	entry := writeFixture(t, root, "one/main.go", "package main\nimport \"local.test/two\"\nfunc main(){ two.Hello() }\n")
	lib := writeFixture(t, root, "two/api.go", "package two\n")
	a := setup(t, 80, 25)
	if err := a.workspace.open(entry); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	if err := a.workspace.open(lib); err != nil {
		t.Fatal(err)
	}
	other := a.current()
	other.ReplaceText("package two\n// Hello greets the caller.\nfunc Hello() {}\n")
	a.raise(d)
	d.Move(2, 19)
	a.startLanguage(exe)
	press(a, tcell.KeyCtrlQ, "g")
	waitLanguageQuery(t, a)
	if a.current() != other || other.Row() != 2 || !other.dirty() {
		t.Fatal("unsaved cross-module definition", screenText(a))
	}
	a.execute("back")
	if a.current() != d || d.Col() != 19 {
		t.Fatal(screenText(a))
	}
}

func waitLanguageQuery(t *testing.T, a *app) {
	t.Helper()
	a.syncLanguage()
	timeout := time.After(30 * time.Second)
	for a.lang.query.ID != 0 {
		select {
		case event := <-a.lang.events:
			if event.Err != nil {
				t.Fatal(event.Err)
			}
			a.languageEvent(event)
			a.syncLanguage()
		case <-timeout:
			t.Fatal(a.lang.query.Method, "request timed out")
		}
	}
}

func TestDefinitionSupersededByInput(t *testing.T) {
	isolateState(t)
	file := writeFixture(t, t.TempDir(), "other.go", "package other\n")
	for _, input := range []string{"paste", "wheel"} {
		t.Run(input, func(t *testing.T) {
			a := setup(t, 80, 25)
			d := a.current()
			d.ReplaceText(strings.Repeat("// line\n", 60))
			a.definition(lsp.Event{Path: file, Definition: &lsp.Position{}})
			if a.navigation == nil {
				t.Fatal("expected a pending file load")
			}
			if input == "paste" {
				a.inputEvent(tcell.NewEventPaste(true))
				typeText(a, "pasted")
			} else {
				mouse(a, 10, 5, tcell.WheelDown)
			}
			waitSource(t, a)
			if input == "paste" {
				a.inputEvent(tcell.NewEventPaste(false))
				if !strings.HasPrefix(d.Text(), "pasted") {
					t.Error("paste lost")
				}
			} else if d.top == 0 {
				t.Error("did not scroll")
			}
			if a.active() != d || len(a.lang.back) != 0 {
				t.Fatal("superseded definition stole focus")
			}
		})
	}
}

func TestPreviewPagesUseDesktop(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	source := strings.Repeat("// line\n", 100)
	for _, name := range []string{"a.go", "b.go", "c.go"} {
		a.add(newDocument(name, source))
	}
	a.execute("tile")
	origin := a.current()
	tile := a.restored(a.desktop())[origin]
	a.lang.back = []visit{a.bookmark()}
	a.lang.preview = newDocument("lib.go", source)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		a.draw()
		press(a, tcell.KeyPgDn)
		if got, want := a.active().Row(), a.desktop().Dy()-3; got != want {
			t.Errorf("%v: preview moved %d lines, want %d", size, got, want)
		}
		press(a, tcell.KeyPgUp)
		if a.active().Row() != 0 || origin.Row() != 0 {
			t.Fatal("paging moved the underlying window or lost the preview position")
		}
	}
	a.screen.(tcell.SimulationScreen).SetSize(80, 25)
	press(a, tcell.KeyEsc, tcell.KeyPgDn)
	if a.active() != origin || origin.Row() != tile.Dy()-3 {
		t.Fatal("Esc did not restore tiled paging")
	}
}

func TestDefinitionHistoryAfterServerFailure(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	first := a.current()
	other := newDocument("other.go", "package other\n")
	a.add(other)
	a.raise(first)
	for _, d := range []*document{other, first, other} {
		a.definition(lsp.Event{Path: d.path, Definition: &lsp.Position{}})
	}
	a.execute("back")
	a.syncLanguage()
	a.languageEvent(lsp.Event{Status: "gopls unavailable", Failed: true})
	// The other file occurs in both directions. Only its visits should go.
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlW)
	a.syncLanguage()
	if len(a.lang.back) != 1 || a.lang.back[0].doc != first || a.disabled("back") != "" {
		t.Error("Back should retain only the open document")
	}
	if len(a.lang.forward) != 0 || a.disabled("forward") == "" {
		t.Error("Forward retained the closed document")
	}
	if len(a.lang.sent.Files) != 0 || len(a.lang.inbox) != 0 {
		t.Error("failed server retained source snapshots")
	}
	a.execute("closeAll")
	a.syncLanguage()
	if len(a.lang.back) != 0 || a.disabled("back") == "" {
		t.Error("Close All left stale navigation history")
	}
	// Opening a file replaces the untouched scratch buffer but keeps preview visits.
	preview := visit{path: "lib.go"}
	a.lang.back = []visit{preview, a.bookmark()}
	openPath(t, a, fixture(t, t.TempDir(), "main.go"))
	if len(a.lang.back) != 1 || a.lang.back[0] != preview {
		t.Fatal("replacing the scratch buffer should remove only its own visit")
	}
}

func TestPreviewSkipsMissingHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	start := a.current()
	root := t.TempDir()
	missing := visit{path: filepath.Join(root, "gone.go")}
	file := writeFixture(t, root, "preview.go", "package lib\n")
	a.lang.back = []visit{a.bookmark(), missing}
	a.lang.preview = newDocument(file, "package lib\n")
	press(a, tcell.KeyEsc)
	waitSource(t, a)
	if a.active() != start || len(a.lang.back) != 0 || len(a.lang.forward) != 1 {
		t.Fatal("Esc stuck on missing preview", screenText(a))
	}
	a.lang.forward = append(a.lang.forward, missing)
	a.execute("forward")
	waitSource(t, a)
	if a.navigation == nil {
		t.Fatal("Forward stuck on missing preview")
	}
	waitSource(t, a)
	if a.lang.preview == nil || a.active().name() != "preview.go" || len(a.lang.forward) != 0 {
		t.Fatal("lost forward destination", screenText(a))
	}
	a.lang.forward = []visit{missing}
	a.execute("forward")
	waitSource(t, a)
	if a.lang.preview == nil || len(a.lang.forward) != 0 {
		t.Fatal("failed Forward should retain the current preview")
	}
}

func TestPreviewStopDiscovery(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	preview := newDocument("lib.go", "package lib\n")
	a.lang.preview = preview
	cancelled := false
	a.discovery = make(chan discovery)
	a.cancelDiscovery = func() { cancelled = true }
	press(a, tcell.KeyCtrlC)
	if !cancelled || a.discovery != nil || a.active() != preview {
		t.Fatal("Ctrl+C should stop discovery and preserve the preview", screenText(a))
	}
}

func TestLiveLanguageManifestSave(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	for _, name := range []string{"one/go.mod", "go.work"} {
		t.Run(name, func(t *testing.T) {
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			const mod = "module local.test/one\n\ngo 1.22\n"
			config := mod + "\nrequire local.test/two v0.0.0\nreplace local.test/two => ../original\n"
			if name == "go.work" {
				writeFixture(t, root, "one/go.mod", mod)
				config = "go 1.22\nuse (\n ./one\n ./original\n)\n"
			}
			path := writeFixture(t, root, name, config)
			for _, dir := range []string{"original", "updated"} {
				writeFixture(t, root, dir+"/go.mod", "module local.test/two\n\ngo 1.22\n")
				writeFixture(t, root, dir+"/api.go", "package two\n// Hello from "+dir+".\nfunc Hello() {}\n")
			}
			entry := writeFixture(t, root, "one/main.go", "package main\n")
			a := setup(t, 80, 25)
			if err := a.workspace.open(entry); err != nil {
				t.Fatal(err)
			}
			d := a.current()
			d.ReplaceText("package main\nimport \"local.test/two\"\nfunc main(){ two.Hello() }\n")
			d.Move(2, 19)
			if err := a.workspace.open(path); err != nil {
				t.Fatal(err)
			}
			manifest := a.current()
			a.startLanguage(exe)
			check := func(want string) {
				t.Helper()
				a.raise(d)
				press(a, tcell.KeyCtrlQ, "h")
				waitLanguageQuery(t, a)
				if !d.dirty() || !strings.Contains(a.lang.popup.doc, "Hello from "+want) {
					t.Fatalf("want %s with unsaved source, got %q (%s)", want, a.lang.popup.doc, a.status)
				}
				press(a, tcell.KeyEsc)
			}
			check("original")
			a.raise(manifest)
			manifest.ReplaceText(strings.ReplaceAll(config, "original", "updated"))
			a.syncLanguage()
			check("original")
			a.raise(manifest)
			press(a, tcell.KeyCtrlS)
			if manifest.dirty() {
				t.Fatal("manifest save failed", screenText(a))
			}
			a.syncLanguage()
			check("updated")
		})
	}
}

func TestCancelPreviewLoad(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.back = []visit{a.bookmark(), {path: writeFixture(t, t.TempDir(), "prior.go", "package prior\n")}}
	preview := newDocument("lib.go", "package lib\n")
	a.lang.preview = preview
	for _, back := range []bool{false, true} {
		if back {
			a.execute("back")
		} else {
			a.definition(lsp.Event{Path: writeFixture(t, t.TempDir(), "next.go", "package next\n"), Library: true, Definition: &lsp.Position{}})
		}
		if a.navigation == nil {
			t.Fatal("expected pending navigation")
		}
		press(a, tcell.KeyEsc)
		if a.navigation != nil || a.active() != preview || len(a.lang.back) != 2 || len(a.lang.forward) != 0 {
			t.Fatal("Esc should only cancel the pending file load")
		}
	}
	press(a, tcell.KeyEsc)
	waitSource(t, a)
	if a.active().name() != "prior.go" {
		t.Fatal("second Esc should go back")
	}
}

func TestLiveLanguageCaseAlias(t *testing.T) {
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
	writeFixture(t, root, "go.mod", "module example.org/alias\ngo 1.22\n")
	writeFixture(t, root, "shared/lib.go", "package shared\n")
	alias := filepath.Join(root, "SHARED", "LIB.GO")
	if _, err := os.Stat(alias); os.IsNotExist(err) {
		t.Skip("case-sensitive volume")
	}
	main := writeFixture(t, root, "main.go", "package main\nimport \"example.org/alias/shared\"\nfunc main(){shared.Hello()}\n")
	a := setup(t, 80, 25)
	if err := a.workspace.open(main); err != nil {
		t.Fatal(err)
	}
	entry := a.current()
	if err := a.workspace.open(alias); err != nil {
		t.Fatal(err)
	}
	lib := a.current()
	lib.ReplaceText("package shared\n// Hello from the unsaved alias.\nfunc Hello(){ missing() }\n")
	lib.Move(2, 6)
	a.startLanguage(exe)
	press(a, tcell.KeyCtrlQ, "h")
	waitLanguageQuery(t, a)
	if !strings.Contains(a.lang.popup.doc, "unsaved alias") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	a.raise(entry)
	entry.Move(2, 20)
	press(a, tcell.KeyCtrlQ, "g")
	waitLanguageQuery(t, a)
	waitSource(t, a)
	if a.active() != lib || lib.Row() != 2 || len(a.windows) != 2 {
		t.Fatal(screenText(a))
	}
	timeout := time.After(30 * time.Second)
	for len(lib.problems) == 0 {
		select {
		case e := <-a.lang.events:
			a.languageEvent(e)
		case <-timeout:
			t.Fatal("no diagnostics for alias")
		}
	}
	if !strings.Contains(lib.problems[0].Message, "missing") {
		t.Fatal(lib.problems)
	}
}

func TestLanguageRecoveryHint(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}} {
		a := setup(t, size[0], size[1])
		a.lang.inbox = make(chan lsp.State, 1)
		const route = "Ctrl+P, O, G"
		a.languageEvent(lsp.Event{Status: "gopls restarting (3/3)"})
		if s := screenText(a); !strings.Contains(s, "restarting (3/3)") || strings.Contains(s, route) {
			t.Fatal(s)
		}
		fail := lsp.Event{Status: "gopls unavailable", Failed: true}
		a.languageEvent(fail)
		if s := screenText(a); !strings.Contains(s, route) || !strings.Contains(s, "gopls") {
			t.Fatal(s)
		}
		a.status = strings.Repeat("x", size[0]-23)
		if s := screenText(a); !strings.Contains(s, a.status) || strings.Contains(strings.Split(s, "\n")[size[1]-2], "Ctrl+P,") {
			t.Fatal(s)
		}
		a.status = ""
		if !strings.Contains(screenText(a), route) {
			t.Fatal("lost recovery hint")
		}
		a.languageEvent(lsp.Event{Ready: true})
		if s := screenText(a); strings.Contains(s, route) || !strings.Contains(s, "gopls ready") {
			t.Fatal(s)
		}
	}
}

func TestManualLanguageRecovery(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}} {
		a := setup(t, size[0], size[1])
		a.lang.exe = filepath.Join(t.TempDir(), "missing-gopls")
		typeText(a, "©")
		before := a.current().Text()
		if !strings.HasPrefix(before, "©") {
			t.Fatal("Option character consumed")
		}
		checkUnassigned := func() {
			t.Helper()
			done := a.lang.done
			for _, held := range []bool{false, true} {
				press(a, tcell.KeyCtrlK)
				if held {
					press(a, tcell.KeyCtrlG)
				} else {
					typeText(a, "g")
				}
				if a.lang.done != done || a.current().Text() != before || !strings.Contains(a.prefix.notice, "Unknown") {
					t.Fatal(screenText(a))
				}
			}
		}
		checkUnassigned()
		for range 3 {
			old := a.lang.done
			press(a, tcell.KeyCtrlP, "og")
			if s := screenText(a); a.lang.done == old || !strings.Contains(s, "Restarting gopls") || strings.Contains(s, "Ctrl+P, O, G") {
				t.Fatal(s)
			}
			checkUnassigned()
			a.syncLanguage()
			select {
			case e := <-a.lang.events:
				if !e.Failed || !errors.Is(e.Err, os.ErrNotExist) {
					t.Fatal(e)
				}
				a.languageEvent(e)
			case <-time.After(10 * time.Second):
				t.Fatal("missing server timeout")
			}
			if s := screenText(a); !strings.Contains(s, "Ctrl+P, O, G") || a.current().Text() != before {
				t.Fatal(s)
			}
			checkUnassigned()
		}
	}
}

func TestMenuDuringCompletionRefresh(t *testing.T) {
	isolateState(t)
	for _, help := range []bool{false, true} {
		for _, late := range []bool{false, true} {
			a := setup(t, 80, 25)
			a.lang.inbox = make(chan lsp.State, 1)
			d := a.current()
			d.ReplaceText("fmt.")
			d.Move(0, 4)
			press(a, tcell.KeyCtrlSpace)
			items := []lsp.Suggestion{{Label: "Println"}}
			a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: items})
			press(a, "P")
			refresh := a.lang.query.ID
			if refresh == 0 || a.lang.popup.message == "" {
				t.Fatal("expected completion refresh")
			}
			press(a, tcell.KeyCtrlP)
			if help {
				press(a, "?")
			}
			reply := lsp.Event{ID: refresh, Suggestions: items}
			if !late {
				a.languageEvent(reply)
			}
			if help {
				press(a, tcell.KeyEsc)
			} else {
				press(a, tcell.KeyCtrlP)
			}
			if late {
				a.languageEvent(reply)
			}
			if !a.editable() || a.lang.popup.visible() || a.lang.query.ID != 0 || d.Text() != "fmt.P" {
				t.Errorf("help=%v late=%v: stale completion %q", help, late, a.lang.popup.message)
			}
			press(a, tcell.KeyCtrlSpace)
			a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: items})
			if len(a.lang.popup.items) != 1 || a.lang.popup.message != "" {
				t.Fatal("fresh completion unavailable")
			}
		}
	}
}

func TestLiveDefinitionNavigation(t *testing.T) {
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
	// Resolve an offline dependency under a disposable Go module cache.
	t.Setenv("GOMODCACHE", filepath.Join(root, "cache"))
	writeFixture(t, root, "cache/example.org/lib@v1.0.0/go.mod", "module example.org/lib\ngo 1.22\n")
	writeFixture(t, root, "cache/example.org/lib@v1.0.0/lib.go", "package lib\nfunc Value() int { return 42 }\n")
	writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\nrequire example.org/lib v1.0.0\nreplace example.org/lib => ../cache/example.org/lib@v1.0.0\n")
	path := writeFixture(t, root, "app/main.go", "package main\n")
	a := setup(t, 80, 25)
	if err := a.workspace.open(path); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	const src = "package main\nimport (\"fmt\"; \"example.org/lib\")\nfunc main() { fmt.Println(lib.Value()) }\n"
	d.ReplaceText(src)
	a.startLanguage(exe)
	for _, tc := range []struct{ symbol, file string }{{"Println", "print.go"}, {"Value", "lib.go"}} {
		d.Move(2, strings.Index(d.Line(2), tc.symbol))
		origin := a.bookmark()
		press(a, tcell.KeyCtrlQ, "g")
		waitLanguageQuery(t, a)
		waitSource(t, a)
		preview := a.lang.preview
		if preview == nil || preview.name() != tc.file || len(a.windows) != 1 || len(a.recent) != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlJ, "1", tcell.KeyEnter, tcell.KeyCtrlF, "func "+tc.symbol+"(", tcell.KeyEnter)
		if a.prompt != "" || !strings.HasPrefix(preview.Line(preview.Row()), "func "+tc.symbol+"(") || preview.Col() != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlF, "(", tcell.KeyEnter, tcell.KeyCtrlRightSq)
		if []rune(preview.Line(preview.Row()))[preview.Col()] != ')' || preview.dirty() || preview.CanUndo() {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.bookmark() != origin || a.lang.preview != nil || d.Text() != src || !d.dirty() || !d.CanUndo() {
			t.Fatal("lost unsaved caller", screenText(a))
		}
	}
}

func TestCallCompletion(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct {
		kind                       int
		detail, suffix, text, want string
	}{
		{lsp.CompletionFunction, "", "", "Fprintln", "Fprintln(|)"},
		{lsp.CompletionFunction, "", "(w, x)", "Fprintln", "Fprintln(|w, x)"},
		{lsp.CompletionMethod, "", " (x)", "Foo", "Foo (|x)"},
		{lsp.CompletionMethod, "", "", "Foo()", "Foo(|)"},
		{lsp.CompletionField, "", "", "Field", "Field|"},
		{lsp.CompletionField, "func()", "", "Fn", "Fn(|)"},
		{lsp.CompletionVariable, "func(n int) error", "", "Fn", "Fn(|)"},
		{lsp.CompletionVariable, "func(int)", " /* keep */(42)", "Fn", "Fn /* keep */(|42)"},
		{lsp.CompletionField, "func()", " /* keep */ = fn", "Fn", "Fn| /* keep */ = fn"},
		{lsp.CompletionField, "func()", ", other = f, g", "Fn", "Fn|, other = f, g"},
		{lsp.CompletionVariable, "func() int", ", x); y = 1", "Fn", "Fn(|), x); y = 1"},
		{lsp.CompletionVariable, "func()", " := fn", "Fn", "Fn| := fn"},
		{lsp.CompletionField, "func()", " != nil", "Fn", "Fn| != nil"},
		{lsp.CompletionVariable, "func()", " == nil", "Fn", "Fn| == nil"},
		{lsp.CompletionVariable, "func() int", " == nilCount", "Fn", "Fn(|) == nilCount"},
		{lsp.CompletionField, "func() int", ": fn", "Fn", "Fn(|): fn"},
		{lsp.CompletionField, "[]func()", "", "Fns", "Fns|"},
		{lsp.CompletionVariable, "int", "", "Flag", "Flag|"},
	} {
		a := setup(t, 80, 25)
		d := a.current()
		d.Insert("pkg.F" + tc.suffix)
		d.Move(0, 5)
		a.lang.version = a.lang.snapshotFile(d).Version
		edit := lsp.Edit{Range: lsp.Range{Start: lsp.Position{Character: 4}, End: lsp.Position{Character: 5}}, NewText: tc.text}
		a.lang.popup = popup{items: []lsp.Suggestion{{Kind: tc.kind, Detail: tc.detail, TextEdit: &edit}}}
		press(a, tcell.KeyEnter)
		if got := textWithCursor(d); got != "pkg."+tc.want {
			t.Errorf("%q %q: got %q, want %q", tc.detail, tc.suffix, got, "pkg."+tc.want)
		}
		press(a, tcell.KeyCtrlZ)
		if got := textWithCursor(d); got != "pkg.F|"+tc.suffix {
			t.Fatal(got)
		}
	}
}

func TestFunctionValueContexts(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct {
		prefix, suffix string
		kind           int
		detail         string
		call           bool
	}{
		{"t.Cleanup(", ")", lsp.CompletionVariable, "func()", false},
		{"register(ctx, flags.", ")", lsp.CompletionField, "func()", false},
		{"register(", "", lsp.CompletionVariable, "func()", false},
		{"register(\n // callback\n ", ",\n)", lsp.CompletionVariable, "func()", false},
		{"Config{", "}", lsp.CompletionVariable, "func()", false},
		{"[]func(){", "}", lsp.CompletionVariable, "func()", false},
		{"[2]func(int){nil, ", "}", lsp.CompletionVariable, "func(int)", false},
		{"ch <- ", "", lsp.CompletionVariable, "func()", false},
		{"ch <-\n flags.", "", lsp.CompletionField, "func()", false},
		{"ch <- ", "", lsp.CompletionVariable, "func() int", true},
		{"done: ", "", lsp.CompletionVariable, "func()", true},
		{"select { case <-ch: ", " }", lsp.CompletionVariable, "func()", true},
		{"[]Config{{Handle: ", "}}", lsp.CompletionVariable, "func()", false},
		{"if nil != (", ") {}", lsp.CompletionVariable, "func() int", false},
		{"_ = Config{\n ", ",\n}", lsp.CompletionVariable, "func()", false},
		{"if active { ", " }", lsp.CompletionVariable, "func()", true},
		{"func run() error { ", " }", lsp.CompletionVariable, "func()", true},
		{"return ", "", lsp.CompletionVariable, "func()", false},
		{"defer ", "", lsp.CompletionVariable, "func()", true},
		{"登録(値, ", ")", lsp.CompletionVariable, "func()", false},
		{"Config{Handle: ", "}", lsp.CompletionVariable, "func()", false},
		{"Config{Handle: flags.", "}", lsp.CompletionField, "func()", false},
		{"Config{Handle: func(){ ", " }}", lsp.CompletionVariable, "func()", true},
		{"case ok: ", "", lsp.CompletionVariable, "func()", true},
		{"if nil != handlers[", "].Handle {}", lsp.CompletionVariable, "func() int", true},
		{"if nil != lookup(", ") {}", lsp.CompletionVariable, "func() int", true},
		{"if nil != handlers[index(a,b)].", " {}", lsp.CompletionField, "func()", false},
		{"a, b, c = first,\n second,\n ", "", lsp.CompletionVariable, "func()", false},
		{"a, b, c = first,\n second,\n third\n", "", lsp.CompletionVariable, "func()", true},
		{"use(", ")", lsp.CompletionVariable, "func() int", true},
		{"register(", "(1))", lsp.CompletionVariable, "func(int)", true},
		{"flags.Usage = ", "", lsp.CompletionVariable, "func()", false},
		{"saved := ", "", lsp.CompletionVariable, `func() (from "flag")`, false},
		{"saved := ", "", lsp.CompletionVariable, "func(fn func(int))", false},
		{"one, two = first, ", "", lsp.CompletionVariable, "func()", false},
		{"one, two = pair[0], ", "", lsp.CompletionVariable, "func()", false},
		{"if nil != handlers[i].", " {}", lsp.CompletionField, "func()", false},
		{"if nil != handlers[i].Fn && ", " {}", lsp.CompletionVariable, "func() bool", true},
		{"if flags.", " != // check\n nil {}", lsp.CompletionField, "func()", false},
		{"flags.Usage = other.", "", lsp.CompletionField, "func()", false},
		{"if nil != flags.", " {}", lsp.CompletionField, "func()", false},
		{"if nil == /* check */ ", " {}", lsp.CompletionVariable, "func()", false},
		{"if nilCount == ", " {}", lsp.CompletionVariable, "func() int", true},
		{"if notnil == ", " {}", lsp.CompletionVariable, "func() int", true},
		{"flags.", ", // next target\n other = f, g", lsp.CompletionField, "func()", false},
		{"flags.", ",\n a[index()] = f, g", lsp.CompletionField, "func()", false},
		{"use(", ",\n other)\nx = y", lsp.CompletionVariable, "func() bool", true},
		{"Config{", ": fn}", lsp.CompletionField, "func()", false},
		{"case ", ":", lsp.CompletionVariable, "func() bool", true},
		{"case flags.", " /* check */:", lsp.CompletionField, "func() bool", true},
		{"x := ", "", lsp.CompletionVariable, "func() int", true},
		{"x = ", "(1)", lsp.CompletionVariable, "func(int) int", true},
		{"x = ", "", lsp.CompletionVariable, "func() (int, error)", true},
		{"x := fn; ", "", lsp.CompletionVariable, "func()", true},
	} {
		t.Run(tc.prefix+"Fn"+tc.suffix, func(t *testing.T) {
			a := setup(t, 80, 25)
			d := a.current()
			d.Insert(tc.prefix + "F" + tc.suffix)
			row := strings.Count(tc.prefix, "\n")
			col := utf8.RuneCountInString(tc.prefix[strings.LastIndexByte(tc.prefix, '\n')+1:])
			d.Move(row, col+1)
			a.lang.version = a.lang.snapshotFile(d).Version
			edit := lsp.Edit{Range: lsp.Range{Start: lsp.At(row, col, d.Line(row)), End: lsp.At(row, col+1, d.Line(row))}, NewText: "Fn"}
			a.lang.popup = popup{items: []lsp.Suggestion{{Kind: tc.kind, Detail: tc.detail, TextEdit: &edit}}}
			press(a, tcell.KeyEnter)
			want := "Fn|" + tc.suffix
			if tc.call {
				want = "Fn(|)" + tc.suffix
			}
			if args, ok := strings.CutPrefix(tc.suffix, "("); ok && tc.call {
				want = "Fn(|" + args
			}
			if got := textWithCursor(d); got != tc.prefix+want {
				t.Errorf("got %q, want %q", got, tc.prefix+want)
			}
			press(a, tcell.KeyCtrlZ)
			if got := textWithCursor(d); got != tc.prefix+"F|"+tc.suffix {
				t.Fatal(got)
			}
		})
	}
}

func TestVariableCompletionWithImport(t *testing.T) {
	isolateState(t)
	// Before import, gopls sometimes knows only that the symbol is a variable.
	for _, tc := range []struct{ detail, want string }{
		{`var (from "flag")`, "Usage|"},
		{`func() (from "flag")`, "Usage(|)"},
	} {
		a := setup(t, 80, 25)
		d := a.current()
		d.Insert("package main\n\nfunc main(){ flag.Us }")
		d.Move(2, 20)
		before := textWithCursor(d)
		pos := lsp.Position{Line: 1}
		item := lsp.Suggestion{
			Kind: lsp.CompletionVariable, Detail: tc.detail,
			TextEdit:            &lsp.Edit{Range: lsp.Range{Start: lsp.Position{Line: 2, Character: 18}, End: lsp.Position{Line: 2, Character: 20}}, NewText: "Usage"},
			AdditionalTextEdits: []lsp.Edit{{Range: lsp.Range{Start: pos, End: pos}, NewText: "\nimport \"flag\"\n"}},
		}
		show := func() {
			a.lang.version = a.lang.snapshotFile(d).Version
			a.lang.popup = popup{items: []lsp.Suggestion{item}}
		}
		show()
		press(a, tcell.KeyEsc)
		if got := textWithCursor(d); got != before {
			t.Fatal(got)
		}
		show()
		press(a, tcell.KeyEnter)
		if got := textWithCursor(d); got != "package main\n\nimport \"flag\"\n\nfunc main(){ flag."+tc.want+" }" {
			t.Fatal(got)
		}
		press(a, tcell.KeyCtrlZ)
		if got := textWithCursor(d); got != before {
			t.Fatal(got)
		}
	}
}

func TestPairInput(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := a.current()
		press(a, "f([")
		if d.Text() != "f([])" || d.Col() != 3 {
			t.Fatal(screenText(a))
		}
		press(a, "i])")
		if d.Text() != "f([i])" || d.Col() != 6 {
			t.Fatal(screenText(a))
		}
		d.path = "notes.txt"
		press(a, "(")
		if d.Text() != "f([i])(" {
			t.Fatal(d.Text())
		}
	}
}

func TestCallableContexts(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ before, completion, want string }{
		{"fmt.Pr| /* log */(x)", "Print", "fmt.Print /* log */(|x)"},
		{"fmt.Pr|/* first */ /* ( */ (x)", "Print", "fmt.Print/* first */ /* ( */ (|x)"},
		{"pkg.F| /* ü */ [int] /* call */ (x)", "Foo", "pkg.Foo /* ü */ [int] /* call */ (|x)"},
		{"pkg.F|[int] /* note */", "Foo", "pkg.Foo[int](|) /* note */"},
		{"fmt.Pr| // (", "Print", "fmt.Print(|) // ("},
		{"fmt.Pr| /* unfinished (", "Print", "fmt.Print(|) /* unfinished ("},
		{"slices.Clo|[[]int](values)", "Clone", "slices.Clone[[]int](|values)"},
		{"pkg.F|[map[string]界] (x)", "Foo", "pkg.Foo[map[string]界] (|x)"},
		{"pkg.F|[\n []int,\n](x)", "Foo", "pkg.Foo[\n []int,\n](|x)"},
		{"pkg.F|[struct{ X int `json:\"]\"` }](x)", "Foo", "pkg.Foo[struct{ X int `json:\"]\"` }](|x)"},
		{"pkg.F|[int]", "Foo", "pkg.Foo[int](|)"},
		{"pkg.F|[int", "Foo", "pkg.Foo|[int"},
		{"// Pri|", "Print", "// Print|"},
		{"/* docs\n Pri| */", "Print", "/* docs\n Print| */"},
		{"func TestM|", "TestMain(m *testing.M)", "func TestMain(m *testing.M)|"},
		{"func TestM|", "TestMain", "func TestMain|"},
		{"func (r R) Pri|", "Print", "func (r R) Print|"},
	} {
		t.Run(tc.before, func(t *testing.T) {
			a := setup(t, 80, 25)
			d := a.current()
			before, after, _ := strings.Cut(tc.before, "|")
			d.Insert(before + after)
			row := strings.Count(before, "\n")
			col := len(before) - strings.LastIndexByte(before, '\n') - 1
			d.Move(row, col)
			start := strings.LastIndexAny(d.Line(row)[:col], " .") + 1
			a.lang.version = a.lang.snapshotFile(d).Version
			edit := lsp.Edit{Range: lsp.Range{Start: lsp.Position{Line: row, Character: start}, End: lsp.Position{Line: row, Character: col}}, NewText: tc.completion}
			a.lang.popup = popup{items: []lsp.Suggestion{{Kind: lsp.CompletionFunction, TextEdit: &edit}}}
			press(a, tcell.KeyEnter)
			if got := textWithCursor(d); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
			press(a, tcell.KeyCtrlZ)
			if d.Text() != before+after || d.Row() != row || d.Col() != col {
				t.Fatal(d.Text(), d.Row(), d.Col())
			}
		})
	}
}

func TestFunctionPair(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	press(a, "func test(")
	if d.Text() != "func test()" || d.Col() != 10 {
		t.Fatal(d.Text(), d.Col())
	}
	press(a, ") {")
	if d.Text() != "func test() {}" || d.Col() != 13 {
		t.Fatal(d.Text(), d.Col())
	}
	press(a, tcell.KeyEnter)
	if d.Text() != "func test() {\n\t\n}" || d.Row() != 1 || d.Col() != 1 {
		t.Fatal(d.Text(), d.Row(), d.Col())
	}
	press(a, "if ok {", tcell.KeyEnter)
	if d.Text() != "func test() {\n\tif ok {\n\t\t\n\t}\n}" || d.Row() != 2 || d.Col() != 2 {
		t.Fatal(d.Text(), d.Row(), d.Col())
	}
}

func textWithCursor(d *document) string {
	lines := strings.Split(d.Text(), "\n")
	line := []rune(lines[d.Row()])
	lines[d.Row()] = string(line[:d.Col()]) + "|" + string(line[d.Col():])
	return strings.Join(lines, "\n")
}

func TestPlainTextEnter(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	d.path = "notes.txt"
	press(a, "  {}", tcell.KeyLeft, tcell.KeyEnter)
	if got := textWithCursor(d); got != "  {\n  |}" {
		t.Fatalf("got %q", got)
	}
	press(a, tcell.KeyCtrlZ)
	if got := textWithCursor(d); got != "  {|}" {
		t.Fatalf("undo got %q", got)
	}
}

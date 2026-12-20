package ide

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestFoldedReplacementExample(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	one, two := newDocument("one.go", "DEMO demo"), newDocument("two.go", "Demo demo")
	a.add(one)
	a.add(two)
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t")
	chooseScope(a, "a")
	typeText(a, "demo")
	press(a, tcell.KeyTab)
	typeText(a, "demo")
	changeAllFromNewText(a)
	for _, old := range []string{"DEMO", "Demo"} {
		change := fmt.Sprintf("%q → %q", old, "demo")
		before := screenText(a)
		for _, label := range []string{"Case-insensitive", change, "2 replacements in 2 files", "Apply"} {
			if !strings.Contains(before, label) {
				t.Errorf("missing %s in preview", label)
			}
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, text := a.helpTopic(); !strings.Contains(text, change) || !strings.Contains(text, "Case-insensitive") {
			t.Errorf("missing example in %s", text)
		}
		press(a, tcell.KeyEsc)
		if screenText(a) != before {
			t.Fatal("lost preview on return from help")
		}
		press(a, tcell.KeyDown)
	}
	if one.Text() != "DEMO demo" || two.Text() != "Demo demo" {
		t.Fatal("preview changed the source")
	}
	press(a, tcell.KeyEnter)
	if one.Text() != "demo demo" || two.Text() != "demo demo" {
		t.Fatal("applied changes differ from preview")
	}
	one.Undo()
	two.Undo()
	if one.Text() != "DEMO demo" || two.Text() != "Demo demo" {
		t.Fatal("per-window undo lost original spelling")
	}
}

func TestCompactLineBounds(t *testing.T) {
	isolateState(t)
	for _, n := range []int{482, 12345} {
		a := setup(t, 40, 14)
		a.add(newDocument("long.go", strings.Repeat("text\n", n-1)+"last"))
		openLinePrompt(a)
		typeText(a, fmt.Sprint(n+1))
		press(a, tcell.KeyEnter)
		if !strings.Contains(screenText(a), fmt.Sprintf("1 to %d", n)) || string(a.input) != fmt.Sprint(n+1) {
			t.Error("lost line bound or draft", n)
		}
		press(a, tcell.KeyBackspace2)
		typeText(a, fmt.Sprint(n%10))
		press(a, tcell.KeyEnter)
		if a.prompt != "" || a.current().Row() != n-1 {
			t.Fatal("could not correct line number")
		}
	}
}

func TestOpenFilenameGroups(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo"}
	a.dialogState = dialogState{prompt: "open", picker: p}
	for _, side := range []string{"client", "server"} {
		for _, stage := range []string{"dev", "prod"} {
			name := side + "-internal-configuration-payments-processing-" + stage + "-generated-production-environment-payment-platform-settings.json"
			p.rows = append(p.rows, project.Item{Path: name})
		}
	}
	p.total = len(p.rows)
	for _, w := range []int{40, 80, 132} {
		a.screen.SetSize(w, 14)
		for i, item := range p.rows {
			p.index = i
			p.info = fileInfo{path: a.selectedOpenPath(), details: "1 byte  2026-12-15 10:40"}
			fields := strings.Split(item.Path, "-")
			f := a.pickerForm()
			cells := a.formInner(f.width) - 4
			row := f.list.row(i, cells)
			for _, label := range []string{row, f.detail} {
				if !strings.Contains(label, fields[0]) || !strings.Contains(label, fields[5]) || !strings.Contains(label, ".json") {
					t.Errorf("missing identity at %d in %q", w, label)
				}
			}
			if widthOf(row) > cells || widthOf(f.detail) > cells+4 {
				t.Errorf("label overflow at %d", w)
			}
		}
	}
}

func TestOpenVisibleCollisions(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 17) // Fit all four colliding rows on one page.
	p := &picker{root: "/repo"}
	a.dialogState = dialogState{prompt: "open", picker: p}
	// The group name falls between the visible prefix and the stage.
	for _, group := range []string{"east", "west"} {
		for _, stage := range []string{"dev", "prod"} {
			name := strings.Repeat("東京", 5) + group + strings.Repeat("-shared", 8) + stage + "-configuration.json"
			p.rows = append(p.rows, project.Item{Path: name})
		}
	}
	l := a.pickerForm().list
	// Paint a page from a very large directory. Reading any other row
	// through the formatter would run past the fixture.
	l.count = 1000000
	for i, label := range l.visibleRows(0, 30) {
		if !strings.HasPrefix(label, fmt.Sprintf("#%d 東京", i+1)) || widthOf(label) > 30 {
			t.Errorf("ambiguous or overflowing label %q", label)
		}
	}
}

func TestDecisionHelpDocument(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	review := newDocument("/repo/client/東京/settings.json", "edited")
	a.add(review)
	a.add(newDocument("/repo/server/東京/settings.json", "running"))
	for _, id := range []promptID{promptDiscard, promptReload, promptEndings} {
		a.dialogState = dialogState{prompt: id}
		a.batch = &batch{review: review}
		before := screenText(a)
		press(a, tcell.KeyCtrlP, "?")
		if _, body := a.helpTopic(); !strings.Contains(body, review.path) || strings.Contains(body, a.current().path) {
			t.Errorf("wrong document in %s help: %q", id, body)
		}
		press(a, tcell.KeyEnd, tcell.KeyEsc)
		if screenText(a) != before {
			t.Error("decision changed under help")
		}
	}
	a.prompt = "discard"
	a.batch.review = newDocument("", "draft")
	if _, body := a.helpTopic(); !strings.Contains(body, "NONAME.GO") {
		t.Error("missing scratch identity")
	}
}

func TestLongReplacementHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	prefix := strings.Repeat("東京", 18)
	a.replacements = []string{prefix + "-dev", prefix + "-prod", "new-" + prefix}
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyTab)
	typeText(a, "draft")
	press(a, tcell.KeyDown, tcell.KeyDown)
	before := screenText(a)
	for _, part := range []string{"-dev\"", "-prod\"", "\"new-"} {
		if !strings.Contains(before, part) {
			t.Errorf("missing history distinction %q", part)
		}
	}
	press(a, tcell.KeyCtrlP, "?")
	if _, body := a.helpTopic(); !strings.Contains(body, a.replacements[1]) {
		t.Error("missing full history value")
	}
	press(a, tcell.KeyEsc)
	if screenText(a) != before {
		t.Fatal("lost selection")
	}
	press(a, tcell.KeyEsc)
	if string(a.newText.input) != "draft" {
		t.Fatal("lost original draft")
	}
}

func TestDoubleClickHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.replacements = []string{"", "literal"}
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyTab)
	typeText(a, "draft")
	press(a, tcell.KeyDown)
	clickModalText(t, a, "literal")
	if a.history == nil || *a.history.index != 1 || string(a.newText.input) != "draft" {
		t.Fatal("single click should only select")
	}
	clickModalText(t, a, "literal")
	if a.history != nil || a.prompt != "replace" || a.focus != 1 || string(a.newText.input) != "literal" || a.newText.caret != 7 {
		t.Fatal("double click should fill the field and keep editing")
	}
}

func TestCompactShortcutsFirstPage(t *testing.T) {
	isolateState(t)
	for _, count := range []int{0, 20} {
		a := setup(t, 40, 14)
		a.dialogState = dialogState{prompt: promptOpen, picker: &picker{root: "/repo", rows: make([]project.Item, count)}}
		if count > 0 {
			a.openHistory = []string{"prior"}
		}
		typeText(a, "draft")
		press(a, tcell.KeyCtrlP, "??")
		first := strings.Join(a.contextForm().lines, "\n")
		for _, key := range []string{"Ctrl+B Browse", "Run", "Stop", "Ctrl+C"} {
			if !strings.Contains(first, key) {
				t.Errorf("missing %s on first page\n%s", key, first)
			}
		}
	}
}

func TestOpenByteUnits(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	t.Chdir(root)
	for i := range 3 {
		writeFixture(t, root, fmt.Sprintf("%d.txt", i), strings.Repeat("x", i))
	}
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	for _, want := range []string{"0 bytes ", "1 byte ", "2 bytes "} {
		next := a.nextFileInfo()
		if next == nil {
			t.Fatal("no file information requested for", want)
		}
		a.applyFileInfo(<-next)
		if !strings.Contains(screenText(a), want) {
			t.Error("missing", want)
		}
		press(a, tcell.KeyDown)
	}
}

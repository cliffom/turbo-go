package ide

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestReviewLongMatch(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	prefix := strings.Repeat("東京", 32)
	from, to := prefix+"before"+prefix+"old", prefix+"after"+prefix+"new"
	d := newDocument("main.go", "// "+from)
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a")
	typeText(a, from)
	press(a, tcell.KeyTab)
	typeText(a, to)
	press(a, tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t", tcell.KeyEnter)
	for _, w := range []int{40, 80, 132} {
		a.screen.SetSize(w, 14)
		f := a.proposalForm()
		if line := f.lines[1]; !strings.Contains(line, "…]") || widthOf(line) > a.formInner(f.width) {
			t.Errorf("incomplete match at %d: %q", w, line)
		}
		before := screenText(a)
		press(a, tcell.KeyCtrlP, "?")
		if _, body := a.helpTopic(); !strings.Contains(body, from) || !strings.Contains(body, to) {
			t.Error("missing full edit in help")
		}
		press(a, tcell.KeyEnd, tcell.KeyEsc)
		if screenText(a) != before {
			t.Fatal("help moved the proposal")
		}
	}
	press(a, tcell.KeyEsc)
	if d.Text() != "// "+from || d.CanUndo() {
		t.Fatal("review edited source")
	}
}

func TestPreviewFileIdentity(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, side := range []string{"client", "server"} {
		a.add(newDocument(filepath.Join("/repo", side, "services/platform/internal/generated/production/shared/configuration/settings.json"), "NEEDLE needle"))
	}
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t")
	chooseScope(a, "a")
	typeText(a, "needle")
	press(a, tcell.KeyTab)
	typeText(a, "needle")
	changeAllFromNewText(a)
	for i, side := range []string{"client", "server"} {
		for _, w := range []int{40, 80, 132} {
			a.screen.SetSize(w, 14)
			row := a.previewForm().list.row(i, a.formInner(64)-4)
			if !strings.Contains(row, side) || widthOf(row) > a.formInner(64)-4 {
				t.Errorf("missing directory at %d: %q", w, row)
			}
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, body := a.helpTopic(); !strings.Contains(body, a.preview[i].doc.path) || !strings.Contains(body, "NEEDLE") {
			t.Errorf("missing %s identity or example", side)
		}
		press(a, tcell.KeyEsc, tcell.KeyDown)
	}
	press(a, tcell.KeyEsc)
}

func TestEntryFeedback(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	name := strings.Repeat("service-", 14) + "東京.go"
	a := setup(t, 40, 14)
	openPath(t, a, fixture(t, root, name))
	for _, key := range []string{"fa", "fc"} {
		submitName(a, key, name)
		if !strings.Contains(screenText(a), "already open") || string(a.input) != name {
			t.Error("missing conflict reason or draft", key)
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, body := a.helpTopic(); !strings.Contains(body, name) || !strings.Contains(body, "already open") {
			t.Error("missing conflict details", key)
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlU, tcell.KeyEnter)
		if a.problem == "" || !strings.Contains(screenText(a), a.problem) {
			t.Error("empty entry error clipped")
		}
		press(a, tcell.KeyEsc)
	}
}

func TestPendingTargetNotice(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for _, action := range []commandID{cmdRun, cmdBuild} {
		a.dialogState = dialogState{prompt: "target", pending: action, picker: &picker{}}
		a.showTargets([]project.Target{{Root: "/repo", Dir: "/repo/cmd/serve"}})
		for _, verb := range []string{"Select", "Select", "Cancel", "Help"} {
			notice := a.pickerForm().notice
			if strings.Contains(notice, "Enter") || !strings.Contains(notice, commandByID(action).label) || !strings.Contains(footerText(a), "Enter "+verb) {
				t.Errorf("%s: %q %q", verb, notice, footerText(a))
			}
			press(a, tcell.KeyTab)
		}
		press(a, tcell.KeyEsc)
		if a.job != nil || a.target.Dir != "" {
			t.Fatal("unexpected launch or selection")
		}
	}
}

func TestLongFileQuery(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, n := range []int{103, 142} {
		query := strings.Repeat("a", n)
		a.files = &fileResults{query: query, root: "/repo", files: 1, hits: []fileHit{{path: "/repo/x.go", relative: "x.go", match: query[:96]}}}
		a.dialogState = dialogState{prompt: "fileResults"}
		for _, w := range []int{40, 80, 132} {
			a.screen.SetSize(w, 14)
			f := a.resultsForm()
			if !strings.HasSuffix(f.lines[2], "…\"") || widthOf(f.lines[2]) > formContent(f.width) {
				t.Errorf("query at %d missing closing quote", w)
			}
			if !strings.Contains(f.list.row(0, formContent(f.width)-4), "…]") {
				t.Errorf("match at %d hides truncation", w)
			}
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, text := a.helpTopic(); !strings.Contains(text, "\""+query+"\"") {
			t.Error("query missing in help", n)
		}
		press(a, tcell.KeyEsc)
	}
}

func TestShortcutPageFit(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyCtrlP, "??")
	for w := 40; w <= 82; w++ {
		a.screen.SetSize(w, 14)
		first := strings.Join(a.contextForm().lines, "\n")
		if !strings.Contains(first, "Ctrl+R") || !strings.Contains(first, "Ctrl+C") || strings.Contains(first, "/  \n") {
			t.Errorf("incomplete shortcuts at %d: %s", w, first)
			break
		}
	}
}

func TestEntrySpacing(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, id := range []promptID{promptNew, promptNewGraphics, promptSave, promptProject, promptCopy, promptOpenWorkspace} {
		a.dialogState = dialogState{prompt: id}
		_, base := modalPosition(t, a, "Base: ")
		_, input := modalPosition(t, a, focusMarker)
		_, button := modalPosition(t, a, "«")
		if input-base != 2 || button-input != 2 {
			t.Error(id, "expected a blank row on both sides of input", base, input, button)
		}
	}
}

func TestOpenPathHistory(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	t.Chdir(root)
	file := fixture(t, root, "other.go")
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	path := filepath.Join(a.picker.root, filepath.Base(file))
	typeText(a, "other.go")
	press(a, tcell.KeyEnter, tcell.KeyCtrlO)
	waitPicker(t, a)
	typeText(a, "draft")
	press(a, tcell.KeyLeft)
	before := screenText(a)
	press(a, tcell.KeyCtrlY)
	if a.history == nil {
		t.Fatal("F2 did not open path history")
	}
	press(a, tcell.KeyCtrlP, "?")
	if _, body := a.helpTopic(); !strings.Contains(body, path) {
		t.Fatal("missing absolute path", body)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if screenText(a) != before || a.caret != 4 {
		t.Fatal("history lost draft")
	}
	clickModalText(t, a, "▼")
	x, y := modalPosition(t, a, "▶ History")
	click(a, x, y+1)
	click(a, x, y+1)
	if a.prompt != "open" || a.history != nil || string(a.input) != path || a.picker.useRow {
		t.Fatal("history did not return to Path", screenText(a))
	}
	press(a, tcell.KeyDown)
	if !a.picker.useRow || a.history != nil {
		t.Fatal("Down must still select files")
	}
	press(a, tcell.KeyCtrlU)
	typeText(a, "missing.go")
	press(a, tcell.KeyEnter, tcell.KeyCtrlY)
	if a.history == nil || a.history.count != 1 {
		t.Fatal("failed lookup entered history")
	}
}

func TestOpenListTyping(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo", rows: []project.Item{{Path: "bin", Dir: true}, {Path: "entry.go"}, {Path: "notes.txt"}, {Path: "number.go"}, {Path: "東京.go"}}, total: 5}
	a.dialogState = dialogState{prompt: "open", picker: p}
	typeText(a, "draft")
	press(a, tcell.KeyTab)
	typeText(a, "nu")
	if a.prompt != "open" || p.index != 3 || !p.useRow || string(a.input) != "draft" {
		t.Fatal("list typing invoked a button or changed Path")
	}
	press(a, tcell.KeyHome)
	typeText(a, "東")
	if p.index != 4 {
		t.Fatal("Unicode prefix")
	}
	press(a, tcell.KeyUp)
	typeText(a, "b")
	if p.index != 0 || a.results != nil {
		t.Fatal("directory prefix browsed the draft")
	}
	press(a, tcell.KeyBacktab)
	if a.focus != 0 || p.useRow || string(a.input) != "draft" {
		t.Fatal("return to Path")
	}
}

func TestOverlayChrome(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {41, 14}, {42, 14}, {43, 15}, {60, 14}, {80, 25}, {108, 48}, {132, 43}} {
		w, h := size[0], size[1]
		a := setup(t, w, h)
		a.add(newDocument("main.go", strings.Repeat("line\n", 100)))
		a.draw()
		edges := func() string {
			var cells strings.Builder
			for y := 2; y < h-2; y++ {
				for _, x := range []int{0, w - 2, w - 1} {
					s, style, _ := a.screen.Get(x, y)
					if style == a.palette[dropShadow] {
						cells.WriteString("shadow")
					}
					cells.WriteString(s)
				}
			}
			return cells.String()
		}
		want := edges()
		check := func(name string) {
			if got := edges(); got != want {
				t.Errorf("%s obscured the window frame or scrollbar at %dx%d", name, w, h)
			}
			a.draw()
		}
		for i, menu := range menus {
			a.menu = i
			a.menuBar(w)
			a.menu = -1
			check(menu.name)
		}
		a.drawProblems(w, h)
		check("Problems")
		a.drawRows(w, h, "Messages", []string{"text"}, false, 0, 0, 0)
		check("Messages")
		a.dialogState = dialogState{prompt: "open", picker: &picker{}}
		a.drawForm(w, h, a.pickerForm())
		check("Open")
		a.openHistory = []string{"/repo/main.go"}
		press(a, tcell.KeyCtrlY)
		a.drawForm(w, h, a.pickerForm())
		a.dialogState = dialogState{}
		check("History")
		a.files = &fileResults{query: "hello"}
		a.drawForm(w, h, a.resultsForm())
		check("Results")
		for _, x := range []int{0, w - 2} {
			a.lang.popup = popup{message: "complete"}
			a.lang.popup.cursor.X, a.lang.popup.cursor.Y = x, 3
			a.drawPopup(w, h)
			a.lang.popup = popup{}
			check("Completion")
			a.lang.popup.doc = "docs"
			a.lang.popup.cursor.X, a.lang.popup.cursor.Y = x, 3
			a.drawPopup(w, h)
			a.lang.popup = popup{}
			check("Documentation")
		}
	}
}

func TestOpenBrowseHistory(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	t.Chdir(root)
	for _, name := range []string{"apple.go", "banana.go"} {
		fixture(t, root, name)
	}
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlO, tcell.KeyTab)
	typeText(a, "ban")
	waitPicker(t, a)
	if a.picker.index != 1 {
		t.Fatal("list search lost during scan")
	}
	press(a, tcell.KeyBacktab)
	typeText(a, "missing")
	press(a, tcell.KeyCtrlB)
	waitPicker(t, a)
	if len(a.openHistory) != 0 || string(a.input) != "missing" {
		t.Fatal("failed Browse")
	}
	press(a, tcell.KeyCtrlU)
	typeText(a, ".")
	dir := a.picker.root
	press(a, tcell.KeyCtrlB)
	waitPicker(t, a)
	if len(a.openHistory) != 1 || a.openHistory[0] != dir {
		t.Fatal("expected resolved directory", a.openHistory)
	}
	press(a, tcell.KeyCtrlY, tcell.KeyEnter, tcell.KeyCtrlB)
	waitPicker(t, a)
	if len(a.openHistory) != 1 {
		t.Fatal("duplicate directory")
	}
	typeText(a, "..")
	press(a, tcell.KeyCtrlB, tcell.KeyEsc)
	if a.results != nil || len(a.openHistory) != 1 {
		t.Fatal("cancelled Browse")
	}
}

func TestOpenHistoryScroll(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	p := &picker{root: "/repo"}
	for i := range 18 {
		name := string(rune('a'+i)) + ".go"
		p.rows = append(p.rows, project.Item{Path: name})
		a.openHistory = rememberText(a.openHistory, filepath.Join(p.root, name))
	}
	p.total = len(p.rows)
	a.dialogState = dialogState{prompt: "open", picker: p}
	press(a, tcell.KeyTab, tcell.KeyEnd, tcell.KeyBacktab)
	before := screenText(a)
	top := a.listTop
	press(a, tcell.KeyCtrlY, tcell.KeyHome)
	a.draw()
	if a.listTop != top || top == 0 {
		t.Fatal("history scrolled folder")
	}
	press(a, tcell.KeyEnd, tcell.KeyEsc)
	if screenText(a) != before {
		t.Fatal("history moved selection")
	}
	press(a, tcell.KeyCtrlY, tcell.KeyEnd, tcell.KeyEnter)
	if string(a.input) != "/repo/a.go" || a.picker.useRow {
		t.Fatal("history did not restore the typed target")
	}
}

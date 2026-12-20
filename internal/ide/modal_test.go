package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestFormListNavigation(t *testing.T) {
	index := 0
	l := formList{index: &index, count: 11, page: 4}
	for _, tc := range []struct {
		key  tcell.Key
		want int
	}{
		{tcell.KeyUp, 0}, {tcell.KeyPgDn, 4}, {tcell.KeyEnd, 10}, {tcell.KeyDown, 10}, {tcell.KeyPgUp, 6}, {tcell.KeyHome, 0},
	} {
		l.move(tc.key)
		if index != tc.want {
			t.Fatalf("key %d: got %d, want %d", tc.key, index, tc.want)
		}
	}
	l.count = 0
	l.move(tcell.KeyEnd)
	if index != 0 {
		t.Fatal("moved into empty list")
	}
}

func TestModalDecisions(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, fixture(t, t.TempDir(), "file.go"))
	typeText(a, "draft")
	original := d.Text()
	for _, tc := range []struct {
		id     promptID
		letter rune
	}{{"reload", 'r'}, {"discard", 'd'}, {"endings", 'w'}} {
		if tc.id == "discard" {
			a.beginBatch("close", "")
		} else {
			a.dialogState = dialogState{prompt: tc.id}
		}
		for _, mod := range []tcell.ModMask{tcell.ModCtrl, tcell.ModAlt, tcell.ModMeta} {
			a.key(tcell.NewEventKey(tcell.KeyRune, tc.letter, mod))
		}
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "drslw")
		a.inputEvent(tcell.NewEventPaste(false))
		if a.prompt != tc.id || a.current() != d || d.Text() != original || !d.dirty() {
			t.Fatal(tc.id, screenText(a))
		}
		if tc.id == "discard" {
			press(a, tcell.KeyBacktab)
		}
		press(a, tcell.KeyEnter)
		if a.prompt != "" || a.batch != nil || !d.dirty() || d.Text() != original {
			t.Fatal(tc.id, screenText(a))
		}
	}
}

func TestOpenFormMouseAndPaste(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.dialogState = dialogState{prompt: "open", picker: &picker{rows: []project.Item{{Path: "one.go"}, {Path: "two.go"}}, total: 2}}
	find := func(label string) (int, int) {
		for y, line := range strings.Split(screenText(a), "\n") {
			if i := strings.Index(line, label); i >= 0 {
				return widthOf(line[:i]), y
			}
		}
		t.Fatal(label, screenText(a))
		return 0, 0
	}
	x, y := find("[ Browse ]")
	click(a, x, y)
	if a.focus != 0 || a.results != nil {
		t.Fatal("disabled action accepted mouse")
	}
	press(a, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab)
	if !strings.Contains(screenText(a), "▶« Cancel »") {
		t.Fatal("Tab did not skip Browse", screenText(a))
	}
	press(a, tcell.KeyBacktab, tcell.KeyBacktab, tcell.KeyBacktab)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "böhn.go")
	a.inputEvent(tcell.NewEventPaste(false))
	if string(a.input) != "böhn.go" || a.results != nil || strings.Contains(screenText(a), "› one.go") {
		t.Fatal("ambiguous typed path", screenText(a))
	}
	x, y = find("two.go")
	click(a, x, y)
	if a.picker.index != 1 || !a.picker.useRow || a.focus != 1 {
		t.Fatal(screenText(a))
	}
	before := screenText(a)
	press(a, tcell.KeyCtrlP, "??")
	click(a, x, y)
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if before != screenText(a) {
		t.Fatal("nested help changed selection", screenText(a))
	}
}

func TestModalResizeRecovery(t *testing.T) {
	isolateState(t)
	t.Chdir(t.TempDir())
	for _, palette := range []palette{classicPalette(), limitedPalette()} {
		a := setup(t, 80, 25)
		a.palette = palette
		for _, id := range []promptID{promptNew, promptNewGraphics, promptSave, promptCopy, promptProject, promptOpenWorkspace, promptGoToLine, promptFind, promptReplace, promptFindFiles} {
			a.dialogState = dialogState{prompt: id}
			typeText(a, "draftcafé")
			press(a, tcell.KeyTab)
			before := screenText(a)
			for _, size := range [][2]int{{132, 43}, {40, 14}, {24, 8}, {80, 25}} {
				a.screen.SetSize(size[0], size[1])
				s := screenText(a)
				if size[0] < 40 {
					if !strings.Contains(s, "Resize to") {
						t.Fatal(s)
					}
					press(a, tcell.KeyEnter)
					continue
				}
				if !strings.Contains(s, "▶") || !strings.Contains(s, "Cancel") || !strings.Contains(s, "draftcafé") || string(a.input) != "draftcafé" {
					t.Fatal(id, s)
				}
			}
			if screenText(a) != before {
				t.Fatal(id, screenText(a))
			}
			press(a, tcell.KeyEsc)
		}
	}
}

type modalScreen struct {
	tcell.SimulationScreen
	changes int
}

func (s *modalScreen) Put(x, y int, glyph string, style tcell.Style) (string, int) {
	if prev, st, _ := s.Get(x, y); prev != glyph || st != style {
		s.changes++
	}
	return s.SimulationScreen.Put(x, y, glyph, style)
}

func TestRaisedBoxPaintsOnlyVisibleCells(t *testing.T) {
	isolateState(t)
	const x, y, width, height = 2, 2, 30, 10
	for _, size := range [][2]int{{40, 14}, {80, 25}} {
		w, h := size[0], size[1]
		a := setup(t, w, h)
		s := &modalScreen{SimulationScreen: a.screen.(tcell.SimulationScreen)}
		a.cells = s
		a.box(x, y, width, height, "", a.palette[dialogText], dialogFrame)
		// The shadow starts one row down. The compact desktop clips its bottom.
		want := width*height + shadowWidth(w)*(height-1)
		if y+height < h-2 {
			want += width
		}
		if s.changes != want {
			t.Errorf("%dx%d: %d cell changes for %d visible cells", w, h, s.changes, want)
		}
	}
}

func TestModalRedrawLeavesUnchangedCellsAlone(t *testing.T) {
	isolateState(t)
	s := &modalScreen{SimulationScreen: tcell.NewSimulationScreen("UTF-8")}
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(80, 25)
	a := create(s)
	defer a.shutdown()
	press(a, tcell.KeyCtrlF, "東京")
	before := screenText(a)
	s.changes = 0
	if screenText(a) != before || s.changes != 0 {
		t.Fatalf("unchanged dialog rewrote %d cells", s.changes)
	}
	press(a, tcell.KeyBackspace)
	if after := screenText(a); !strings.Contains(after, "東") || strings.Contains(after, "京") {
		t.Fatal(after)
	}
	press(a, tcell.KeyEsc)
	if after := screenText(a); strings.Contains(after, "東") {
		t.Fatal(after)
	}
}

func TestModalBufferLifetime(t *testing.T) {
	isolateState(t)
	a := setup(t, 147, 28)
	checkClosed := func() {
		t.Helper()
		a.draw()
		if a.modalCells != nil || a.cells != a.screen {
			t.Fatal("editor still holds the modal buffer")
		}
	}
	checkClosed()
	press(a, tcell.KeyCtrlF)
	a.draw()
	first := a.modalCells
	if first == nil {
		t.Fatal("Find has no buffer")
	}
	press(a, tcell.KeyCtrlP, "?")
	a.draw()
	if a.topic == nil || a.modalCells != first {
		t.Fatal("Help did not reuse the Find buffer")
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	a.draw()
	if a.topic != nil || a.modalCells != first {
		t.Fatal("closing Help lost the Find buffer")
	}
	press(a, tcell.KeyEsc)
	checkClosed()
	press(a, tcell.KeyCtrlJ, "1")
	a.draw()
	a.screen.SetSize(80, 25)
	a.draw()
	if a.modalCells == nil {
		t.Fatal("reopened dialog has no buffer")
	}
	if w, h := a.modalCells.Size(); w != 80 || h != 25 {
		t.Fatalf("resized modal buffer is %dx%d", w, h)
	}
	press(a, tcell.KeyEnter)
	checkClosed()
}

func TestModalVerticalSpacing(t *testing.T) {
	isolateState(t)
	a := setup(t, 115, 48)
	files := make([]project.Item, 78)
	a.dialogState = dialogState{prompt: promptQuick, picker: &picker{files: files, rows: files, total: len(files)}}
	check := func(name string) {
		t.Helper()
		w, h := a.screen.Size()
		x, top := modalPosition(t, a, "[■]")
		for y := top + 1; y < h; y++ {
			if ch, _, _ := a.screen.Get(x-2, y); ch == "╚" {
				above, below := top-1, h-y-2
				gap := 1
				if h >= 25 {
					gap = 3
					if _, style, _ := a.screen.Get(x, y+1); style != a.palette[dropShadow] {
						t.Errorf("%s at %dx%d: missing bottom shadow", name, w, h)
					}
				}
				if above < gap || below < above || below > above+1 {
					t.Errorf("%s at %dx%d: %d rows above, %d below", name, w, h, above, below)
				}
				return
			}
		}
		t.Fatalf("%s: missing bottom border\n%s", name, screenText(a))
	}
	for _, size := range [][2]int{{147, 28}, {115, 48}, {80, 25}, {40, 14}, {132, 43}} {
		a.screen.SetSize(size[0], size[1])
		check("Quick Open")
		press(a, tcell.KeyCtrlP, "??")
		check("Shortcuts")
		press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	}
	press(a, tcell.KeyEsc)
	for _, size := range [][2]int{{40, 14}, {60, 15}, {80, 25}, {80, 26}} {
		a.screen.SetSize(size[0], size[1])
		press(a, tcell.KeyCtrlF)
		check("Find")
		press(a, tcell.KeyEsc, tcell.KeyCtrlQ, "a")
		check("Replace")
		press(a, tcell.KeyEsc, tcell.KeyCtrlD)
		check("Bookmarks")
		press(a, tcell.KeyEsc, tcell.KeyCtrlP, "ha")
		check("About")
		press(a, tcell.KeyEsc)
	}
}

func TestPickerUsesAvailableRows(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	p := &picker{rows: make([]project.Item, 2), total: 2}
	a.dialogState = dialogState{prompt: "open", picker: p}
	if page := a.pickerForm().list.page; page < 2 || page > 10 {
		t.Fatalf("two files used %d rows", page)
	}
	p.rows = make([]project.Item, 60)
	p.total = len(p.rows)
	page := a.pickerForm().list.page
	press(a, tcell.KeyPgDn)
	if page <= 15 || p.index != page || a.focus != 0 {
		t.Fatal(page, p.index, a.focus)
	}
	a.prompt = "quick"
	p.files = p.rows
	p.rows = p.rows[:1]
	p.index, p.total = 0, 1
	if a.pickerForm().list.page != page {
		t.Fatal("filtering moved the query field")
	}
}

func clickModalText(t *testing.T, a *app, label string) {
	t.Helper()
	x, y := modalPosition(t, a, label)
	click(a, x, y)
}

func modalPosition(t *testing.T, a *app, label string) (int, int) {
	t.Helper()
	a.draw()
	w, h := a.screen.Size()
	for y := range h {
		var row strings.Builder
		for x := 0; x < w; {
			glyph, _, width := a.screen.Get(x, y)
			row.WriteString(glyph)
			x += max(1, width)
		}
		line := row.String()
		if i := strings.Index(line, label); i >= 0 {
			return widthOf(line[:i]), y
		}
	}
	t.Fatal(label, screenText(a))
	return 0, 0
}

func TestDecisionDefaultAndReturn(t *testing.T) {
	isolateState(t)
	for _, id := range []promptID{promptReload, promptEndings} {
		a := setup(t, 40, 14)
		a.dialogState = dialogState{prompt: id}
		press(a, tcell.KeyTab)
		if s := screenText(a); strings.Contains(s, "«Cancel»") || !strings.Contains(s, "▶«") {
			t.Error("wrong Enter indication", s)
		}
		before := screenText(a)
		typeText(a, "c")
		typeText(a, "rescue")
		press(a, tcell.KeyEsc)
		if screenText(a) != before {
			t.Error("lost decision", id)
		}
	}
}

func TestOpenPathAndListOwnership(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	dir := t.TempDir()
	first := openPath(t, a, fixture(t, dir, "first.go"))
	fixture(t, dir, "last.go")
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	typeText(a, "first.go")
	press(a, tcell.KeyTab, tcell.KeyEnd)
	if !strings.Contains(screenText(a), "› last.go") {
		t.Error("lost End")
	}
	clickModalText(t, a, "last.go")
	clickModalText(t, a, "Path   ")
	press(a, tcell.KeyEnter)
	if a.current() != first {
		t.Error("selected row overrode path")
	}
	a.dialogState = dialogState{prompt: "open", picker: &picker{root: dir}}
	typeText(a, "first.go")
	press(a, tcell.KeyDown, tcell.KeyEnter)
	if a.prompt != "" || a.current() != first {
		t.Error("Down blocked path in empty folder")
	}
}

func TestHistoryDropdown(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		a.queries = []string{"one", "two", "three", "four", "five", "six", "東京"}
		a.replacements = []string{"", "replacement"}
		press(a, tcell.KeyCtrlQ, "a")
		typeText(a, "draft")
		press(a, tcell.KeyLeft, tcell.KeyDown, tcell.KeyEnd)
		if s := screenText(a); !strings.Contains(s, "› 東京") || !strings.Contains(s, "7 / 7") || strings.Contains(s, "«") {
			t.Fatal(s)
		}
		press(a, tcell.KeyCtrlP, "?", tcell.KeyEsc)
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "xxx")
		a.inputEvent(tcell.NewEventPaste(false))
		press(a, tcell.KeyEsc)
		if a.history != nil || string(a.input) != "draft" || a.caret != 4 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyDown)
		clickModalText(t, a, "three")
		press(a, tcell.KeyEnter)
		if a.history != nil || string(a.input) != "three" || a.caret != 5 || a.focus != 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyTab)
		typeText(a, "prior")
		press(a, tcell.KeyDown)
		if !strings.Contains(screenText(a), "› Delete") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEnter)
		if a.focus != 1 || len(a.newText.input) != 0 || a.prompt != "replace" {
			t.Fatal(screenText(a))
		}
	}
}

func TestListMouseAndDisabledHints(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: t.TempDir(), rows: make([]project.Item, 80), total: 80}
	a.dialogState = dialogState{prompt: "open", picker: p}
	if strings.Contains(footerText(a), "Ctrl+B Browse") {
		t.Fatal("unavailable hint")
	}
	typeText(a, "typed")
	press(a, tcell.KeyTab)
	clickHint(t, a, "Ctrl+U Clear")
	if len(a.input) != 0 {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "▼")
	if p.index != 1 || !strings.Contains(screenText(a), "▀▀") {
		t.Fatal(screenText(a))
	}
	for y, row := range strings.Split(screenText(a), "\n") {
		if i := strings.Index(row, "█ ║"); i >= 0 {
			x := widthOf(row[:i])
			mouse(a, x, y, tcell.Button1)
			mouse(a, x, y+13, tcell.Button1)
			mouse(a, x, y+13, tcell.ButtonNone)
			if p.index != 79 {
				t.Fatal(screenText(a))
			}
			mouse(a, x-2, y, tcell.WheelUp)
			if p.index != 78 {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "?")
			mouse(a, x-2, y, tcell.WheelUp)
			if p.index != 78 {
				t.Fatal("wheel leaked through help")
			}
			press(a, tcell.KeyEsc)
			break
		}
	}
	if p.index != 78 {
		t.Fatal("thumb missing")
	}
	clickModalText(t, a, "[../]")
	if a.results == nil {
		t.Fatal("parent control inactive")
	}
	press(a, tcell.KeyEsc)
	a.dialogState = dialogState{prompt: "findFiles"}
	press(a, tcell.KeyCtrlQ, "z")
	if a.problem != "" || strings.Contains(footerText(a), "F5 Previous") {
		t.Fatal(screenText(a))
	}
	a.dialogState = dialogState{prompt: "scanning", scanned: 123}
	if strings.Contains(footerText(a), "Tab Next") || !strings.Contains(screenText(a), "123 files scanned") {
		t.Fatal(screenText(a))
	}
}

func TestModalOverflowAndShadows(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "fa")
	value := strings.Repeat("東京", 30) + ".go"
	typeText(a, value)
	clickModalText(t, a, "‹")
	if a.caret != 0 {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "›")
	if a.caret != len([]rune(value)) {
		t.Fatal(screenText(a))
	}
	before := screenText(a)
	clickModalText(t, a, "▀▀")
	if screenText(a) != before {
		t.Fatal("shadow activated button")
	}
	press(a, tcell.KeyCtrlP, "??")
	if s := screenText(a); !strings.Contains(s, "Enter Save") || !strings.Contains(s, "Ctrl+C") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEnd)
	if s := screenText(a); !strings.Contains(s, "Undo/Redo") || !strings.Contains(s, "or exiting clears all marks.") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if a.topic != nil || a.focus != 0 || string(a.input) != value || a.caret != len([]rune(value)) || !strings.Contains(screenText(a), "‹") {
		t.Fatal("nested help lost field position")
	}
}

package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestRetiredKeys(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	for _, dialog := range []bool{false, true} {
		if dialog {
			press(a, tcell.KeyCtrlF, "draft")
		}
		before := screenText(a)
		for key := tcell.KeyF1; key <= tcell.KeyF64; key++ {
			for _, mod := range []tcell.ModMask{0, tcell.ModCtrl, tcell.ModShift, tcell.ModAlt} {
				event := tcell.NewEventKey(key, 0, mod)
				if a.shortcut(event) != "" {
					t.Fatal(event)
				}
				a.key(event)
			}
		}
		for _, r := range "abcdefghijklmnopqrstuvwxyz" {
			a.key(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModAlt))
		}
		for _, arrow := range []tcell.Key{tcell.KeyLeft, tcell.KeyRight} {
			for _, extra := range []tcell.ModMask{0, tcell.ModCtrl, tcell.ModShift, tcell.ModShift | tcell.ModCtrl} {
				a.key(tcell.NewEventKey(arrow, 0, tcell.ModAlt|extra))
			}
		}
		if screenText(a) != before || a.exiting || a.job != nil {
			t.Fatal(screenText(a))
		}
	}
}

func TestLocalNavigation(t *testing.T) {
	isolateState(t)
	for prompt, letters := range map[promptID]string{promptFind: "todsr", promptReplace: "tnodsr", promptOpen: "pf", promptQuick: "fp", promptWindowSelector: "fw", promptFindFiles: "to"} {
		a := setup(t, 80, 25)
		a.dialogState = dialogState{prompt: prompt, picker: &picker{root: "/repo"}}
		if prompt != "quick" && prompt != "open" {
			a.picker = nil
		}
		a.input = []rune("é?")
		a.caret = 1
		for i, r := range letters {
			press(a, tcell.KeyCtrlP, "??", tcell.KeyEsc, tcell.KeyEsc)
			a.screen.SetSize(40, 14)
			if !a.localNav || !strings.Contains(footerText(a), "? Help") {
				t.Fatal(prompt, screenText(a))
			}
			press(a, string(r))
			if a.focus != i || a.prompt != prompt || a.localNav || a.caret != 1 || string(a.input) != "é?" || a.searchOptions != (search{}) {
				t.Fatal(prompt, i, screenText(a))
			}
			press(a, tcell.KeyCtrlP, "!", tcell.KeyCtrlP, tcell.KeyEsc, tcell.KeyCtrlP, tcell.KeyCtrlP)
			if a.focus != i || a.localNav || a.menu >= 0 {
				t.Fatal(prompt, i)
			}
		}
	}
}

func TestPendingHelpAndAliases(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlQ, "?", tcell.KeyEsc, "f", "?ß©")
	if a.prompt != "find" || string(a.input) != "?ß©" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "o?")
	a.inputEvent(tcell.NewEventPaste(false))
	if a.localNav || string(a.input) != "?ß©o?" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, tcell.KeyTab)
	if a.prompt != "findFiles" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	for _, key := range []tcell.Key{tcell.KeyEsc, tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyCtrlQ} {
		press(a, tcell.KeyCtrlQ, key)
		if a.prompt != "" || a.prefix.first != 0 || a.exiting || a.current().dirty() {
			t.Fatal(key)
		}
	}
}

func TestRepeatWordsAndWindows(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	requireHint(t, a, "second file")
	first := a.current()
	d := newDocument("two", "π_2 東京 last\nabc")
	a.add(d)
	shift := func(k tcell.Key) { a.key(tcell.NewEventKey(k, 0, tcell.ModShift)) }
	press(a, tcell.KeyCtrlQ, tcell.KeyRight)
	shift(tcell.KeyRight)
	if d.Selection() != " 東京" {
		t.Fatal(d.Selection())
	}
	shift(tcell.KeyLeft)
	shift(tcell.KeyLeft)
	if d.Selection() != "π_2" {
		t.Fatal(d.Selection())
	}
	press(a, tcell.KeyEsc)
	if !d.Selected() || a.prefix.repeat != single {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyRight, tcell.KeyHome, tcell.KeyCtrlQ, tcell.KeyRight, tcell.KeyDown)
	if d.Row() != 1 || a.prefix.repeat != single {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	if a.current() != first {
		t.Fatal("wrap")
	}
	a.screen.SetSize(80, 25)
	requireHint(t, a, "Windows")
	press(a, tcell.KeyUp, tcell.KeyLeft)
	if a.current() != d || d.Col() != 2 || a.prefix.repeat != single {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyLeft)
	a.inputEvent(tcell.NewEventFocus(false))
	press(a, tcell.KeyRight)
	if d.Col() != 1 {
		t.Fatal(d.Col())
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyRight)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "i?")
	a.inputEvent(tcell.NewEventPaste(false))
	if a.prefix.repeat != single || d.Line(1) != "abci?" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyHome, tcell.KeyCtrlK, tcell.KeyRight, tcell.KeyRight)
	if d.Line(1) != "" || d.Line(0) != "π_2 東京 last" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if d.Line(1) != "abc" {
		t.Fatal(d.Text())
	}
}

func TestRepeatSearchOwnership(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	first := newDocument("one", "α Α\nabc")
	second := newDocument("two", "")
	second.Insert("α")
	a.add(first)
	a.add(second)
	a.lastFind = search{query: "α", all: true, fold: true, whole: true}
	press(a, tcell.KeyCtrlQ, ".", tcell.KeyDown)
	if a.current() != first || first.Col() != 2 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyUp, tcell.KeyUp)
	if a.current() != second || second.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyDown, tcell.KeyRight)
	if a.current() != first || first.Col() != 1 || a.prefix.repeat != single {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlL, tcell.KeyDown)
	if first.Row() != 1 {
		t.Fatal("Ctrl+L repeated")
	}
	for _, r := range ".,?" {
		press(a, tcell.KeyCtrlQ, ",", string(r))
		if !strings.Contains(first.Text()+second.Text(), string(r)) || a.prefix.repeat != single {
			t.Fatal(r)
		}
		press(a, tcell.KeyCtrlZ)
	}
	a.lastFind = search{query: "missing"}
	press(a, tcell.KeyCtrlQ, ".")
	requireHint(t, a, "cannot find")
	if a.prefix.repeat != single {
		t.Fatal("failed search repeated")
	}
	a.raise(second)
	a.lastFind = search{query: "α"}
	press(a, tcell.KeyCtrlQ, ".", tcell.KeyDown, tcell.KeyUp)
	if second.Col() != 0 || a.prefix.repeat != matches {
		t.Fatal(screenText(a))
	}
	a.lastFind.selection = &searchSelection{doc: first}
	press(a, tcell.KeyDown)
	requireHint(t, a, "selection changed")
}

func TestBoundariesAndDigitRoutes(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("text", strings.Repeat("\t東京\n", 42)+"x")
	a.add(d)
	d.Move(30, 2)
	d.top = 26
	press(a, tcell.KeyCtrlQ, "e")
	if d.Row() != 26 || d.Col() != 2 {
		t.Fatal(d.Row(), d.Col())
	}
	press(a, tcell.KeyCtrlQ, "x")
	if d.Row() != 26+a.pageSize() {
		t.Fatal(d.Row())
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyCtrlC)
	if d.Row() != 42 || d.Col() != 1 || a.clip.writing != nil {
		t.Fatal(d.Row())
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyCtrlR, tcell.KeyCtrlQ, "d")
	if a.job != nil || d.Row() != 0 || d.Col() != 3 {
		t.Fatal(screenText(a))
	}
	for i, r := range "0123456789" {
		d.Move(i, 1)
		press(a, tcell.KeyCtrlK, string(r), tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlQ, string(r))
		if a.current() != d || d.Row() != i {
			t.Fatal(i, screenText(a))
		}
	}
	press(a, tcell.KeyCtrlK, "0")
	if !a.bookmarkConfirm {
		t.Fatal("move lacked confirmation")
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	checkSlot(t, a, 0, d, 1)
}

func TestStepOwnershipBurst(t *testing.T) {
	isolateState(t)
	for _, r := range "iIoO" {
		a := setup(t, 40, 14)
		j := simulatedJob(t, a)
		a.paused = &debug.Stop{}
		press(a, tcell.KeyCtrlK, "i", tcell.KeyCtrlQ, "o", tcell.KeyCtrlP, "?io", tcell.KeyEsc)
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "io")
		a.inputEvent(tcell.NewEventPaste(false))
		if len(j.commands) != 0 {
			t.Fatal("step escaped owner")
		}
		press(a, string(r), "ioIO")
		want := debug.StepInto
		if r == 'o' || r == 'O' {
			want = debug.StepOver
		}
		if len(j.commands) != 1 || <-j.commands != want {
			t.Fatal(r)
		}
		press(a, tcell.KeyCtrlQ, "u", "io")
		if string(j.line.input) != "io" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		a.paused = &debug.Stop{}
		if len(j.commands) != 0 {
			t.Fatal("queued step")
		}
		press(a, "o")
		if len(j.commands) != 1 || <-j.commands != debug.StepOver {
			t.Fatal("fresh step")
		}
	}
}

func TestHelpIndex(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyDown, tcell.KeyTab, tcell.KeyDown, tcell.KeyDown, tcell.KeyDown)
	if !strings.Contains(screenText(a), "› Ctrl+Q") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	for _, w := range []int{40, 60, 80, 132, 40} {
		a.screen.SetSize(w, 14)
		if !strings.Contains(screenText(a), "Previous Word") {
			t.Fatal(screenText(a))
		}
		for _, row := range a.helpRows(w) {
			if widthOf(row) > overlayWidth(w)-4 {
				t.Fatal(w, row)
			}
		}
	}
	press(a, tcell.KeyEsc)
	if a.view != "Help" || a.scroll != 1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlF, "draft", tcell.KeyCtrlP, "??", tcell.KeyTab, tcell.KeyEnd, tcell.KeyEnter)
	if !strings.Contains(screenText(a), "Bookmarks in editable source") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if a.prompt != "find" || string(a.input) != "draft" || a.localNav || a.topic != nil {
		t.Fatal(screenText(a))
	}
}

func TestReservedStrokesAndSingleEdits(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("words", "one two three")
	a.add(d)
	press(a, tcell.KeyCtrlA)
	for first, letters := range map[tcell.Key]string{tcell.KeyCtrlK: "bkhcvyg", tcell.KeyCtrlQ: "bk"} {
		for _, r := range letters {
			press(a, first, string(r))
			requireHint(t, a, "Unknown")
			if d.Selection() != d.Text() || d.dirty() || a.clip.writing != nil || a.clip.reading != nil || a.prefix.first != 0 {
				t.Fatal(first, r, screenText(a))
			}
		}
	}
	press(a, tcell.KeyCtrlQ, "s", tcell.KeyCtrlK, tcell.KeyRight, tcell.KeyRight)
	if d.Text() != " two three" || d.Col() != 1 || a.prefix.repeat != single {
		t.Fatal(d.Text(), d.Col())
	}
	press(a, tcell.KeyCtrlQ, "d", tcell.KeyCtrlK, tcell.KeyLeft, tcell.KeyLeft)
	if d.Text() != " two " || d.Col() != 4 {
		t.Fatal(d.Text(), d.Col())
	}
	press(a, tcell.KeyCtrlZ)
	if d.Text() != " two three" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if d.Text() != "one two three" || d.dirty() {
		t.Fatal(d.Text())
	}
}

func TestFooterOwnership(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlF, "draft", tcell.KeyCtrlP)
	clickHint(t, a, "? Help")
	requireHint(t, a, "? Shortcuts")
	press(a, tcell.KeyEsc)
	clickHint(t, a, "Esc")
	if a.localNav || a.prompt != "find" || string(a.input) != "draft" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, tcell.KeyRight)
	requireHint(t, a, "Words")
	click(a, 39, 13)
	if a.prefix.repeat != single {
		t.Fatal("empty footer retained repeat")
	}
	simulatedJob(t, a)
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyTab)
	requireHint(t, a, "Ctrl+C Stop")
	clickHint(t, a, "Ctrl+C Stop")
	if !a.job.stopping {
		t.Fatal("help index intercepted Stop")
	}
}

func TestHelpAlternatives(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for _, width := range []int{40, 47, 64, 65, 79, 80, 132} {
		rows := strings.Join(a.helpRows(width), "\n")
		for _, s := range sequences {
			if !strings.Contains(rows, s.name()) {
				t.Errorf("missing %s at width %d", s.name(), width)
			}
		}
	}
}

func TestRetiredKeysRespectHelpOwner(t *testing.T) {
	isolateState(t)
	for _, event := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyF1, 0, 0),
		tcell.NewEventKey(tcell.KeyF10, 0, tcell.ModCtrl),
		tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt),
	} {
		a := setupWithProgram(t, 80, 25)
		d := a.current()
		before := d.Text()
		press(a, tcell.KeyCtrlA, tcell.KeyCtrlQ, "?")
		a.key(event)
		press(a, tcell.KeyEsc, "f")
		if a.prompt != "find" || d.Text() != before || d.Selection() != before {
			t.Errorf("%s lost pending Find or changed the selection: %q", event.Name(), d.Text())
		}

		a = setup(t, 40, 14)
		press(a, tcell.KeyCtrlF, "draft", tcell.KeyCtrlP, "??")
		a.key(event)
		press(a, tcell.KeyEsc, tcell.KeyEsc, "o")
		if a.focus != 1 || string(a.input) != "draft" || a.localNav {
			t.Errorf("%s lost Options destination: %s", event.Name(), screenText(a))
		}
	}
}

func TestWordRepeatMouseTargets(t *testing.T) {
	isolateState(t)
	for _, w := range []int{40, 80} {
		a := setupWithProgram(t, w, 14)
		press(a, tcell.KeyCtrlQ)
		a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
		clickHint(t, a, "Shift Select")
		if a.current().Selection() != "package" || a.prefix.repeat != single {
			t.Fatal("passive hint changed the selection or retained repetition", screenText(a))
		}
		press(a, tcell.KeyHome, tcell.KeyCtrlQ, tcell.KeyRight)
		clickHint(t, a, "←")
		if a.current().Col() != 0 {
			t.Fatal("left arrow did not reverse")
		}
		clickHint(t, a, "→")
		if a.current().Col() != 7 || a.prefix.repeat != words {
			t.Fatal("right arrow did not repeat")
		}
	}
}

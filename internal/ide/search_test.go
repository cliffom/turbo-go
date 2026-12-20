package ide

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// Start in Text to find and return there after choosing a scope.
func chooseScope(a *app, letter string) {
	stops := 3
	if a.prompt == "replace" {
		stops++
	}
	for range stops {
		press(a, tcell.KeyTab)
	}
	typeText(a, letter)
	for range stops {
		press(a, tcell.KeyBacktab)
	}
}

func TestSearchChangeCounts(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one, two := newDocument("one", ""), newDocument("two", "")
	a.add(one)
	a.add(two)
	one.Insert("count Count item_count counter")
	two.Insert("COUNT")
	replace := func() {
		press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "ow", tcell.KeyCtrlP, "t")
		chooseScope(a, "a")
		typeText(a, "count")
		press(a, tcell.KeyTab)
		typeText(a, "count")
		changeAllFromNewText(a)
	}
	replace()
	if !strings.Contains(screenText(a), "2 replacements in 2 files") {
		t.Fatal(screenText(a))
	}
	two.Insert("!")
	press(a, tcell.KeyEnter)
	if one.Text() != "count Count item_count counter" || two.Text() != "COUNT!" {
		t.Fatal("applied stale preview")
	}
	replace()
	press(a, tcell.KeyEnter)
	if one.Text() != "count count item_count counter" || two.Text() != "count!" {
		t.Fatal(one.Text(), two.Text())
	}
	one.Undo()
	two.Undo()
	if one.Text() != "count Count item_count counter" || two.Text() != "COUNT!" {
		t.Fatal("wrong history")
	}
}

func TestSearchSelection(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("sel", "x x\nx x")
	a.add(d)
	d.Move(1, 1)
	anchor := d.Anchor()
	d.Move(0, 2)
	d.SelectFrom(anchor)
	origin := a.bookmark()
	press(a, tcell.KeyCtrlF, tcell.KeyCtrlP, "db", tcell.KeyCtrlP, "t")
	chooseScope(a, "s")
	typeText(a, "x")
	press(a, tcell.KeyEsc)
	if a.bookmark() != origin {
		t.Fatal("cancel moved selection")
	}
	press(a, tcell.KeyCtrlQ, "a")
	chooseScope(a, "s")
	typeText(a, "x")
	press(a, tcell.KeyTab)
	typeText(a, "xx")
	changeAllFromNewText(a)
	if d.Text() != "x xx\nxx x" || a.lastFind.selection.end.Col != 2 {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlL)
	if d.Row() != 0 || d.Col() != 3 {
		t.Fatal(d.Row(), d.Col())
	}
	press(a, tcell.KeyCtrlQ, ",", tcell.KeyCtrlQ, ",")
	if d.Row() != 1 || d.Col() != 1 {
		t.Fatal("reverse wrap", d.Row(), d.Col())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlL)
	if d.Text() != "x x\nx x" || !strings.Contains(a.status, "selection changed") {
		t.Fatal(d.Text(), a.status)
	}
}

func TestSearchReverse(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one, two, three := newDocument("one", "q"), newDocument("two", ""), newDocument("three", " q")
	two.Insert("Q \tq")
	a.add(one)
	a.add(two)
	a.add(three)
	press(a, tcell.KeyCtrlF, tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "ow", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "db", tcell.KeyCtrlP, "t")
	chooseScope(a, "a")
	typeText(a, "q")
	press(a, tcell.KeyEnter)
	if a.current() != two || two.Col() != 3 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "p")
	if a.current() != two || two.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, ",")
	if a.current() != one {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlL)
	if a.current() != two {
		t.Fatal(screenText(a))
	}
}

func TestSearchHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("history.go", "K K")
	d.Move(0, 1)
	a.add(d)
	press(a, tcell.KeyCtrlF, tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t")
	chooseScope(a, "a")
	typeText(a, "k")
	press(a, tcell.KeyEnter, tcell.KeyCtrlQ, "a")
	if !a.searchOptions.fold || a.searchOptions.all {
		t.Fatal(screenText(a))
	}
	typeText(a, "draft")
	press(a, tcell.KeyLeft, tcell.KeyUp, tcell.KeyCtrlP, "?", tcell.KeyEsc, tcell.KeyEsc)
	if string(a.input) != "k" || a.prompt != "replace" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if string(a.input) != "draft" || a.caret != 4 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyUp, tcell.KeyTab, tcell.KeyEnter)
	if len(a.queries) != 1 || d.Text() != "K " || len(a.replacements) != 1 || a.replacements[0] != "" {
		t.Fatal(d.Text(), a.searchSession)
	}
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyUp, tcell.KeyTab)
	typeText(a, "東京")
	press(a, tcell.KeyUp)
	if len(a.newText.input) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlR)
	if string(a.newText.input) != "東京" || a.searchOptions.fold {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	a.switching, a.switchCanceled = true, true
	if err := a.applyStartup(startup{}); err != nil || !a.defaults.fold || len(a.queries) != 1 {
		t.Fatal("cancelled switch lost history")
	}
	a.switching, a.switchCanceled = true, false
	if err := a.applyStartup(startup{}); err != nil || a.defaults.fold || len(a.queries)+len(a.replacements) > 0 || a.lastFind.query != "" {
		t.Fatal("history crossed workspaces")
	}
	var list []string
	for _, r := range "abcdefghijklmnopqrstuvwxyz東京" {
		list = rememberText(list, string(r))
	}
	if len(list) != 20 || list[0] != "京" || list[19] != "i" {
		t.Fatal(list)
	}
}

func TestReviewReplace(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		first, second := newDocument("a.go", ""), newDocument("b.go", "")
		a.add(first)
		a.add(second)
		first.Insert("q q q")
		second.Insert("q q")
		a.raise(first)
		first.Move(0, 1)
		anchor := first.Anchor()
		first.Move(0, 0)
		first.SelectFrom(anchor)
		start := a.bookmark()
		begin := func() {
			press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
			chooseScope(a, "a")
			typeText(a, "q")
			press(a, tcell.KeyTab)
			typeText(a, "qq")
			press(a, tcell.KeyEnter)
			if !strings.Contains(screenText(a), "5 pending") {
				t.Fatal(screenText(a))
			}
		}
		begin()
		press(a, tcell.KeyCtrlP, "?", tcell.KeyEsc, tcell.KeyEsc)
		if a.bookmark() != start || a.review != nil {
			t.Fatal(screenText(a))
		}
		begin()
		typeText(a, "rs")
		if first.Text() != "qq q q" || first.Col() != 5 {
			t.Fatal(screenText(a))
		}
		typeText(a, "a")
		if !strings.Contains(screenText(a), "3 replacements in 2 files") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEnter)
		if first.Text() != "qq q qq" || second.Text() != "qq qq" || !strings.Contains(a.status, "4 replaced • 1 skipped") {
			t.Fatal(first.Text(), second.Text(), a.status)
		}
		first.Undo()
		second.Undo()
		if first.Text() != "qq q q" || second.Text() != "q q" {
			t.Fatal("remaining not grouped")
		}
		first.Undo()
		begin()
		typeText(a, "r")
		press(a, tcell.KeyEsc)
		if first.Text() != "qq q q" || !strings.Contains(a.status, "4 pending") {
			t.Fatal(first.Text(), a.status)
		}
		first.Undo()
		begin()
		first.Insert("changed")
		typeText(a, "r")
		if a.review != nil || !strings.Contains(a.status, "Source changed") || !strings.Contains(first.Text(), "changed") {
			t.Fatal(screenText(a))
		}
	}
}

func TestReviewBackwardDelete(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("a", "x1x2x3")
	a.add(d)
	d.Move(0, 2)
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "db", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
	typeText(a, "x")
	press(a, tcell.KeyTab, tcell.KeyEnter)
	typeText(a, "rsr")
	if d.Text() != "x123" || a.review != nil {
		t.Fatal(d.Text(), screenText(a))
	}
}

func TestSearchBoundariesAndMouse(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("a", "xcount count")
	a.add(d)
	d.Move(0, 1)
	anchor := d.Anchor()
	d.Move(0, 11)
	d.SelectFrom(anchor)
	origin := a.bookmark()
	press(a, tcell.KeyCtrlF)
	chooseScope(a, "s")
	typeText(a, "count")
	click(a, 16, 10)
	press(a, tcell.KeyEnter)
	if a.problem == "" || a.bookmark() != origin || !a.searchOptions.whole {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?")
	click(a, 16, 10)
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if a.bookmark() != origin || a.defaults.whole || len(a.queries) > 0 {
		t.Fatal("cancel committed changes")
	}
	d.Move(0, 12)
	d.SelectFrom(anchor)
	press(a, tcell.KeyCtrlF, tcell.KeyCtrlP, "ow", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "db", tcell.KeyCtrlP, "t")
	chooseScope(a, "s")
	typeText(a, "count")
	press(a, tcell.KeyEnter, tcell.KeyCtrlL, tcell.KeyCtrlQ, ",")
	if d.Col() != 7 || d.Selected() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlW)
	if a.lastFind.selection != nil {
		t.Fatal("history retained a closed buffer")
	}
}

func TestSearchSessionPrivacy(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("sample", "privateQuery")
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a")
	typeText(a, "privateQuery")
	press(a, tcell.KeyTab)
	typeText(a, "privateReplacement")
	press(a, tcell.KeyEnter)
	if len(a.queries) != 1 || len(a.replacements) != 1 {
		t.Fatal("expected remembered text")
	}
	data, err := json.Marshal(a.snapshot())
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal(string(data), err)
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlQ)
	typeText(a, "q")
	if !a.exiting || len(a.queries)+len(a.replacements) > 0 || a.lastFind.query != "" {
		t.Fatal("exit retained history")
	}
}

func TestReviewPlacement(t *testing.T) {
	isolateState(t)
	a := setup(t, 147, 28)
	d := newDocument("main.go", strings.Repeat("// line\n", 7)+"Hello\n"+strings.Repeat("// line\n", 6)+"Hello\n"+strings.Repeat("// tail\n", 15))
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
	typeText(a, "Hello")
	press(a, tcell.KeyTab)
	typeText(a, "answer")
	press(a, tcell.KeyEnter)
	check := func(w, h, top int) {
		t.Helper()
		a.screen.(tcell.SimulationScreen).SetSize(w, h)
		rows := strings.Split(screenText(a), "\n")
		if !strings.Contains(rows[top], " Confirm Replacement ") || !strings.Contains(rows[top+2], "[Hello]") ||
			!strings.Contains(rows[h-1], "R Replace") {
			t.Fatalf("%dx%d: expected confirmation at row %d\n%s", w, h, top, strings.Join(rows, "\n"))
		}
		if h >= 25 && !strings.Contains(rows[d.Row()-d.top+2], "Hello") {
			t.Fatalf("dialog or shadow covered the match: %q", rows[d.Row()-d.top+2])
		}
	}
	check(147, 28, 10)
	check(132, 43, 17)
	check(80, 25, 10) // Move below line 8.
	check(40, 14, 3)  // Only the inline excerpt fits.
	check(80, 25, 10)
	typeText(a, "s")
	check(80, 25, 6) // Keep both button and frame shadows above line 15.
	d.top = 3
	check(80, 25, 4) // Only the frame shadow fits above visible line 12.
	d.top = 4
	check(80, 25, 13) // Likewise below visible line 11.
	d.top = 7
	check(80, 25, 10) // The same line now appears near the top.
	press(a, tcell.KeyEsc)
	if a.current() != d || d.Row() != 0 || d.top != 0 || d.dirty() {
		t.Fatal("review moved the original view")
	}
}

func changeAllFromNewText(a *app) {
	press(a, tcell.KeyTab)
	typeText(a, "l")
}

func TestReplacementOverlap(t *testing.T) {
	for _, tc := range []struct {
		name, source, with, want string
		col                      int
		options                  []any
		review                   bool
	}{
		{"cursor", "aaa", "x", "ax", 1, []any{tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t"}, true},
		{"wrap", "aaaaa", "x", "axx", 1, []any{tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t"}, true},
		{"backward", "aaaaa", "x", "axx", 5, []any{tcell.KeyCtrlP, "db", tcell.KeyCtrlP, "t"}, false},
		{"unchanged", "aaA", "aa", "aaa", 0, []any{tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			d := newDocument("a", tc.source)
			a.add(d)
			d.Move(0, tc.col)
			press(a, tcell.KeyCtrlQ, "a")
			press(a, tc.options...)
			typeText(a, "aa")
			press(a, tcell.KeyTab)
			typeText(a, tc.with)
			if tc.review {
				press(a, tcell.KeyEnter)
				if a.review == nil || d.Col() != tc.col {
					t.Fatal(screenText(a))
				}
				typeText(a, "a")
			} else {
				changeAllFromNewText(a)
			}
			if d.Text() != tc.want || a.prompt != "" {
				t.Fatal(d.Text(), screenText(a))
			}
			d.Undo()
			if d.Text() != tc.source {
				t.Fatal(d.Text())
			}
		})
	}
}

func TestCancelSearchResize(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	d := newDocument("a", strings.Repeat(strings.Repeat("z", 160)+"\n", 100))
	a.add(d)
	d.Move(36, 110)
	anchor := d.Anchor()
	d.Move(32, 100)
	d.SelectFrom(anchor)
	d.top, d.left = 5, 2
	a.draw()
	origin := a.bookmark()
	press(a, tcell.KeyCtrlQ, "a")
	chooseScope(a, "a")
	typeText(a, "zzzz")
	press(a, tcell.KeyTab)
	changeAllFromNewText(a)
	typeText(a, "al")
	if a.prompt != "confirmReplace" || d.dirty() {
		t.Fatal(screenText(a))
	}
	checkDialogUnderline(t, a, "Apply", -1)
	screen := a.screen.(tcell.SimulationScreen)
	screen.SetSize(40, 14)
	a.draw()
	screen.SetSize(132, 43)
	press(a, tcell.KeyEsc)
	a.draw()
	if got := a.bookmark(); got != origin {
		t.Fatalf("after cancel %+v, want %+v", got, origin)
	}
}

func TestCompactSearch(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.add(newDocument("a", "hello"))
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
	if s := screenText(a); !strings.Contains(s, "[x] Case") || !strings.Contains(s, "[ ] Words") || !strings.Contains(s, "[x] Prompt") {
		t.Fatal(s)
	}
	typeText(a, "hello")
	press(a, tcell.KeyTab, tcell.KeyEnter)
	if s := screenText(a); !strings.Contains(s, "1 left") || !strings.Contains(s, "Esc Cancel") {
		t.Fatal(s)
	}
}

func TestCancelReviewRestoresHighlight(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("a", "first second")
	a.add(d)
	press(a, tcell.KeyCtrlF)
	typeText(a, "first")
	press(a, tcell.KeyEnter, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
	typeText(a, "second")
	press(a, tcell.KeyTab, tcell.KeyEnter)
	if d.Col() != 6 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if start, end, selected := d.Highlight(0); start != 0 || end != 5 || selected {
		t.Fatal(start, end, selected)
	}
}

func TestSearchFormFocus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.palette = limitedPalette()
	press(a, tcell.KeyCtrlQ, "a")
	for _, key := range []tcell.Key{tcell.KeyTab, tcell.KeyBacktab} {
		stops := []string{"▶ Text to find", "▶ New text", "▶ [x] Case sensitive", "▶ (•) Forward", "▶ (•) Current file", "▶ (•) From cursor", "▶« OK »", "▶« Change All »", "▶« Cancel »", "▶« Help »"}
		for i := range stops {
			want := i
			if key == tcell.KeyBacktab {
				want = (len(stops) - i) % len(stops)
			}
			if screen := screenText(a); !strings.Contains(screen, stops[want]) || strings.Count(screen, "▶") != 1 || a.searchOptions != (search{}) || a.promptEach {
				t.Fatalf("want %q\n%s", stops[want], screen)
			}
			_, _, visible := a.screen.(tcell.SimulationScreen).GetCursor()
			if visible != (want < 2) {
				t.Fatal("wrong cursor visibility", want)
			}
			press(a, key)
		}
	}
	press(a, tcell.KeyTab, tcell.KeyTab, tcell.KeyDown)
	if a.searchOptions.whole {
		t.Fatal("moving changed checkbox")
	}
	typeText(a, " ")
	press(a, tcell.KeyTab, tcell.KeyLeft, tcell.KeyTab, tcell.KeyDown)
	if !a.searchOptions.whole || !a.searchOptions.backward || !a.searchOptions.all || strings.Contains(screenText(a), "Select text before opening") {
		t.Fatal(screenText(a))
	}
	typeText(a, "s")
	if !a.searchOptions.all {
		t.Fatal("disabled scope accepted")
	}
	press(a, tcell.KeyTab)
	typeText(a, "e")
	if !a.searchOptions.entire || !a.searchOptions.all {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	if a.searchOptions != (search{}) {
		t.Fatal(screenText(a))
	}
}

func TestSearchFormDraft(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlQ, "a")
	for range 2 {
		typeText(a, "cwpfbsaeoglnh")
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "東京 lpgh")
		a.inputEvent(tcell.NewEventPaste(false))
		press(a, tcell.KeyLeft, tcell.KeyTab)
	}
	typeText(a, "p")
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "lnoc")
	a.inputEvent(tcell.NewEventPaste(false))
	typeText(a, "h")
	if a.topic == nil || !strings.Contains(screenText(a), "Shift+Tab") {
		t.Fatal(screenText(a))
	}
	typeText(a, "l")
	press(a, tcell.KeyEsc)
	screen := a.screen.(tcell.SimulationScreen)
	for _, size := range [][2]int{{40, 14}, {30, 10}, {132, 43}, {80, 25}} {
		screen.SetSize(size[0], size[1])
		a.draw()
	}
	const value = "cwpfbsaeoglnh東京 lpgh"
	if string(a.input) != value || string(a.newText.input) != value || a.caret != len([]rune(value))-1 || a.newText.caret != a.caret || !strings.Contains(screenText(a), "▶ [x] Prompt on replace") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.prompt != "" || len(a.queries) != 0 || a.defaults != (search{}) || a.current().dirty() {
		t.Fatal("cancel leaked changes")
	}
}

func TestSearchFormKeyboard(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("sample", "count COUNT counter")
	a.add(d)
	press(a, tcell.KeyCtrlF)
	typeText(a, "count")
	press(a, tcell.KeyTab)
	typeText(a, "cw")
	press(a, tcell.KeyEnter)
	if d.Col() != 0 || a.prompt != "" || !a.defaults.whole || !a.defaults.fold {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "r")
	press(a, tcell.KeyUp, tcell.KeyTab)
	typeText(a, "total")
	press(a, tcell.KeyTab)
	typeText(a, "p")
	press(a, tcell.KeyEnter)
	if a.review == nil || len(a.review.pending) != 2 {
		t.Fatal(screenText(a))
	}
	typeText(a, "rs")
	if d.Text() != "total COUNT counter" || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ)
	if d.Text() != "count COUNT counter" {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlQ, "a")
	x, y := modalPosition(t, a, "▼")
	click(a, x, y)
	if a.history == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	_, y = modalPosition(t, a, "New text")
	click(a, x, y)
	if a.history == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	if string(a.input) != "count" || string(a.newText.input) != "total" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyTab)
	typeText(a, "l")
	if d.Text() != "total total counter" {
		t.Fatal(screenText(a))
	}
}

func TestSearchFormOrigins(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	first, mid, last := newDocument("first", "x"), newDocument("middle", "x x x"), newDocument("last", "xx")
	a.add(first)
	a.add(mid)
	a.add(last)
	for _, tc := range []struct {
		direction, scope, origin string
		want                     *document
		col                      int
	}{
		{"b", "c", "f", mid, 2}, {"b", "c", "e", mid, 4}, {"f", "c", "e", mid, 0}, {"f", "a", "e", first, 0}, {"b", "a", "e", last, 1},
	} {
		a.raise(mid)
		mid.Move(0, 3)
		press(a, tcell.KeyCtrlF)
		typeText(a, "x")
		press(a, tcell.KeyTab, tcell.KeyTab)
		typeText(a, tc.direction)
		press(a, tcell.KeyTab)
		typeText(a, tc.scope)
		press(a, tcell.KeyTab)
		typeText(a, tc.origin)
		press(a, tcell.KeyEnter)
		if a.current() != tc.want || a.current().Col() != tc.col {
			t.Fatal(tc, screenText(a))
		}
	}
	press(a, tcell.KeyCtrlQ, ",")
	if a.current() != last || last.Col() != 0 {
		t.Fatal("repeat restarted at scope boundary")
	}
}

func TestReplaceFormButtons(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("sample", "x x")
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyTab)
	typeText(a, "y")
	press(a, tcell.KeyEnter)
	if a.focus != 0 || a.problem == "" || string(a.newText.input) != "y" {
		t.Fatal(screenText(a))
	}
	typeText(a, "x")
	press(a, tcell.KeyCtrlA)
	if d.Text() != "x x" || a.prompt != "replace" {
		t.Fatal("Ctrl+A in the query applied edits")
	}
	press(a, tcell.KeyBacktab, tcell.KeyEnter)
	if a.topic == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyBacktab, tcell.KeyBacktab, tcell.KeyEnter)
	if d.Text() != "y y" || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlQ, "a", tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t", tcell.KeyBacktab, tcell.KeyBacktab, tcell.KeyEnter)
	if a.prompt != "" || a.defaults.fold || d.Text() != "x x" {
		t.Fatal(screenText(a))
	}
}

func TestReplaceFieldSeparation(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyTab, tcell.KeyTab)
	screen := a.screen.(tcell.SimulationScreen)
	for _, size := range [][2]int{{80, 25}, {132, 43}, {40, 14}, {80, 25}} {
		screen.SetSize(size[0], size[1])
		rows := strings.Split(screenText(a), "\n")
		var fields []int
		for i, row := range rows {
			if strings.Contains(row, "▼") {
				fields = append(fields, i)
			}
		}
		if len(fields) != 2 {
			t.Fatal(screenText(a))
		}
		if size[1] == 14 {
			for _, i := range fields {
				if !strings.Contains(rows[i], "[") || !strings.Contains(rows[i], "▼]") {
					t.Fatal(rows[i])
				}
			}
			continue
		}
		if fields[1] != fields[0]+2 {
			t.Fatalf("expected a gap between inputs at %v, got rows %v", size, fields)
		}
		for x := size[0]/2 - 13; x < size[0]/2+30; x++ {
			if glyph, style, _ := screen.Get(x, fields[0]+1); glyph != " " || style != a.palette[dialogText] {
				t.Fatalf("separator at %d: %q %v", x, glyph, style)
			}
		}
	}
}

func TestReplaceModifiedMnemonics(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("sample", "x x")
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a")
	typeText(a, "x")
	press(a, tcell.KeyTab, tcell.KeyTab)
	for _, key := range []*tcell.EventKey{
		tcell.NewEventKey(tcell.KeyRune, 'l', tcell.ModAlt),
		tcell.NewEventKey(tcell.KeyRune, 'C', tcell.ModAlt|tcell.ModShift),
		tcell.NewEventKey(tcell.KeyRune, ' ', tcell.ModCtrl),
	} {
		a.key(key)
		if a.prompt != "replace" || a.searchOptions.fold || d.Text() != "x x" {
			t.Fatalf("%s activated a control\n%s", key.Name(), screenText(a))
		}
	}
	a.key(tcell.NewEventKey(tcell.KeyRune, 'L', tcell.ModShift))
	if d.Text() != " " || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestCompactReplaceButtonGap(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("sample", "x x")
	a.add(d)
	press(a, tcell.KeyCtrlQ, "a")
	typeText(a, "x")
	press(a, tcell.KeyTab)
	typeText(a, "y")
	before := screenText(a)
	if !strings.Contains(before, "«OK» [Change All]") {
		t.Fatal(before)
	}
	x, y := modalPosition(t, a, "[Change All]")
	click(a, x-1, y) // Blank cell immediately before [Change All].
	if d.Text() != "x x" || screenText(a) != before {
		t.Fatal("button gap activated a control", screenText(a))
	}
	click(a, x, y) // Opening bracket.
	if d.Text() != "y y" || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestReplaceIgnoresCtrlA(t *testing.T) {
	isolateState(t)
	for _, with := range []string{"", "y"} {
		for _, mode := range []string{"current", "review", "preview"} {
			a := setup(t, 80, 25)
			d := newDocument("sample", "x x")
			a.add(d)
			press(a, tcell.KeyCtrlQ, "a")
			switch mode {
			case "review":
				press(a, tcell.KeyCtrlP, "op", tcell.KeyCtrlP, "t")
			case "preview":
				chooseScope(a, "a")
			}
			typeText(a, "x")
			press(a, tcell.KeyTab)
			typeText(a, with)
			press(a, tcell.KeyBacktab)
			for stop := range 10 {
				press(a, tcell.KeyCtrlA)
				if a.prompt != "replace" || a.focus != stop || a.review != nil || d.Text() != "x x" ||
					string(a.input) != "x" || string(a.newText.input) != with || a.promptEach != (mode == "review") || a.searchOptions.all != (mode == "preview") {
					t.Fatalf("%s replacement %q, stop %d: Ctrl+A left prompt %q, source %q", mode, with, stop, a.prompt, d.Text())
				}
				press(a, tcell.KeyTab)
			}
			press(a, tcell.KeyEsc, tcell.KeyCtrlA)
			if !d.Selected() {
				t.Fatal("editor Ctrl+A lost Select All")
			}
		}
	}
}

// Check every cell so the second L in All cannot silently take the underline.
func checkDialogUnderline(t *testing.T, a *app, label string, want int) {
	t.Helper()
	x, y := modalPosition(t, a, label)
	for i := range label {
		_, st, _ := a.screen.Get(x+i, y)
		_, _, attrs := st.Decompose()
		if (attrs&tcell.AttrUnderline != 0) != (i == want) {
			t.Fatalf("focus %d: %q underline at offset %d, wanted %d\n%s", a.focus, label, i, want, screenText(a))
		}
	}
}

func TestReplaceMnemonicScope(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {40, 14}} {
		a := setup(t, size[0], size[1])
		d := newDocument("sample", "x x")
		a.add(d)
		press(a, tcell.KeyCtrlQ, "a")
		typeText(a, "x")
		press(a, tcell.KeyTab)
		typeText(a, "l")
		checkDialogUnderline(t, a, "Change All", -1)
		press(a, tcell.KeyTab)
		checkDialogUnderline(t, a, "Change All", 8)
		checkDialogUnderline(t, a, "Cancel", 2)
		checkDialogUnderline(t, a, "Case", 0)
		checkDialogUnderline(t, a, "Current", -1)
		typeText(a, "gcr")
		if !a.searchOptions.fold || a.prompt != "replace" || d.Text() != "x x" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyTab)
		checkDialogUnderline(t, a, "Forward", 0)
		checkDialogUnderline(t, a, "From ", -1)
		typeText(a, "be")
		if !a.searchOptions.backward || a.searchOptions.entire {
			t.Fatal(screenText(a))
		}
		typeText(a, "f")
		press(a, tcell.KeyTab)
		checkDialogUnderline(t, a, "Current", 0)
		checkDialogUnderline(t, a, "Case", -1)
		checkDialogUnderline(t, a, "Selected", -1)
		typeText(a, "a")
		if !a.searchOptions.all {
			t.Fatal(screenText(a))
		}
		typeText(a, "c")
		press(a, tcell.KeyTab)
		checkDialogUnderline(t, a, "Forward", -1)
		checkDialogUnderline(t, a, "From ", 0)
		typeText(a, "ef")
		if a.searchOptions.backward || a.searchOptions.entire || !a.searchOptions.fold || a.searchOptions.all {
			t.Fatal(screenText(a))
		}
		typeText(a, "l")
		if d.Text() != "l l" || a.prompt != "" {
			t.Fatal(screenText(a))
		}
	}
}

func TestPreviousResultsMnemonic(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {40, 14}} {
		a := setup(t, size[0], size[1])
		a.dialogState = dialogState{prompt: "findFiles"}
		press(a, tcell.KeyTab, "p")
		typeText(a, "p")
		checkDialogUnderline(t, a, "Previous results", -1)
		a.files = &fileResults{query: "old"}
		press(a, tcell.KeyBacktab)
		typeText(a, "p")
		checkDialogUnderline(t, a, "Previous results", -1)
		press(a, tcell.KeyTab)
		checkDialogUnderline(t, a, "Previous results", 0)
		typeText(a, "v")
		a.key(tcell.NewEventKey(tcell.KeyRune, 'p', tcell.ModAlt))
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "p")
		a.inputEvent(tcell.NewEventPaste(false))
		if a.prompt != "findFiles" || string(a.input) != "p" {
			t.Fatal(screenText(a))
		}
		typeText(a, "p")
		if a.prompt != "fileResults" {
			t.Fatal("P did not restore results")
		}
		a.dialogState = dialogState{prompt: "findFiles"}
		press(a, tcell.KeyTab, "p")
		if a.prompt != "fileResults" {
			t.Fatal("Tab, P did not restore results from the field")
		}
	}
}

package ide

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestSearchChangeCounts(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one, two := newDocument("one", ""), newDocument("two", "")
	a.add(one)
	a.add(two)
	one.Insert("count Count item_count counter")
	two.Insert("COUNT")
	replace := func() {
		press(a, tcell.KeyF30, tcell.KeyTab, tcell.KeyF2, tcell.KeyF3)
		typeText(a, "count")
		press(a, tcell.KeyEnter)
		typeText(a, "count")
		press(a, tcell.KeyCtrlA)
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
	press(a, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyTab, tcell.KeyF4)
	typeText(a, "x")
	press(a, tcell.KeyEsc)
	if a.bookmark() != origin {
		t.Fatal("cancel moved selection")
	}
	press(a, tcell.KeyF30, tcell.KeyTab, tcell.KeyTab)
	typeText(a, "x")
	press(a, tcell.KeyEnter)
	typeText(a, "xx")
	press(a, tcell.KeyCtrlA)
	if d.Text() != "x xx\nxx x" || a.lastFind.selection.end.Col != 2 {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyF31)
	if d.Row() != 0 || d.Col() != 3 {
		t.Fatal(d.Row(), d.Col())
	}
	press(a, tcell.KeyF23, tcell.KeyF23)
	if d.Row() != 1 || d.Col() != 1 {
		t.Fatal("reverse wrap", d.Row(), d.Col())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyF31)
	if d.Text() != "x x\nx x" || !strings.Contains(a.status, "selection changed") {
		t.Fatal(d.Text(), a.status)
	}
}

func TestSearchReverse(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one, two, three := newDocument("one", "q"), newDocument("two", ""), newDocument("three", "q")
	two.Insert("Q \tq")
	a.add(one)
	a.add(two)
	a.add(three)
	press(a, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyF2, tcell.KeyF3, tcell.KeyF4)
	typeText(a, "q")
	press(a, tcell.KeyEnter)
	if a.current() != two || two.Col() != 3 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight)
	typeText(a, "p")
	if a.current() != two || two.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyF23)
	if a.current() != one {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyF31)
	if a.current() != two {
		t.Fatal(screenText(a))
	}
}

func TestSearchHistory(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("history.go", "K K")
	a.add(d)
	press(a, tcell.KeyCtrlF, tcell.KeyF2, tcell.KeyTab)
	typeText(a, "k")
	press(a, tcell.KeyEnter, tcell.KeyF30)
	if !a.searchOptions.fold || a.searchOptions.all {
		t.Fatal(screenText(a))
	}
	typeText(a, "draft")
	press(a, tcell.KeyLeft, tcell.KeyUp, tcell.KeyF1, tcell.KeyEsc)
	if string(a.input) != "k" || a.prompt != "replace" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if string(a.input) != "draft" || a.caret != 4 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyUp, tcell.KeyEnter, tcell.KeyEnter)
	if len(a.queries) != 1 || d.Text() != "K " || len(a.replacements) != 1 || a.replacements[0] != "" {
		t.Fatal(d.Text(), a.searchSession)
	}
	press(a, tcell.KeyF30, tcell.KeyUp, tcell.KeyEnter)
	typeText(a, "東京")
	press(a, tcell.KeyUp)
	if len(a.input) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyF6)
	if string(a.input) != "東京" || a.searchOptions.fold {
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
			press(a, tcell.KeyF30, tcell.KeyTab, tcell.KeyF5)
			typeText(a, "q")
			press(a, tcell.KeyEnter)
			typeText(a, "qq")
			press(a, tcell.KeyEnter)
			if !strings.Contains(screenText(a), "5 pending") {
				t.Fatal(screenText(a))
			}
		}
		begin()
		press(a, tcell.KeyF1, tcell.KeyEsc, tcell.KeyEsc)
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
	press(a, tcell.KeyF30, tcell.KeyF4, tcell.KeyF5)
	typeText(a, "x")
	press(a, tcell.KeyEnter, tcell.KeyEnter)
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
	press(a, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyTab)
	typeText(a, "count")
	click(a, 42, 11)
	press(a, tcell.KeyEnter)
	if a.problem == "" || a.bookmark() != origin || !a.searchOptions.whole {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyF1)
	click(a, 42, 11)
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if a.bookmark() != origin || a.defaults.whole || len(a.queries) > 0 {
		t.Fatal("cancel committed changes")
	}
	d.Move(0, 12)
	d.SelectFrom(anchor)
	press(a, tcell.KeyCtrlF, tcell.KeyTab, tcell.KeyTab, tcell.KeyF3, tcell.KeyF4)
	typeText(a, "count")
	press(a, tcell.KeyEnter, tcell.KeyF31, tcell.KeyF23)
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
	press(a, tcell.KeyF30)
	typeText(a, "privateQuery")
	press(a, tcell.KeyEnter)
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
	if !a.exiting || len(a.queries)+len(a.replacements) > 0 || a.lastFind.query != "" {
		t.Fatal("exit retained history")
	}
}

func TestReviewPlacement(t *testing.T) {
	isolateState(t)
	a := setup(t, 147, 28)
	d := newDocument("main.go", strings.Repeat("// line\n", 7)+"Hello\n"+strings.Repeat("// line\n", 6)+"Hello\n"+strings.Repeat("// tail\n", 15))
	a.add(d)
	press(a, tcell.KeyF30, tcell.KeyF5)
	typeText(a, "Hello")
	press(a, tcell.KeyEnter)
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
	check(80, 25, 7) // Keep the shadow above line 15.
	d.top = 7
	check(80, 25, 10) // The same line now appears near the top.
	press(a, tcell.KeyEsc)
	if a.current() != d || d.Row() != 0 || d.top != 0 || d.dirty() {
		t.Fatal("review moved the original view")
	}
}

func TestReplacementOverlap(t *testing.T) {
	for _, tc := range []struct {
		name, source, with, want string
		col                      int
		options                  []tcell.Key
		action                   tcell.Key
	}{
		{"cursor", "aaa", "x", "ax", 1, []tcell.Key{tcell.KeyF5}, tcell.KeyEnter},
		{"wrap", "aaaaa", "x", "axx", 1, []tcell.Key{tcell.KeyF5}, tcell.KeyEnter},
		{"backward", "aaaaa", "x", "axx", 5, []tcell.Key{tcell.KeyF4}, tcell.KeyCtrlA},
		{"unchanged", "aaA", "aa", "aaa", 0, []tcell.Key{tcell.KeyF2}, tcell.KeyCtrlA},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			d := newDocument("a", tc.source)
			a.add(d)
			d.Move(0, tc.col)
			press(a, tcell.KeyF30)
			press(a, tc.options...)
			typeText(a, "aa")
			press(a, tcell.KeyEnter)
			typeText(a, tc.with)
			press(a, tc.action)
			if tc.action == tcell.KeyEnter {
				if a.review == nil || d.Col() != tc.col {
					t.Fatal(screenText(a))
				}
				typeText(a, "a")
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
	press(a, tcell.KeyF30, tcell.KeyTab)
	typeText(a, "zzzz")
	press(a, tcell.KeyEnter, tcell.KeyCtrlA)
	if a.prompt != "confirmReplace" {
		t.Fatal(screenText(a))
	}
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
	press(a, tcell.KeyF30, tcell.KeyF5)
	if s := screenText(a); !strings.Contains(s, "F2 [x] Case") || !strings.Contains(s, "F3 [ ] Words") || !strings.Contains(s, "F5 [x] Prompt") {
		t.Fatal(s)
	}
	typeText(a, "hello")
	press(a, tcell.KeyEnter, tcell.KeyEnter)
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
	press(a, tcell.KeyEnter, tcell.KeyF30, tcell.KeyF5)
	typeText(a, "second")
	press(a, tcell.KeyEnter, tcell.KeyEnter)
	if d.Col() != 6 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if start, end, selected := d.Highlight(0); start != 0 || end != 5 || selected {
		t.Fatal(start, end, selected)
	}
}

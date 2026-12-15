package ide

import (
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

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

package editor

import "testing"

func TestCompletionTransaction(t *testing.T) {
	const src = "package main\n\nfunc main(){\n\tstrings.ToU\n}\n"
	b := New(src)
	b.Move(3, 12)
	b.ToggleBreakpoint()
	name := Edit{Position{3, 9}, Position{3, 12}, "ToUpper"}
	imp := Edit{Position{1, 0}, Position{1, 0}, "\nimport \"strings\"\n"}
	for _, bad := range []Edit{name, {Position{8, 0}, Position{9, 0}, "bad"}, {Position{3, 10}, Position{3, 11}, "overlap"}} {
		if b.Apply(name, []Edit{imp, bad}) || b.Text() != src || b.CanUndo() || !b.Marked(4) {
			t.Fatal("partial edit")
		}
	}
	if !b.Apply(name, []Edit{imp}) || b.Line(5) != "\tstrings.ToUpper" || b.Row() != 5 || b.Col() != 16 || !b.Marked(6) {
		t.Fatal(b.Text(), b.Row(), b.Col(), b.Breakpoints())
	}
	b.Undo()
	if b.Text() != src || b.CanUndo() || !b.Marked(4) || b.Col() != 12 {
		t.Fatal("undo lost original position or marks")
	}
	b.Redo()
	b.ToggleBreakpoint()
	b.Undo()
	if b.Marked(4) {
		t.Fatal("cleared breakpoint restored")
	}
}

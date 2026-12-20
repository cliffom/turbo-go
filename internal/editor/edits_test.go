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

func TestCompletionNoChangePreservesRedo(t *testing.T) {
	b := New("fmt.Println")
	b.Move(0, 6)
	b.Insert("x")
	b.Undo()
	name := Edit{Position{0, 4}, Position{0, 11}, "Println"}
	if !b.Apply(name, nil) || b.Col() != 11 || b.CanUndo() || !b.CanRedo() {
		t.Fatal("unchanged suggestion disturbed history", b.Col(), b.CanUndo(), b.CanRedo())
	}
	b.Redo()
	if b.Text() != "fmt.Prxintln" {
		t.Fatal(b.Text())
	}
	b.Undo()
	imp := Edit{Position{}, Position{}, "import \"fmt\"\n"}
	if !b.Apply(name, []Edit{imp}) || b.Row() != 1 || b.Col() != 11 || b.CanRedo() {
		t.Fatal("missing import edit", b.Text())
	}
	b.Undo()
	if b.Text() != "fmt.Println" || b.CanUndo() {
		t.Fatal("import was not undone in one step")
	}
}

func TestApplyEditsTracksCursor(t *testing.T) {
	const src = "one\nαβγ\nthree\n"
	for _, tc := range []struct{ before, after Position }{
		{Position{0, 1}, Position{0, 1}},
		{Position{1, 1}, Position{2, 1}},
		{Position{1, 3}, Position{2, 2}},
		{Position{2, 3}, Position{3, 3}},
	} {
		b := New(src)
		b.Move(tc.before.Row, tc.before.Col)
		if !b.ApplyEdits([]Edit{{Position{1, 0}, Position{1, 2}, "new\nδ"}, {Position{2, 4}, Position{2, 5}, "!"}}) ||
			b.Text() != "one\nnew\nδγ\nthre!\n" || b.Row() != tc.after.Row || b.Col() != tc.after.Col {
			t.Fatal(tc, b.Text(), b.Row(), b.Col())
		}
		b.Undo()
		if b.Text() != src || b.Row() != tc.before.Row || b.Col() != tc.before.Col || b.CanUndo() {
			t.Fatal(tc, b.Text())
		}
	}
}

func TestGenericCompletionWithImport(t *testing.T) {
	const src = "package p\n\nfunc f(){ slices.Clo[[]int] }"
	b := New(src)
	b.Move(2, 20)
	name := Edit{Position{2, 17}, Position{2, 20}, "Clone"}
	imp := Edit{Position{1, 0}, Position{1, 0}, "\nimport \"slices\"\n"}
	if !b.ApplyCompletion(name, []Edit{imp}, true) || b.Text() != "package p\n\nimport \"slices\"\n\nfunc f(){ slices.Clone[[]int]() }" || b.Row() != 4 || b.Col() != 30 {
		t.Fatal(b.Text(), b.Row(), b.Col())
	}
	b.Undo()
	if b.Text() != src || b.CanUndo() || b.Row() != 2 || b.Col() != 20 {
		t.Fatal(b.Text(), b.Row(), b.Col())
	}
}

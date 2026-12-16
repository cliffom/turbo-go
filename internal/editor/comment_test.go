package editor

import "testing"

func TestToggleCommentBlock(t *testing.T) {
	const src = "\t東京()\n  // old\n \t\n  e\u0301()\nleave()"
	const block = "\t// 東京()\n  // // old\n \t\n  // e\u0301()\n"
	for _, reverse := range []bool{false, true} {
		b := New(src)
		b.Move(1, 0)
		b.SetBookmark(1)
		b.ToggleBreakpoint()
		start, end := Position{0, 2}, Position{4, 0}
		if reverse {
			start, end = end, start
		}
		b.Move(end.Row, end.Col)
		b.SelectFrom(start)
		b.ToggleComment()
		if b.Text() != block+"leave()" || b.Selection() != block || (b.Row() == 0) != reverse {
			t.Fatalf("reverse=%v: %q, selection %q, anchor %v", reverse, b.Text(), b.Selection(), b.Anchor())
		}
		if !b.Marked(2) || b.BookmarkLine(1) != 2 {
			t.Fatal("lost marks")
		}
		b.ToggleComment()
		if b.Text() != src || b.Version() != 2 {
			t.Fatal(b.Text())
		}
		b.Undo()
		if b.Selection() != "" || b.Text() != block+"leave()" {
			t.Fatal(b.Text())
		}
		b.Redo()
		if b.Text() != src || !b.Marked(2) || b.BookmarkLine(1) != 2 {
			t.Fatal(b.Text())
		}
	}
}

func TestToggleCommentCursor(t *testing.T) {
	for _, tc := range []struct {
		src, want  string
		col, after int
	}{
		{"\t π()", "\t // π()", 1, 1},
		{"\tπ()", "\t// π()", 2, 5},
		{"\t//π()", "\tπ()", 2, 1},
		{"\t//  x", "\t x", 6, 3},
		{"//", "", 1, 0},
		{" \t", " \t", 1, 1},
	} {
		b := New(tc.src)
		b.Move(0, tc.col)
		b.ToggleComment()
		if b.Text() != tc.want || b.Col() != tc.after || b.Selected() || b.CanUndo() != (tc.src != tc.want) {
			t.Fatalf("%q: %q at %d", tc.src, b.Text(), b.Col())
		}
		b.Undo()
		if b.Text() != tc.src || b.CanUndo() {
			t.Fatal(b.Text())
		}
	}
	b := New("  //one\n\n\t// two")
	b.Move(2, 3)
	b.SelectFrom(Position{})
	b.ToggleComment()
	if b.Text() != "  one\n\n\ttwo" || b.Selection() != b.Text() {
		t.Fatal(b.Text(), b.Selection())
	}
}

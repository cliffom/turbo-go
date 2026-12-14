package editor

import "testing"

func TestMoveWord(t *testing.T) {
	const call = "pkg.π_2(x)"
	const lines = "\t東京٣...\n\n\t  _z\n"
	for _, tc := range []struct {
		text              string
		from, left, right Position
	}{
		{call, Position{}, Position{}, Position{0, 3}},
		{call, Position{0, 3}, Position{}, Position{0, 7}},
		{call, Position{0, 4}, Position{}, Position{0, 7}},
		{call, Position{0, 5}, Position{0, 4}, Position{0, 7}},
		{call, Position{0, 7}, Position{0, 4}, Position{0, 9}},
		{call, Position{0, 10}, Position{0, 8}, Position{0, 10}},
		{lines, Position{}, Position{}, Position{0, 4}},
		{lines, Position{0, 4}, Position{0, 1}, Position{2, 5}},
		{lines, Position{1, 0}, Position{0, 1}, Position{2, 5}},
		{lines, Position{2, 3}, Position{0, 1}, Position{2, 5}},
		{lines, Position{2, 5}, Position{2, 3}, Position{3, 0}},
		{" ...\n\t", Position{0, 2}, Position{}, Position{1, 1}},
		{"", Position{}, Position{}, Position{}},
	} {
		b := New(tc.text)
		b.ToggleBreakpoint()
		for dir, want := range map[int]Position{-1: tc.left, 1: tc.right} {
			b.Move(tc.from.Row, tc.from.Col)
			b.MoveWord(dir, false)
			if got := (Position{b.Row(), b.Col()}); got != want {
				t.Errorf("%q from %v direction %d: got %v, want %v", tc.text, tc.from, dir, got, want)
			}
			if b.Text() != tc.text || b.CanUndo() || !b.Marked(1) || b.Selected() {
				t.Fatal("movement changed buffer state")
			}
		}
	}
}

func TestWordSelection(t *testing.T) {
	const src = "pkg.π_2(x)"
	b := New(src)
	b.Move(0, 5)
	b.MoveWord(1, true)
	if b.Selection() != "_2" {
		t.Fatal(b.Selection())
	}
	b.MoveWord(-1, true)
	if b.Selection() != "π" || b.Anchor() != (Position{0, 5}) {
		t.Fatal(b.Selection(), b.Anchor())
	}
	b.Move(0, 4)
	b.MoveWord(1, true)
	b.Insert("name")
	if b.Text() != "pkg.name(x)" {
		t.Fatal(b.Text())
	}
	b.Undo()
	if b.Text() != src || b.CanUndo() {
		t.Fatal(b.Text())
	}
	b.MoveWord(-1, false)
	if !b.CanRedo() {
		t.Fatal("lost redo")
	}
}

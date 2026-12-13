package editor

import (
	"slices"
	"testing"
)

func TestSelectionHistory(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		b := New("a\t東京\ncafé\nlast")
		b.Move(2, 0)
		b.ToggleBreakpoint()
		a, z := Position{0, 2}, Position{1, 4}
		if reverse {
			a, z = z, a
		}
		b.Move(z.Row, z.Col)
		b.SelectFrom(a)
		if b.Selection() != "東京\ncafé" {
			t.Fatal(b.Selection())
		}
		b.Insert("λ")
		if b.Text() != "a\tλ\nlast" || b.Selected() || b.Col() != 3 || !b.Marked(2) {
			t.Fatal(b.Text(), b.Breakpoints())
		}
		b.Undo()
		if b.Text() != "a\t東京\ncafé\nlast" || b.Col() != z.Col || b.Row() != z.Row || !b.Marked(3) {
			t.Fatal(b.Text())
		}
		b.Redo()
		if b.Text() != "a\tλ\nlast" {
			t.Fatal(b.Text())
		}
		b.ToggleBreakpoint()
		b.Undo()
		if !slices.Equal(b.Breakpoints(), []int{1, 3}) {
			t.Fatal(b.Breakpoints())
		}
	}
}

func TestReplaceHistory(t *testing.T) {
	b := New("α α\nα")
	b.Move(1, 0)
	b.ToggleBreakpoint()
	b.ReplaceAll("α", "東京")
	if b.Text() != "東京 東京\n東京" || !b.Marked(2) {
		t.Fatal(b.Text(), b.Breakpoints())
	}
	b.Undo()
	b.ReplaceAll("α", "α")
	b.ReplaceAll("missing", "")
	if b.CanUndo() || !b.CanRedo() {
		t.Fatal("no-op disrupted history")
	}
	b.Redo()
	b.Move(1, 0)
	b.SelectFrom(Position{})
	b.Erase(true)
	if b.Text() != "東京" || !b.Marked(1) {
		t.Fatal(b.Text(), b.Breakpoints())
	}
	b.Undo()
	if !b.Marked(2) {
		t.Fatal(b.Breakpoints())
	}
}

func TestSelectedNewlineJoinsBreakpoints(t *testing.T) {
	b := New("first\nsecond")
	b.Move(1, 0)
	b.ToggleBreakpoint()
	b.SelectFrom(Position{0, 5})
	b.Erase(false)
	if !b.Marked(1) || b.Text() != "firstsecond" {
		t.Fatal(b.Text(), b.Breakpoints())
	}
	b.ToggleBreakpoint()
	b.Undo()
	if len(b.Breakpoints()) != 0 {
		t.Fatal(b.Breakpoints())
	}
}

func TestMultilineBoundaryMarks(t *testing.T) {
	for _, replacement := range []string{"", "\n", "\nnew\n"} {
		b := New("first\nmiddle\nsecond\ntail")
		b.Move(1, 0)
		b.ToggleBreakpoint()
		b.Move(2, 0)
		b.ToggleBreakpoint()
		b.SelectFrom(Position{0, 5})
		if replacement == "" {
			b.Erase(false)
		} else {
			b.Insert(replacement)
		}
		if !slices.Equal(b.Breakpoints(), []int{b.Len() - 1}) {
			t.Errorf("replacement %q lost trailing mark: %v", replacement, b.Breakpoints())
		}
		b.Undo()
		if !slices.Equal(b.Breakpoints(), []int{2, 3}) {
			t.Fatal(b.Breakpoints())
		}
		b.Redo()
		b.ToggleBreakpoint()
		b.Undo()
		if !slices.Equal(b.Breakpoints(), []int{2}) {
			t.Errorf("replacement %q restored cleared mark: %v", replacement, b.Breakpoints())
		}
	}
}

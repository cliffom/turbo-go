package editor

import (
	"slices"
	"testing"
)

func TestLineEdits(t *testing.T) {
	for _, tc := range []struct {
		text       string
		start, end Position
		action     string
		want       string
	}{
		{"α.x_2\t\n\n世界", Position{2, 0}, Position{2, 0}, "left", "α.世界"},
		{"α.x_2\t\n\n世界", Position{0, 5}, Position{0, 5}, "right", "α.x_2"},
		{"abc\ndef", Position{1, 1}, Position{0, 2}, "left", "abef"},
		{"first\nsecond\nthird", Position{2, 0}, Position{0, 3}, "line", "third"},
		{"first\nsecond\nthird", Position{1, 1}, Position{2, 1}, "line", "first"},
		{"one", Position{}, Position{}, "line", ""},
		{"", Position{}, Position{}, "line", ""},
		{"a", Position{}, Position{}, "left", "a"},
		{"a", Position{0, 1}, Position{0, 1}, "right", "a"},
		{"世界", Position{}, Position{}, "copy", "世界\n世界"},
		{"a\n", Position{}, Position{}, "copy", "a\na\n"},
		{"a\n", Position{1, 0}, Position{1, 0}, "copy", "a\n\n"},
		{"abc\ndef", Position{1, 1}, Position{0, 2}, "copy", "abc\ndc\ndef"},
	} {
		b := New(tc.text)
		b.Move(tc.end.Row, tc.end.Col)
		b.SelectFrom(tc.start)
		selected := b.Selection()
		switch tc.action {
		case "left":
			b.DeleteWord(-1)
		case "right":
			b.DeleteWord(1)
		case "line":
			b.DeleteLines()
		case "copy":
			b.Duplicate()
			if b.Selection() != selected {
				t.Fatal("copy selection", b.Selection())
			}
		}
		if b.Text() != tc.want || b.CanUndo() != (tc.text != tc.want) {
			t.Fatalf("%+v got %q", tc, b.Text())
		}
		b.Undo()
		if b.Text() != tc.text || b.CanUndo() || b.Row() != tc.end.Row || b.Col() != tc.end.Col {
			t.Fatal("undo", tc)
		}
		b.Redo()
		if b.Text() != tc.want {
			t.Fatal("redo", tc)
		}
	}
}

func TestLineMarkers(t *testing.T) {
	b := New("a\n\nb")
	for row := range 3 {
		b.Move(row, 0)
		b.ToggleBreakpoint()
		b.SetBookmark(BookmarkID(row + 1))
	}
	b.Move(1, 0)
	b.Duplicate()
	if !slices.Equal(b.Breakpoints(), []int{1, 2, 4}) || b.BookmarkLine(2) != 2 || b.BookmarkLine(3) != 4 {
		t.Fatal(b.snapshot)
	}
	b.Move(1, 0)
	b.DeleteLines()
	if !slices.Equal(b.Breakpoints(), []int{1, 3}) || b.BookmarkLine(2) != 0 || b.BookmarkLine(3) != 3 {
		t.Fatal(b.snapshot)
	}
	b.Undo()
	b.Undo()
	if !slices.Equal(b.Breakpoints(), []int{1, 2, 3}) || b.BookmarkLine(2) != 2 {
		t.Fatal(b.snapshot)
	}
}

func TestDeleteAllMarkerHistory(t *testing.T) {
	b := New("only")
	b.DeleteLines()
	b.ToggleBreakpoint()
	b.SetBookmark(1)
	b.Undo()
	if len(b.Breakpoints()) != 0 || b.BookmarkLine(1) != 0 {
		t.Fatal("empty line marks escaped into original document", b.snapshot)
	}
	b.Redo()
	if !b.Marked(1) || b.BookmarkLine(1) != 1 {
		t.Fatal("lost empty line markers on redo")
	}
}

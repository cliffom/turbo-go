package editor

import (
	"slices"
	"testing"
)

func checkBookmarks(t *testing.T, b *Buffer, first, second int) {
	t.Helper()
	if a, z := b.BookmarkLine(101), b.BookmarkLine(202); a != first || z != second {
		t.Fatalf("bookmark lines (%d, %d), want (%d, %d) in %q", a, z, first, second, b.Text())
	}
}

func TestBookmarkJoin(t *testing.T) {
	for _, breakpoint := range []bool{false, true} {
		b := New("top\nfirst\nsecond")
		b.Move(1, 0)
		b.SetBookmark(101)
		b.Move(2, 0)
		if breakpoint {
			b.ToggleBreakpoint()
		}
		b.SetBookmark(202)
		if b.CanUndo() || b.CanRedo() {
			t.Fatal("bookmark created history")
		}
		check := func(first, second int) {
			t.Helper()
			checkBookmarks(t, b, first, second)
			var want []int
			if breakpoint {
				want = []int{second}
			}
			if !slices.Equal(b.Breakpoints(), want) {
				t.Fatalf("breakpoints %v, want %v", b.Breakpoints(), want)
			}
		}
		check(2, 3)
		b.Move(1, 0)
		b.Newline()
		check(3, 4)
		b.Insert("α\nβ\n")
		check(5, 6)
		b.Move(5, 0)
		b.Erase(true)
		check(5, 5)
		b.Undo()
		check(5, 6)
		b.Redo()
		check(5, 5)
		b.ClearBookmark(101)
		check(0, 5)
		b.Undo()
		check(0, 6)
		b.Undo()
		check(0, 4)
		b.Undo()
		check(0, 3)
	}
}

func TestBookmarkReplacement(t *testing.T) {
	b := New("a\nb\nmarked\nnext")
	b.Move(2, 0)
	b.SetBookmark(101)
	b.Move(3, 0)
	b.SetBookmark(202)
	b.Move(2, 0)
	b.SelectFrom(Position{})
	b.Insert("new\n")
	checkBookmarks(t, b, 2, 3)
	b.Move(2, 0)
	b.SelectFrom(Position{1, 0})
	b.Erase(false)
	checkBookmarks(t, b, 0, 2)
	b.Undo()
	checkBookmarks(t, b, 2, 3)
	b.Redo()
	checkBookmarks(t, b, 0, 2)
	b.ClearBookmark(101)
	b.Undo()
	checkBookmarks(t, b, 0, 3)
}

func TestBookmarkBoundaryLines(t *testing.T) {
	for _, replacement := range []string{"-", "\nnew\n"} {
		b := New("first\nmiddle\nsecond")
		b.SetBookmark(101)
		b.Move(2, 2)
		b.SetBookmark(202)
		b.SelectFrom(Position{0, 2})
		b.Insert(replacement)
		checkBookmarks(t, b, 1, b.Len())
		b.Undo()
		checkBookmarks(t, b, 1, 3)
		b.Redo()
		checkBookmarks(t, b, 1, b.Len())
	}
}

func TestBookmarkBetweenEdits(t *testing.T) {
	b := New("one\ntwo")
	b.Insert("start\n")
	b.Move(2, 0)
	b.Erase(true)
	b.Undo()
	b.Move(2, 2)
	b.SelectFrom(Position{2, 0})
	check := func() {
		t.Helper()
		if b.Text() != "start\none\ntwo" || b.Selection() != "tw" || b.Row() != 2 || b.Col() != 2 || !b.CanUndo() || !b.CanRedo() {
			t.Fatal("bookmark changed text, selection, cursor or history")
		}
	}
	b.SetBookmark(101)
	check()
	b.SetBookmark(202)
	b.ClearBookmark(101)
	check()
	b.Redo()
	checkBookmarks(t, b, 0, 2)
	b.Undo()
	b.Undo()
	checkBookmarks(t, b, 0, 2)
	if b.Text() != "one\ntwo" || b.CanUndo() {
		t.Fatal(b.Text())
	}
}

func TestBookmarkCompoundEdit(t *testing.T) {
	b := New("one\ntwo\nthree")
	b.Move(2, 0)
	b.SetBookmark(101)
	if !b.Apply(Edit{Start: Position{1, 0}, End: Position{2, 0}}, []Edit{{Text: "intro\nmore\n"}}) {
		t.Fatal("apply failed")
	}
	b.Move(3, 0)
	b.SetBookmark(202)
	checkBookmarks(t, b, 4, 4)
	b.Undo()
	checkBookmarks(t, b, 3, 3)
	b.Redo()
	b.ReplaceText("short")
	checkBookmarks(t, b, 0, 0)
	b.Undo()
	checkBookmarks(t, b, 4, 4)
}

func TestBookmarkAssignmentIdentity(t *testing.T) {
	b := New("original\ntail")
	b.SetBookmark(101)
	b.Move(1, 0)
	b.SelectFrom(Position{})
	b.Erase(false)
	checkBookmarks(t, b, 0, 0)

	// Reusing the digit assigns a new ID. Undo can restore the old ID
	// without changing the line returned for the current assignment.
	b.SetBookmark(202)
	b.Undo()
	checkBookmarks(t, b, 1, 2)
	b.Redo()
	checkBookmarks(t, b, 0, 1)
	b.Insert("new\n")
	b.Move(0, 0)
	b.SetBookmark(303)
	b.Undo()
	if b.BookmarkLine(303) != 0 {
		t.Fatal("bookmark escaped its inserted line")
	}
	b.Redo()
	if b.BookmarkLine(303) != 1 {
		t.Fatal("redo lost the inserted line's bookmark")
	}
}

func TestBookmarkDeleteAll(t *testing.T) {
	for _, src := range []string{"first\nsecond", "first\nsecond\n", "single", "\n"} {
		t.Run(src, func(t *testing.T) {
			b := New(src)
			last := b.Len()
			b.SetBookmark(101)
			b.Move(last-1, len(b.Line(last-1)))
			b.SetBookmark(202)
			b.SelectFrom(Position{})
			b.Erase(false)
			if b.Text() != "" {
				t.Fatal(b.Text())
			}
			checkBookmarks(t, b, 0, 0)
			b.Undo()
			checkBookmarks(t, b, 1, last)
			b.Redo()
			checkBookmarks(t, b, 0, 0)
			b.SetBookmark(303)
			b.Undo()
			if b.BookmarkLine(303) != 0 {
				t.Fatal("new bookmark on empty buffer moved into deleted text")
			}
			checkBookmarks(t, b, 1, last)
		})
	}
}

func TestBookmarkEmptyLineJoin(t *testing.T) {
	for _, selected := range []bool{false, true} {
		b := New("\nsecond")
		b.SetBookmark(101)
		b.Move(1, 0)
		b.SetBookmark(202)
		if selected {
			b.SelectFrom(Position{})
		}
		b.Erase(true)
		if b.Text() != "second" {
			t.Fatal(b.Text())
		}
		checkBookmarks(t, b, 1, 1)
		b.Undo()
		checkBookmarks(t, b, 1, 2)
		b.Redo()
		checkBookmarks(t, b, 1, 1)
		b.ClearBookmark(202)
		b.Undo()
		checkBookmarks(t, b, 1, 0)
	}
}

func TestBookmarkTypeIntoEmptyBuffer(t *testing.T) {
	b := New("")
	b.SetBookmark(101)
	b.Insert("x")
	checkBookmarks(t, b, 1, 0)
	b.Undo()
	checkBookmarks(t, b, 1, 0)
}

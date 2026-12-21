package editor

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestEditAndHistory(t *testing.T) {
	b := New("alpha\n世界\n")
	b.Jump(2, 4)
	if b.Row() != 1 || b.Col() != 1 {
		t.Fatal("expected one rune before byte four")
	}
	b.ToggleBreakpoint()
	b.Move(0, 0)
	b.Insert("// first\n// second\n")
	if !slices.Equal(b.Breakpoints(), []int{4}) {
		t.Fatal(b.Breakpoints())
	}
	b.Undo()
	if b.Text() != "alpha\n世界\n" || !b.Marked(2) {
		t.Fatal(b.Text(), b.Breakpoints())
	}
	b.Redo()
	if !b.Marked(4) {
		t.Fatal(b.Breakpoints())
	}
	b.Undo()
	b.Insert("x")
	if b.CanRedo() {
		t.Fatal("new edit retained a stale redo branch")
	}
}

func TestTextAfterLocalEdits(t *testing.T) {
	b := New("αβ\n猫\n")
	b.Move(1, 1)
	b.Insert("🌊")
	b.Insert("!")
	b.Move(0, 0)
	first := b.Text()
	if first != "αβ\n猫🌊!\n" {
		t.Fatal(first)
	}
	// The cached source is already correct when edits on one line cancel
	// out before the next snapshot. Warm up the history stacks first.
	if allocs := testing.AllocsPerRun(10, func() {
		b.Undo()
		b.Redo()
		_ = b.Text()
	}); allocs != 0 {
		t.Errorf("rebuilt unchanged source: %g allocations", allocs)
	}
	b.Move(2, 0)
	b.Insert("尾")
	b.Move(0, 0)
	b.Erase(false)
	if got := b.Text(); got != "β\n猫🌊!\n尾" {
		t.Fatal(got)
	}
	b.Undo()
	b.Undo()
	if b.Text() != first || first != "αβ\n猫🌊!\n" {
		t.Fatal("history or retained snapshot changed")
	}
	b.Redo()
	if got := b.Text(); got != first+"尾" {
		t.Fatal(got)
	}
	b.Move(2, 1)
	b.Insert("\n")
	b.Insert("z")
	if got := b.Text(); got != first+"尾\nz" {
		t.Fatal(got)
	}
}

func TestHistoryReleasesDiscardedSnapshots(t *testing.T) {
	checkReleased := func(stack string, s snapshot) {
		t.Helper()
		if s.lines != nil || s.oldLine != "" || s.points != nil || s.bookmarks != nil || s.shifts != nil {
			t.Errorf("%s still references a discarded snapshot", stack)
		}
	}

	const mark BookmarkID = 1
	b := New("世界")
	b.SetBookmark(mark)
	b.ToggleBreakpoint()
	// Keep the backing array observable even when the oldest entry is evicted.
	slots := make([]snapshot, historyLimit+1)
	b.undo = slots[:0]
	for range historyLimit + 1 {
		b.Insert("λ\n")
	}
	checkReleased("eviction", slots[0])
	if len(b.undo) != historyLimit {
		t.Fatalf("got %d undo steps, want %d", len(b.undo), historyLimit)
	}

	b.Undo()
	checkReleased("undo", slots[historyLimit])
	for range historyLimit - 1 {
		b.Undo()
	}
	if b.CanUndo() || b.Text() != "λ\n世界" || b.Row() != 1 || b.Col() != 0 ||
		!b.Marked(2) || b.BookmarkLine(mark) != 2 {
		t.Fatal("undo lost the oldest available text, cursor or markers")
	}

	redo := b.redo
	b.Redo()
	checkReleased("redo", redo[len(redo)-1])
	if b.Text() != "λ\nλ\n世界" || b.Row() != 2 || !b.Marked(3) || b.BookmarkLine(mark) != 3 {
		t.Fatal("redo lost text, cursor or markers")
	}
	b.Insert("新")
	if b.CanRedo() || b.Text() != "λ\nλ\n新世界" {
		t.Fatal("new edit did not replace the redo branch")
	}
	for _, slot := range b.redo[:cap(b.redo)] {
		checkReleased("branch", slot)
	}
}

func TestHistoryAfterRepeatedEviction(t *testing.T) {
	b := New("first\nlast")
	b.Move(1, 0)
	for range 2 * historyLimit {
		b.Insert("λ")
	}
	check := func(edits int) {
		t.Helper()
		if b.Text() != "first\n"+strings.Repeat("λ", edits)+"last" || b.Row() != 1 || b.Col() != edits {
			t.Fatalf("lost revision after %d inserts", edits)
		}
	}
	for i := 2 * historyLimit; i > historyLimit; i-- {
		check(i)
		b.Undo()
	}
	check(historyLimit)
	for i := historyLimit; i < 2*historyLimit; i++ {
		b.Redo()
		check(i + 1)
	}
}

func TestFindAndFormat(t *testing.T) {
	b := New("package main\nfunc main(){println(1)}")
	if err := b.Find("println"); err != nil {
		t.Fatal(err)
	}
	if b.Row() != 1 || b.Col() != 12 {
		t.Fatal(b.Row(), b.Col())
	}
	if err := b.Find("package"); err != nil || b.Row() != 0 {
		t.Fatal("search did not wrap", err)
	}
	before := b.Text()
	if err := b.Format(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(b.Text(), "func main() {") {
		t.Fatal(b.Text())
	}
	b.Undo()
	if b.Text() != before {
		t.Fatal("formatter lost original text")
	}
}

func FuzzBuffer(f *testing.F) {
	f.Add("abc\n世界", []byte{2, 1, 0, 3, 0, 4, 6, 7, 5})
	f.Fuzz(func(t *testing.T, src string, ops []byte) {
		if !utf8.ValidString(src) || len(src) > 4096 || len(ops) > 256 {
			t.Skip()
		}
		b := New(src)
		for _, op := range ops {
			switch op % 18 {
			case 0:
				b.Insert("λ\n字")
			case 1:
				b.Erase(true)
			case 2:
				b.Erase(false)
			case 3:
				b.Horizontal(-1)
			case 4:
				b.Horizontal(1)
			case 5:
				b.ToggleBreakpoint()
			case 6:
				b.Undo()
			case 7:
				b.Redo()
			case 8:
				b.Move(int(op), int(op))
			case 9:
				b.DeleteWord(-1)
			case 10:
				b.DeleteWord(1)
			case 11:
				b.DeleteLines()
			case 12:
				// Bound repeated doubling of a selected range.
				if len(b.Text()) < 8192 {
					b.Duplicate()
				}
			case 13:
				b.Indent(op < 128)
			case 14:
				b.SelectFrom(Position{int(op) / 16, int(op) % 16})
			case 15:
				b.MatchBracket()
			case 16:
				b.Newline()
			case 17:
				b.TypeBrace()
			}
			if got, want := b.Text(), strings.Join(b.lines, "\n"); got != want {
				t.Fatalf("source %q, want %q", got, want)
			}
			if b.Row() < 0 || b.Row() >= b.Len() || b.Col() < 0 || b.Col() > b.Length() {
				t.Fatal("cursor left document")
			}
			for _, line := range b.Breakpoints() {
				if line < 1 || line > b.Len() {
					t.Fatal("breakpoint left document")
				}
			}
		}
	})
}

func TestBreakpointHistory(t *testing.T) {
	b := New("one\ntwo\n")
	b.Insert("// header\n")
	b.Move(2, 0)
	b.Insert("x")
	b.ToggleBreakpoint()
	frozen := b.Breakpoints()
	b.Undo()
	if !b.Marked(3) {
		t.Fatal("undo discarded a later breakpoint")
	}
	b.Undo()
	if !b.Marked(2) {
		t.Fatal("undo failed to move breakpoint with original line")
	}
	b.Move(1, 0)
	b.ToggleBreakpoint()
	b.Redo()
	b.Redo()
	if len(b.Breakpoints()) != 0 || !slices.Equal(frozen, []int{3}) {
		t.Fatal(b.Breakpoints(), frozen)
	}
	b.Move(0, 0)
	b.Insert("new\n")
	b.Move(0, 0)
	b.ToggleBreakpoint()
	b.Undo()
	if len(b.Breakpoints()) != 0 {
		t.Fatal("orphan breakpoint")
	}
	b.Redo()
	if !b.Marked(1) {
		t.Fatal("breakpoint did not return with inserted line")
	}
}

func TestBreakpointOnJoinedLines(t *testing.T) {
	b := New("first\nsecond")
	b.Move(1, 0)
	b.ToggleBreakpoint()
	b.Erase(true)
	if !b.Marked(1) {
		t.Fatal("join discarded breakpoint")
	}
	b.ToggleBreakpoint()
	b.Undo()
	if len(b.Breakpoints()) != 0 {
		t.Fatal("undo restored a cleared breakpoint", b.Breakpoints())
	}
	b.ToggleBreakpoint()
	b.Redo()
	if !b.Marked(1) {
		t.Fatal("redo dropped the breakpoint")
	}
}

package editor

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSingleLineHistory(t *testing.T) {
	b := New(strings.Repeat("var x = 0\n", 50000))
	for i := range historyLimit {
		b.Move(i, 0)
		b.Insert("界")
	}
	for _, step := range b.undo {
		if len(step.lines) > 1 {
			t.Fatalf("single-line edit retained %d lines", len(step.lines))
		}
	}
	for i := historyLimit - 1; i >= 0; i-- {
		b.Undo()
		if b.Line(i) != "var x = 0" || b.Row() != i || b.Col() != 0 {
			t.Fatalf("undo lost row %d", i)
		}
	}
	for i := range historyLimit {
		b.Redo()
		if b.Line(i) != "界var x = 0" {
			t.Fatalf("redo lost row %d", i)
		}
	}
}

// Keep independent full-text revisions as the oracle for a mix of structural
// and single-line changes. Cursor movement after an edit changes the position
// restored by redo, but must never change which row is undone.
func TestMixedHistory(t *testing.T) {
	type revision struct {
		text     string
		row, col int
	}
	b := New("αβ\n🙂\n")
	current := func() revision { return revision{b.Text(), b.Row(), b.Col()} }
	var undo, redo []revision
	rng := rand.New(rand.NewPCG(17, 279))
	for step := range 2500 {
		row := rng.IntN(b.Len())
		b.Move(row, rng.IntN(utf8.RuneCountInString(b.Line(row))+1))
		before := current()
		action := rng.IntN(10)
		if action < 4 {
			from, to := &undo, &redo
			if action == 0 {
				from, to = to, from
			}
			want := before
			if n := len(*from); n > 0 {
				*to = append(*to, before)
				want = (*from)[n-1]
				*from = (*from)[:n-1]
			}
			if action == 0 {
				b.Redo()
			} else {
				b.Undo()
			}
			if got := current(); got != want {
				t.Fatalf("step %d: got %+v, want %+v", step, got, want)
			}
		} else {
			version := b.Version()
			switch action {
			case 4:
				b.Erase(true)
			case 5:
				b.Erase(false)
			case 6:
				b.Insert("π\n次")
			case 7:
				b.SelectFrom(Position{row, 0})
				b.Insert("新")
			default:
				b.Insert("🙂")
			}
			if b.Version() != version {
				undo = append(undo, before)
				if len(undo) > historyLimit {
					undo = undo[1:]
				}
				redo = nil
			}
		}
		if b.CanUndo() != (len(undo) > 0) || b.CanRedo() != (len(redo) > 0) {
			t.Fatalf("step %d: history lengths diverged", step)
		}
	}
}

package editor

import (
	"strings"
	"testing"
)

func TestMatchingBracket(t *testing.T) {
	src := "π{ // } \n\tf[T]( []int{1,2}, \"\\\"}\", '}', /* } */ " + "`" + "}\n)" + "`" + " )\n}"
	for _, tc := range []struct {
		src          string
		start, other Position
	}{
		{src, Position{0, 1}, Position{3, 0}},
		{src, Position{1, 2}, Position{1, 4}},
		{"f([])", Position{0, 2}, Position{0, 3}},
		{"func f() {\n f(\n)", Position{1, 2}, Position{2, 0}},
		{"//line x:23\nπ(\n)", Position{1, 1}, Position{2, 0}},
	} {
		b := New(tc.src)
		b.Move(tc.start.Row, tc.start.Col)
		for _, want := range []Position{tc.other, tc.start} {
			if !b.MatchBracket() || b.Anchor() != want || b.CanUndo() {
				t.Fatal(tc, b.Anchor())
			}
		}
	}
	for _, src := range []string{"([)]", "(]", "{", "// ()", "'('", "\"(\"", "x"} {
		b := New(src)
		b.Move(0, strings.Index(src, "("))
		b.SelectFrom(Position{0, b.Length()})
		old := b.Selection()
		if b.MatchBracket() || b.Selection() != old || b.CanUndo() {
			t.Fatal(src)
		}
	}
}

func BenchmarkMatchingBracket(b *testing.B) {
	d := New("{\n" + strings.Repeat("π[T](a) // }\n", 50000) + "}")
	b.ReportAllocs()
	for b.Loop() {
		if !d.MatchBracket() {
			b.Fatal("no match")
		}
	}
}

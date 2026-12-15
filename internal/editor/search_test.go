package editor

import (
	"slices"
	"testing"
)

func TestLiteralRanges(t *testing.T) {
	for _, tc := range []struct {
		fold, whole bool
		want        []string
	}{
		{false, false, []string{"k", "k", "k", "k", "k"}},
		{false, true, []string{"k"}},
		{true, false, []string{"K", "k", "K", "k", "k", "k", "k"}},
		{true, true, []string{"K", "k", "K"}},
	} {
		var got []string
		for m := range Literal("k", tc.fold, tc.whole).Matches(2, "\tK k K αk k_ k３ ko") {
			got = append(got, m.Text)
			if m.Text == "K" && (m.Start != (Position{2, 1}) || m.End.Col != 2) {
				t.Fatal(m)
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Fatal(tc, got)
		}
	}
	hits := slices.Collect(Literal("aa", false, false).Matches(0, "aaa"))
	if len(hits) != 2 || hits[1].Start.Col != 1 {
		t.Fatal(hits)
	}
	b := New("aaa")
	if b.ReplaceMatches(hits, "x") || b.CanUndo() {
		t.Fatal("accepted overlapping ranges")
	}
	b.ReplaceAll("aa", "x")
	if b.Text() != "xa" {
		t.Fatal(b.Text())
	}
	b.Undo()
	if b.Text() != "aaa" {
		t.Fatal(b.Text())
	}
}

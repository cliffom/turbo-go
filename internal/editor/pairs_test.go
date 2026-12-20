package editor

import "testing"

func TestTypePairs(t *testing.T) {
	for _, pair := range []string{"()", "[]", "{}", "\"\"", "''", "``"} {
		b := New("界")
		b.Move(0, 1)
		b.TypeRune(rune(pair[0]))
		if b.Text() != "界"+pair || b.Col() != 2 {
			t.Fatal(b.Text(), b.Col())
		}
		b.TypeRune(rune(pair[1]))
		if b.Text() != "界"+pair || b.Col() != 3 {
			t.Fatal(b.Text(), b.Col())
		}
		b.Undo()
		if b.Text() != "界" || b.Col() != 1 {
			t.Fatal(b.Text())
		}
	}
}

func TestPairContext(t *testing.T) {
	for _, src := range []string{"// ", "/*\n", "\"abc", "'", "`raw\n", "/* outer /* "} {
		b := New(src)
		b.Move(b.Len()-1, len(src))
		b.TypeRune('(')
		if b.Text() != src+"(" {
			t.Fatal(b.Text())
		}
	}
	b := New("")
	for _, r := range `f(["a\"("])` {
		b.TypeRune(r)
	}
	if b.Text() != `f(["a\"("])` || b.Col() != b.Length() {
		t.Fatal(b.Text(), b.Col())
	}
	b.Insert("([")
	if b.Text() != `f(["a\"("])([` {
		t.Fatal(b.Text())
	}
}

func TestPairAfterEarlierEdit(t *testing.T) {
	b := New("//\n")
	b.Move(1, 0)
	b.TypeRune('(')
	b.Undo()
	b.Move(0, 2)
	b.Erase(true)
	b.Insert("*")
	b.Move(1, 0)
	b.TypeRune('(')
	if b.Text() != "/*\n(" {
		t.Fatal(b.Text())
	}
}

func TestPairedBlock(t *testing.T) {
	b := New("")
	b.TypeRune('{')
	b.Newline()
	b.TypeRune('}')
	if b.Text() != "{\n}" || b.Col() != 1 {
		t.Fatal(b.Text(), b.Col())
	}
}

func TestSplitBracePair(t *testing.T) {
	b := New("\tif ok {}")
	b.Move(0, 8)
	b.Newline()
	if b.Text() != "\tif ok {\n\t\t\n\t}" || b.Row() != 1 || b.Col() != 2 {
		t.Fatal(b.Text(), b.Row(), b.Col())
	}
	b.Undo()
	if b.Text() != "\tif ok {}" || b.Col() != 8 {
		t.Fatal(b.Text(), b.Col())
	}
	b.Redo()
	b.TypeRune('}')
	if b.Text() != "\tif ok {\n\t}" || b.Row() != 1 || b.Col() != 2 {
		t.Fatal(b.Text(), b.Row(), b.Col())
	}
}

func BenchmarkSplitBracePair(b *testing.B) {
	buf := New("\tif ok {}")
	buf.Move(0, 8)
	b.ReportAllocs()
	for b.Loop() {
		buf.Newline()
		buf.Undo()
	}
}

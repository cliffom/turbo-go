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

func TestRepairMissingInnerBrace(t *testing.T) {
	const src = "func f() {\nif ok {\n\t\n}"
	b := New(src)
	b.Move(2, 1)
	b.TypeRune('}')
	if b.Text() != "func f() {\nif ok {\n}\n}" || b.Row() != 2 || b.Col() != 1 {
		t.Fatalf("repair: %q at %d,%d", b.Text(), b.Row(), b.Col())
	}
	b.Undo()
	if b.Text() != src || b.Col() != 1 {
		t.Fatal(b.Text(), b.Col())
	}
}

func TestCloseSplitAfterBody(t *testing.T) {
	b := New("func f() {}")
	b.Move(0, 10)
	b.Newline()
	b.Insert("return")
	b.Newline()
	b.TypeRune('}')
	if b.Text() != "func f() {\n\treturn\n}" {
		t.Fatal(b.Text())
	}
}

func BenchmarkCloseSplitBlock(b *testing.B) {
	buf := New("func f() {}")
	buf.Move(0, 10)
	buf.Newline()
	b.ReportAllocs()
	for b.Loop() {
		buf.TypeRune('}')
		buf.Undo()
	}
}

func TestSplitCloserAfterImport(t *testing.T) {
	b := New("package p\n\nfunc f() {}")
	b.Move(2, 10)
	b.Newline()
	b.Insert("fmt.Pr")
	name := Edit{Position{3, 5}, Position{3, 7}, "Print"}
	imp := Edit{Position{1, 0}, Position{1, 0}, "\nimport \"fmt\"\n"}
	if !b.ApplyCompletion(name, []Edit{imp}, true) {
		t.Fatal("completion failed")
	}
	b.TypeRune(')')
	b.Newline()
	b.TypeRune('}')
	if b.Text() != "package p\n\nimport \"fmt\"\n\nfunc f() {\n\tfmt.Print()\n}" {
		t.Fatal(b.Text())
	}
}

func TestNestedSplitClosers(t *testing.T) {
	b := New("func f() {}")
	b.Move(0, 10)
	b.Newline()
	b.Insert("if ok ")
	b.TypeRune('{')
	b.Newline()
	b.TypeRune('}')
	b.Newline()
	b.TypeRune('}')
	if b.Text() != "func f() {\n\tif ok {\n\t}\n}" {
		t.Fatal(b.Text())
	}
	b.Undo()
	b.TypeRune('}')
	if b.Text() != "func f() {\n\tif ok {\n\t}\n}" {
		t.Fatal(b.Text())
	}
}

func TestMissingBraceOnSplitOpenerLine(t *testing.T) {
	b := New("func f() {}")
	b.Move(0, 10)
	b.Newline()
	b.Move(0, 10)
	b.Insert(" if ok {")
	b.Move(1, 1)
	b.TypeRune('}')
	if b.Text() != "func f() { if ok {\n}\n}" {
		t.Fatal(b.Text())
	}
}

func TestSplitAfterRename(t *testing.T) {
	b := New("func f() {}")
	b.Move(0, 10)
	b.Newline()
	b.Move(0, 6)
	b.Insert("oo")
	b.Move(1, 1)
	b.TypeRune('}')
	if b.Text() != "func foo() {\n}" {
		t.Fatal(b.Text())
	}
}

func TestSplitAfterChangingLiteral(t *testing.T) {
	b := New("if s == \"\" {}")
	b.Move(0, 12)
	b.Newline()
	b.Move(0, 9)
	b.TypeRune('{')
	b.Move(1, 1)
	b.TypeRune('}')
	if b.Text() != "if s == \"{\" {\n}" {
		t.Fatal(b.Text())
	}
}

func TestSplitAfterWrappingSignature(t *testing.T) {
	b := New("func f() {}")
	b.Move(0, 10)
	b.Newline()
	b.Move(0, 7)
	b.Newline()
	b.Move(2, 1)
	b.TypeRune('}')
	if b.Text() != "func f(\n) {\n}" {
		t.Fatal(b.Text())
	}
	b.Undo()
	b.Undo()
	b.Move(1, 1)
	b.TypeRune('}')
	if b.Text() != "func f() {\n}" {
		t.Fatal(b.Text())
	}
}

func TestSplitAfterReindent(t *testing.T) {
	b := New("if ok {} // keep")
	b.Move(0, 7)
	b.Newline()
	b.Move(0, 0)
	b.Indent(false)
	b.Move(1, 1)
	b.TypeRune('}')
	if b.Text() != "\tif ok {\n\t} // keep" || b.Col() != 2 {
		t.Fatal(b.Text(), b.Col())
	}
	b.Undo()
	if b.Text() != "\tif ok {\n\t\n} // keep" {
		t.Fatal(b.Text())
	}
}

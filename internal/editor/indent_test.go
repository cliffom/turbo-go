package editor

import "testing"

func TestIndentEmptyFinalLine(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		const src = "\ta\n\t"
		b := New(src)
		a, z := Position{}, Position{1, 1}
		if reverse {
			a, z = z, a
		}
		b.Move(z.Row, z.Col)
		b.SelectFrom(a)
		b.Indent(true)
		b.Indent(true) // A no-op must keep the same block.
		b.Indent(false)
		if b.Text() != src || b.Selection() != src || b.Anchor() != a {
			t.Fatalf("reverse=%v: got %q, anchor %v", reverse, b.Text(), b.Anchor())
		}
		b.Undo()
		if b.Text() != "a\n" {
			t.Fatal(b.Text())
		}
		// A fresh selection ending at column zero excludes the last line.
		b.Move(1, 0)
		b.SelectFrom(Position{})
		b.Indent(false)
		if b.Text() != "\ta\n" {
			t.Fatal(b.Text())
		}
	}
}

func TestIndentBlock(t *testing.T) {
	for _, reverse := range []bool{false, true} {
		b := New("\tab\n  c\n\nlast")
		b.Move(1, 0)
		b.ToggleBreakpoint()
		b.SetBookmark(1)
		a, z := Position{0, 2}, Position{3, 0}
		if reverse {
			a, z = z, a
		}
		b.Move(z.Row, z.Col)
		b.SelectFrom(a)
		b.Indent(false)
		if b.Selection() != "\t\tab\n\t  c\n\t\n" || (b.Row() == 0) != reverse {
			t.Fatal(b.Selection(), b.Row())
		}
		b.Indent(true)
		b.Indent(true)
		if b.Text() != "ab\nc\n\nlast" || !b.Marked(2) || b.BookmarkLine(1) != 2 {
			t.Fatal(b.snapshot)
		}
		b.Indent(true)
		b.Undo()
		if b.Text() != "\tab\n  c\n\nlast" {
			t.Fatal(b.Text())
		}
		b.Redo()
		if b.Text() != "ab\nc\n\nlast" {
			t.Fatal(b.Text())
		}
	}
}

func TestBlockIndentation(t *testing.T) {
	for _, tc := range []struct{ source, indent string }{
		{"\tif ok {   ", "\t\t"},
		{"if ok { // }", "\t"},
		{"if ok { /* ... */", "\t"},
		{"  x := '{'", "  "},
		{"  // {", "  "},
		{"  /*\n  {", "  "},
		{"print(\"{", ""},
		{"s := " + "`" + "\n{", ""},
		{"\tf()", "\t"},
	} {
		b := New(tc.source)
		b.Move(b.Len()-1, 999)
		b.Newline()
		if b.Line(b.Row()) != tc.indent {
			t.Errorf("%q -> %q", tc.source, b.Text())
		}
	}
	b := New("func f(){\n  if ok { // {\n   \t")
	b.Move(2, 4)
	b.TypeBrace()
	if b.Line(2) != "  }" {
		t.Fatal(b.Text())
	}
	b.Undo()
	if b.Line(2) != "   \t" {
		t.Fatal(b.Text())
	}
	b.Insert("}")
	if b.Line(2) != "   \t}" {
		t.Fatal("changed paste")
	}
	b = New("{\n/*\n\t")
	b.Move(2, 1)
	b.TypeBrace()
	if b.Line(2) != "\t}" {
		t.Fatal(b.Text())
	}
}

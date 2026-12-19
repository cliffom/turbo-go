package ide

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

// Each fixture lists exactly the names expected to receive each color,
// in source order. Extra colored fields or qualifiers fail the comparison.
func TestSyntaxNames(t *testing.T) {
	for _, tc := range []struct{ src, types, calls string }{
		{`type document struct { saved project.Revision; *editor.Buffer }
func newDocument(path string) *document { return &document{Buffer: editor.New(path)} }
func (b *document) dirty() bool { return b.Text() != b.saved.Text }`,
			"document Revision Buffer string document document document bool", "newDocument New dirty Text"},
		{`type Box[T ~string | ~int] struct { items map[T][]*pkg.Item }
type Reader interface { Read(...byte) (n int, err error); io.Closer }
func Map[K, V any](b *Box[K], fn func(K) V) [size]V { return pkg.Apply[K, V](b, fn) }`,
			"Box T string int T Item Reader byte int error Closer K V any Box K K V V K V", "Read Map Apply"},
		{`import "example.org/pkg"
type ID uint64
var ch chan<- *ID
func f(v any) { _ = ID(int(v.(float64))); _ = make([]ID, n); _ = new(pkg.Item); _ = new(v)
switch v.(type) { case *ID, pkg.T, nil: use[ID](v) } }`,
			"ID uint64 ID any ID int float64 ID Item ID T ID", "f make new new use"},
		{`func Run[T any](callbacks []func(), i int, b Box) { callbacks[i](); callbacks[0](); use[T](); _ = T(i); _ = new(b.saved) }`, "T any int Box T T", "Run use new"},
		{`type Box[E any] struct{}
func (b *Box[T]) Reset() { _ = new(T); reset[T](); _ = new(b) }
func other(T int, callbacks []func()) { callbacks[T](); _ = new(T) }`,
			"Box E any Box T T T int", "Reset new reset new other new"},
		{`func (Pair[K, V]) Copy() { clone[K](); clone[V](); _ = new(V) }`,
			"Pair K V K V V", "Copy clone clone new"},
		{"//line other.go:300\ntype 名 struct{ 値 string }\nfunc 読む(値 *名) { 値.呼ぶ(", "名 string 名", "読む 呼ぶ"},
	} {
		src := "package p\n" + tc.src
		names := make(map[int]span)
		highlightNames(t.Context(), src, names)
		var types, calls []string
		for i := range src {
			s, ok := names[i]
			if !ok {
				continue
			}
			switch s.role {
			case typeName:
				types = append(types, src[i:s.end])
			case callName:
				calls = append(calls, src[i:s.end])
			default:
				t.Fatalf("unexpected role %d", s.role)
			}
		}
		if strings.Join(types, " ") != tc.types || strings.Join(calls, " ") != tc.calls {
			t.Errorf("%s\ntypes %v, calls %v", src, types, calls)
		}
	}
}

func TestSyntaxIncomplete(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	src := "var π = 42 // f()\n/* [\n] */ \"()\" '}' `{\n}`\n([)]"
	d := newDocument("", src)
	colors := a.sourceColors(d, true)
	for part, kind := range map[string]role{"var": keyword, "42": numeric, "//": comment, "/*": comment, "] */": comment, "\"()": literal, "'}'": literal, "`{": literal, "}`": literal} {
		if colors.spans[strings.Index(src, part)].role != kind {
			t.Errorf("missing %q", part)
		}
	}
	if pairs := d.syntax.pairs; len(pairs) != 0 {
		t.Fatal("unexpected pairs", pairs)
	}
}

func TestSyntaxRescanAtScrollOffset(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	for _, tc := range []struct {
		text string
		want role
	}{
		{"/*\n界()\t*/", comment},
		{"`\n界()\t`", literal},
		{"x\n界()\t", bracketMatch},
		{"/*\n界()\t", comment},
	} {
		// The opening delimiter is above the viewport. Only the plain
		// expression should have a bracket partner after each rescan.
		d.ReplaceText(tc.text + strings.Repeat("\n", 30))
		d.Move(1, 1)
		d.top = 1
		a.draw()
		if _, st, _ := a.screen.Get(defaultSourceX+3, 2); st != a.palette[tc.want] {
			t.Fatalf("wrong continuation or bracket color for %q", tc.text)
		}
	}
}

func TestSyntaxShrinksAfterGradualEdits(t *testing.T) {
	var c syntaxCache
	const line = "var x = f(42)\n"
	for _, n := range []int{10000, 7500, 5000, 3000, 2000, 1000, 600, 400, 250, 150, 100} {
		c.scan(strings.Repeat(line, n), n+1)
		if len(c.pairs) != 2*n || len(c.spans) != 2*n || len(c.lines) != n {
			t.Fatalf("stale syntax after shrinking to %d lines", n)
		}
	}
	if c.peakBytes > syntaxShrinkFactor*len(c.source) {
		t.Fatal("small source still uses the large syntax cache")
	}
}

func TestBracketHighlight(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := newDocument("main.go", "{\n\t界π([]) // }\n}\n")
		a.add(d)
		check := func(x, y int, kind role) {
			t.Helper()
			a.draw()
			if _, st, _ := a.screen.Get(defaultSourceX+x, 2+y); st != a.palette[kind] {
				t.Fatalf("cell %d,%d wanted role %d, got %v\n%s", x, y, kind, st, screenText(a))
			}
		}
		check(0, 2, bracketMatch)
		d.Move(2, 0)
		check(0, 0, bracketMatch)
		d.Move(3, 0)
		check(0, 0, sourceText)
		d.Move(1, 3)
		check(10, 1, bracketMatch)
		check(7, 1, sourceText)
		d.Move(1, 4)
		check(9, 1, bracketMatch)
		check(10, 1, sourceText)
		d.Move(1, 7)
		check(7, 1, sourceText)
		press(a, tcell.KeyCtrlRightSq)
		check(10, 1, bracketMatch)
		// Delete the inner closer to break both enclosing pairs.
		d.Move(1, 5)
		d.Erase(false)
		d.Move(1, 3)
		check(9, 1, sourceText)
		d.Undo()
		d.Move(1, 3)
		check(10, 1, bracketMatch)
		d.Redo()
		d.Move(1, 3)
		check(9, 1, sourceText)
		d.Undo()
		d.Move(0, 0)
		check(0, 2, bracketMatch)
		press(a, tcell.KeyCtrlP, "os")
		check(0, 2, sourceText)
		press(a, tcell.KeyCtrlP, "os")
		check(0, 2, bracketMatch)
	}
}

func TestBracketLayers(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "()")
	a.add(d)
	check := func(want tcell.Style) {
		t.Helper()
		a.draw()
		if _, st, _ := a.screen.Get(defaultSourceX+1, 2); st != want {
			t.Fatalf("got %v, want %v\n%s", st, want, screenText(a))
		}
	}
	for _, p := range []palette{classicPalette(), limitedPalette()} {
		a.palette = p
		check(p[bracketMatch])
		d.problems = []lsp.Diagnostic{underlineProblem(1, 0, 1, 0, 2)}
		check(p[bracketMatch].Underline(tcell.UnderlineStyleCurly, p[diagnosticError].GetUnderlineColor()))
		d.problems = nil
		d.SelectFrom(editor.Position{Col: 2})
		check(p[selection])
		d.Move(0, 0)
		if err := d.Find("()"); err != nil {
			t.Fatal(err)
		}
		check(p[selectedMnemonic].Underline(true))
		d.Move(0, 0)
		a.paused = &debug.Stop{Path: d.path, Line: 1}
		check(p[execution])
		a.paused = nil
		press(a, tcell.KeyCtrlP)
		check(p[sourceText])
		press(a, tcell.KeyEsc)
	}
}

func TestLargeSyntaxRefresh(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("", "package p\nfunc first() {}\n//"+strings.Repeat("x", backgroundParseSize))
	a.add(d)
	d.Move(1, 10)
	waitNames := func() map[int]span {
		t.Helper()
		if wake := a.parsing.wakeup(); wake != nil {
			<-wake
			a.draw()
		}
		select {
		case names := <-a.parsing.done:
			return names
		case <-time.After(5 * time.Second):
			t.Fatal("parse timeout")
			return nil
		}
	}
	check := func(col int, kind role) {
		t.Helper()
		a.draw()
		if _, st, _ := a.screen.Get(defaultSourceX+col, 3); st != a.palette[kind] {
			t.Fatalf("column %d, expected role %d", col, kind)
		}
	}
	check(0, keyword)
	check(11, bracketMatch)
	old := waitNames()
	d.Move(1, 0)
	d.Insert("type second string\n")
	a.draw()
	a.finishParse(old)
	check(5, sourceText)
	a.finishParse(waitNames())
	check(5, typeName)
	if a.parsing.doc != nil {
		t.Fatal("cached draw started another parse")
	}
	d.Undo()
	a.draw()
	a.execute(cmdColors)
	if a.parsing.done != nil {
		a.finishParse(waitNames())
	}
	check(0, sourceText)
	a.execute(cmdColors)
	a.draw()
	a.finishParse(waitNames())
	check(5, callName)
}

func TestSyntaxFocusAndScrolling(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	back := a.current()
	back.ReplaceText("()")
	back.Move(0, 0)
	front := newDocument("second.go", "[]")
	a.add(front)
	press(a, tcell.KeyCtrlP, "wt")
	for _, d := range []*document{front, back} {
		a.raise(d)
		a.draw()
		if len(a.mouse.windows) != 2 {
			t.Fatal(screenText(a))
		}
		for _, v := range a.mouse.windows {
			want := sourceText
			if v.doc == d {
				want = bracketMatch
			}
			if _, st, _ := a.screen.Get(v.start+1, v.rect.Min.Y+1); st != a.palette[want] {
				t.Fatal("bracket focus did not follow window", screenText(a))
			}
		}
	}
	preview := newDocument("preview.go", strings.Repeat("a", 100)+"()")
	a.lang.preview = preview
	preview.Move(0, 101)
	a.draw()
	v := a.mouse.windows[0]
	if _, st, _ := a.screen.Get(v.start+100-v.left, v.rect.Min.Y+1); v.left == 0 || st != a.palette[bracketMatch] {
		t.Fatal("scrolled read-only source", screenText(a))
	}
	a.lang.preview = nil
	back.Move(0, 1)
	if !a.insertPaste("/* ) */\n(") {
		t.Fatal("paste")
	}
	back.Move(0, 0)
	if colors := a.sourceColors(back, true); colors.partner != noPartner {
		t.Fatal("stale match after paste")
	}
}

// Compare every rendered byte and bracket target with a cold scan. The
// line immediately below the edit and the far end must agree off screen too.
func checkSyntaxScan(t *testing.T, d *document, colors lineColors) {
	t.Helper()
	var full syntaxCache
	full.scan(d.Text(), d.Len())
	offset := 0
	for row := range d.Len() {
		spans, shift := colors.lexical(offset)
		line := d.Line(row)
		for i := 0; i <= len(line); i++ {
			pos := offset + i
			got, ok := spans[pos-shift]
			if ok {
				got.end += shift
			}
			if want := full.spans[pos]; got != want {
				t.Fatalf("row %d byte %d: span %+v, want %+v", row, i, got, want)
			}
			if i < len(line) && strings.IndexByte("()[]{}", line[i]) >= 0 {
				want, paired := full.pairs[pos]
				if !paired {
					want = noPartner
				}
				if got := d.syntax.partner(row, i); got != want {
					t.Fatalf("row %d byte %d: partner %d, want %d", row, i, got, want)
				}
			}
		}
		offset += len(line) + 1
	}
}

func TestLocalSyntaxScan(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	tail := strings.Repeat("// text 界\n", backgroundParseSize/10+1) + "println(1)\n}\n"
	for _, tc := range []struct {
		name, line, insert string
		local              bool
	}{
		{"identifier", "println(1)", "界", true},
		{"brackets", "println(1)", "f([]int{1}); ", true},
		{"quote", "var x = 3", "\"unfinished", true},
		{"comment", "var x = 4", "//", true},
		{"block", "println(1)", "/*", false},
		{"raw", "println(1)", "`", false},
		{"unbalanced", "println(1)", "]", false},
		{"paste", "println(1)", "var π=1\nprintln(π)\n", false},
		{"continued comment", "/* x\n */", "y", false},
		{"continued literal", "`text\n`", "y", false},
		{"long", "var a=0", strings.Repeat(" ", maxRescanLineBytes), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := newDocument("", "package p\nfunc f(){\n"+tc.line+"\n"+tail)
			a.sourceColors(d, true)
			d.Move(2, 0)
			d.Insert(tc.insert)
			colors := a.sourceColors(d, true)
			if (colors.edit != nil) != tc.local {
				t.Fatalf("wanted local scan = %v", tc.local)
			}
			checkSyntaxScan(t, d, colors)
			for _, change := range []func(){d.Undo, d.Redo, func() { d.Erase(true) }} {
				change()
				checkSyntaxScan(t, d, a.sourceColors(d, true))
			}
		})
	}
}

func TestSyntaxInvalidation(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("", "package p\nfunc f(){\nprintln(42)\nprintln(43)\n}\n"+strings.Repeat("// padding\n", 13000))
	a.sourceColors(d, true)
	d.Move(2, 0)
	d.Insert(" ")
	a.sourceColors(d, true)
	d.syntax.names = map[int]span{0: {1, callName}}
	d.Insert(" ")
	checkSyntaxScan(t, d, a.sourceColors(d, true))
	if d.syntax.edit == nil || d.syntax.names != nil {
		t.Fatal("expected a cumulative local scan without stale names")
	}
	d.Move(2, d.Length())
	d.Erase(false)
	checkSyntaxScan(t, d, a.sourceColors(d, true))
	d.Undo()
	a.sourceColors(d, true)
	if err := d.Format(); err != nil {
		t.Fatal(err)
	}
	checkSyntaxScan(t, d, a.sourceColors(d, true))
	d.Undo()
	checkSyntaxScan(t, d, a.sourceColors(d, true))
	d.ReplaceText("package p\n/*\n" + d.Text() + "*/\n")
	a.sourceColors(d, true)
	d.Move(3, 0)
	d.Insert("*/ ")
	checkSyntaxScan(t, d, a.sourceColors(d, true))
	d.ReplaceText("package p\nvar n = 2")
	a.sourceColors(d, true)
	if d.syntax.edit != nil || d.syntax.peakBytes != len(d.Text()) {
		t.Fatal("small source retained a large scan")
	}
}

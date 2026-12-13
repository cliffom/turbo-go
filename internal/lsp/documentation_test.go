package lsp

import (
	"slices"
	"strings"
	"testing"
)

func TestDocumentation(t *testing.T) {
	const raw = `func Read[T any](v []T)
Read uses [T], [log.Print] and [T]. Keep G[T], [T]byte and []byte.
    x := a[T]
[Guide]: https://example.org/

[log.Print]: file:///usr/lib/log.go#399,6
[T]: file:///a%20b/t.go#1,2`
	got, links := Documentation(raw, false)
	const want = `func Read[T any](v []T)
Read uses T, log.Print and T. Keep G[T], [T]byte and []byte.
    x := a[T]
[Guide]: https://example.org/`
	expected := []DocLink{{Label: "T", Path: "/a b/t.go", Position: Position{0, 1}}, {Label: "log.Print", Path: "/usr/lib/log.go", Position: Position{398, 5}}}
	if got != want || !slices.Equal(links, expected) {
		t.Fatal(got, links)
	}
	for _, uri := range []string{"file://remote/a.go#3,1", "file:///a.go#0,1", "file:///a.go#1", "file:///a.txt#1,1", "file:///a.go#1,-1"} {
		got, links = Documentation("func A()\nSee [Other].\n\n[Other]: "+uri, false)
		if got != "func A()\nSee [Other]." || len(links) > 0 {
			t.Fatal(got, links)
		}
	}
}

func TestCompletionReferences(t *testing.T) {
	doc, links := Documentation("func Fatal(v ...any)\n[Print] then [os.Exit](1). Keep [3]int, G[T] and [Web](https://example.org).", true)
	if doc != "func Fatal(v ...any)\nPrint then os.Exit(1). Keep [3]int, G[T] and [Web](https://example.org)." || len(links) != 2 || links[0].Label != "Print" || links[1].Label != "os.Exit" {
		t.Fatal(doc, links)
	}
	for _, expr := range []string{"lg.Fat", "lg.\n\tFat", "lg. /* comment */\n\t", "lg."} {
		prefix := "package p\nimport lg \"log\"\nfunc f(){ " + expr
		f := File{Text: prefix + " }"}
		cursor := sourceEnd(prefix)
		if pos, ok := completionQualifier(f, cursor); !ok || pos != (Position{2, 10}) {
			t.Errorf("%q: got qualifier at %v, ok=%t", expr, pos, ok)
		}
	}
}

func TestImportPathAt(t *testing.T) {
	const prefix = "package main\nimport (\n\t\"example.com/widget/v2\"\n\t/* 🙂 */ "
	f := File{Text: prefix + "alias \"example.com/other/v3\"\n)\nfunc main(){ alias.Fet }"}
	for _, tt := range []struct {
		pos  Position
		want string
	}{
		{Position{2, 1}, "example.com/widget/v2"},
		{sourceEnd(prefix), "example.com/other/v3"},
		{Position{5, 13}, ""},
		{Position{99, 0}, ""},
	} {
		if got := importPathAt(f, tt.pos); got != tt.want {
			t.Errorf("import at %v: got %q, want %q", tt.pos, got, tt.want)
		}
	}
}

func sourceEnd(prefix string) Position {
	line := prefix[strings.LastIndex(prefix, "\n")+1:]
	return At(strings.Count(prefix, "\n"), len([]rune(line)), line)
}

func TestReceiverPosition(t *testing.T) {
	for _, expr := range []string{`strings.NewReader("🙂")`, "readers[0]", "r", "对象.Reader"} {
		receiver := "package p\nfunc f(){ " + expr
		for _, suffix := range []string{".", ".Si", ".\n\tSi", " /* comment */ .Si"} {
			prefix := receiver + suffix
			if got := receiverPosition(File{Text: prefix}, sourceEnd(prefix)); got != sourceEnd(receiver) {
				t.Errorf("%q: got %v, want %v", prefix, got, sourceEnd(receiver))
			}
		}
	}
}

func TestHoverPosition(t *testing.T) {
	for _, tt := range []struct{ src, want string }{
		{"log.Fatal(|", "Fatal"},
		{"log.Fatal(|)", "Fatal"},
		{"logger.Printf(  |)", "Printf"},
		{"f(g(|))", "g"},
		{"helper(\n  |)", "helper"},
		{"_ = \"🙂\"; pkg.Δelta[int,string](|)", "Δelta"},
		{"Generic[int](|)", "Generic"},
		{"f(|arg)", ""},
		{"f(ar|g)", ""},
		{"// log.Fatal(|", ""},
		{"s := \"log.Fatal(|\"", ""},
		{"if (|) {}", ""},
	} {
		src := "package p\nfunc main(){ " + tt.src + "\n}"
		before, after, _ := strings.Cut(src, "|")
		cursor := sourceEnd(before)
		want := cursor
		if tt.want != "" {
			want = sourceEnd(before[:strings.LastIndex(before, tt.want)])
		}
		if got := hoverPosition(File{Text: before + after}, cursor); got != want {
			t.Errorf("%s: got %v want %v", tt.src, got, want)
		}
	}
}

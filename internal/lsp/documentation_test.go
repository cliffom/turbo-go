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
	if doc != "func Fatal(v ...any)\nPrint then os.Exit(1). Keep [3]int, G[T] and [Web](https://example.org)." || len(links) != 2 || links[0].Symbol != "Print" || links[1].Symbol != "os.Exit" {
		t.Fatal(doc, links)
	}
	f := File{Text: "package p\nimport lg \"log\"\nfunc f(){ lg.Fat }"}
	if target := completionSymbol(f, Position{2, 16}, "Print"); target != "log.Print" {
		t.Fatal(target)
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
		pos := func(prefix string) Position {
			line := prefix[strings.LastIndex(prefix, "\n")+1:]
			return At(strings.Count(prefix, "\n"), len([]rune(line)), line)
		}
		cursor := pos(before)
		want := cursor
		if tt.want != "" {
			want = pos(before[:strings.LastIndex(before, tt.want)])
		}
		if got := hoverPosition(File{Text: before + after}, cursor); got != want {
			t.Errorf("%s: got %v want %v", tt.src, got, want)
		}
	}
}

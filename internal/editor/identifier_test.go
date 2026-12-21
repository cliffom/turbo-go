package editor

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestIdentifierContext(t *testing.T) {
	for _, tc := range []struct {
		src      string
		eligible bool
	}{
		{"func hel|", false}, {"var hel|", false}, {"const hel|", false}, {"type hel|", false}, {"hel|", true},
		{"package p\nfunc f(args ...Cus|) {}", true},
		{"package hel|", false}, {"package p\nfunc hel|", false}, {"package p\nfunc (r T) hel|()", false},
		{"package p\nvar (\nhel| int\n)", false}, {"package p\nconst hel|=1", false}, {"package p\ntype hel| struct{}", false},
		{"package p\nimport hel| \"fmt\"", false}, {"package p\nfunc f(hel| int) {}", false}, {"package p\ntype T struct{hel| int}", false},
		{"package p\nfunc f(){x, hel| := 1,2}", false}, {"package p\nfunc f(){for hel| := range xs{}}", false},
		{"// hel|", false}, {"/* multi\nhel|", false}, {"`raw\nhel|", false}, {"\"hel|", false}, {"'hel|'", false},
		{"return|", false}, {"123x|", false}, {"hello|world", false}, {"fmt.Hel|", false},
		{"package p\nfunc f(){\nhel|\n}", true}, {"package p\nfunc f(){foo(hel|", true}, {"package p\nvar x hel|", true},
		{"package p\nfunc f(){return hel|}", true}, {"package p\nfunc f(){ /* done */ 世界_9|}", true},
	} {
		left, right, _ := strings.Cut(tc.src, "|")
		b := New(left + right)
		b.Move(strings.Count(left, "\n"), utf8.RuneCountInString(left[strings.LastIndex(left, "\n")+1:]))
		name := b.IdentifierPrefix()
		off, ok := b.IdentifierOffset(name)
		if got := name != "" && ok && !DeclarationName(t.Context(), b.Text(), off); got != tc.eligible {
			t.Errorf("%q eligible=%v", tc.src, got)
		}
	}
}

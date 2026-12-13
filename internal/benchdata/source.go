// Package benchdata generates matching inputs for editor and IDE benchmarks.
package benchdata

import "strings"

// Source is a named, in-memory Go document.
type Source struct {
	Name string
	Text string
}

// Sources covers short lines and a single long string literal.
func Sources() []Source {
	return []Source{
		{"100", ShortLines(100)},
		{"10000", ShortLines(10000)},
		{"50000", ShortLines(50000)},
		{"LongLine", "package main; var _ = \"" + strings.Repeat("Go界", 16384) + "\""},
	}
}

// ShortLines builds a Go file with exactly n lines, including the package line.
func ShortLines(n int) string {
	lines := [...]string{"var _ = 42 // value", "/* multiple lines", "\tcomment */", "var _ = \"café 界\""}
	var src strings.Builder
	src.WriteString("package main")
	for i := 1; i < n; i++ {
		src.WriteByte('\n')
		src.WriteString(lines[(i-1)%len(lines)])
	}
	return src.String()
}

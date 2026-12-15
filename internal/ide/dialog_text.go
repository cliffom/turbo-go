package ide

import (
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
)

// Return the byte offset of the first difference. Round to whole display
// cells when clipping, even when the difference is inside a grapheme.
func commonStart(a, b string) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

// Keep a few cells of context before the difference, then show as much
// of the change as fits. Paths also reserve space for the filename suffix.
func excerpt(s string, at, width int, path bool) string {
	if widthOf(s) <= width {
		return s
	}
	if width < 5 {
		return shortName(s, width)
	}
	g := uniseg.NewGraphemes(s)
	start, cells := 0, 0
	for g.Next() {
		_, end := g.Positions()
		if end > at {
			break
		}
		start = end
	}
	rest := s[start:]
	left := shortName(s[:start], max(width/3, width-widthOf(rest)))
	room := width - widthOf(left)
	if widthOf(rest) <= room {
		return left + rest
	}
	head := room - 1
	if path {
		head = max(2, room/2)
	}
	g = uniseg.NewGraphemes(rest)
	end := 0
	for g.Next() && cells+g.Width() <= head {
		cells += g.Width()
		_, end = g.Positions()
	}
	if path {
		return left + rest[:end] + shortName(rest[end:], room-cells)
	}
	return left + rest[:end] + "…"
}

// Compare the unabridged paths so entries sharing a filename or a long
// parent directory retain the part that distinguishes them.
func listPath(name string, width, count int, path func(int) string) string {
	if widthOf(name) <= width {
		return name
	}
	tail := strings.TrimPrefix(shortName(name, width), "…")
	shared := 0
	for i := range count {
		other := path(i)
		if other != name && strings.HasSuffix(other, tail) {
			shared = max(shared, commonStart(name, other))
		}
	}
	return excerpt(name, shared, width, true)
}

func replacementSummary(from, to string, width int) string {
	literal := func(value string) string {
		q := strconv.Quote(value)
		return q[1 : len(q)-1]
	}
	old := literal(from)
	if to == "" {
		return `Delete "` + excerpt(old, 0, width-9, false) + `"`
	}
	next := literal(to)
	at := commonStart(old, next)
	available := width - 7 // four quotes and the spaced arrow
	left := min(widthOf(old), max(available/2, available-widthOf(next)))
	return `"` + excerpt(old, at, left, false) + `" → "` + excerpt(next, at, available-left, false) + `"`
}

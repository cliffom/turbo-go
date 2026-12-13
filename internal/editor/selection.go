package editor

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Position names a zero-based row and rune column.
type Position struct{ Row, Col int }

// Anchor returns the fixed end of a selection or the cursor.
func (b *Buffer) Anchor() Position {
	if b.anchor != nil {
		return *b.anchor
	}
	return Position{b.row, b.col}
}

// SelectFrom extends a selection from a previous cursor to the current one.
func (b *Buffer) SelectFrom(p Position) {
	p.Row = max(0, min(p.Row, b.Len()-1))
	p.Col = max(0, min(p.Col, utf8.RuneCountInString(b.lines[p.Row])))
	b.anchor = &p
	b.match = 0
}

func (b *Buffer) bounds() (Position, Position) {
	a, c := b.Anchor(), Position{b.row, b.col}
	if a.Row > c.Row || a.Row == c.Row && a.Col > c.Col {
		return c, a
	}
	return a, c
}

// Selected reports whether a nonempty range is selected.
func (b *Buffer) Selected() bool { return b.Anchor() != (Position{b.row, b.col}) }

// Highlight returns the half-open rune range to paint and whether it is a
// selection. A search result alone never authorizes a destructive edit.
func (b *Buffer) Highlight(row int) (start, end int, selected bool) {
	if b.match > 0 && row == b.row {
		return b.col, b.col + b.match, false
	}
	a, z := b.bounds()
	if a == z || row < a.Row || row > z.Row {
		return 0, 0, false
	}
	if row == a.Row {
		start = a.Col
	}
	if row == z.Row {
		end = z.Col
	} else {
		end = utf8.RuneCountInString(b.lines[row]) + 1
	}
	return start, end, true
}

// Selection returns the selected text, including any line breaks.
func (b *Buffer) Selection() string {
	return b.rangeText(b.bounds())
}

func (b *Buffer) rangeText(a, z Position) string {
	if a == z {
		return ""
	}
	if a.Row == z.Row {
		return string([]rune(b.lines[a.Row])[a.Col:z.Col])
	}
	var out strings.Builder
	out.WriteString(string([]rune(b.lines[a.Row])[a.Col:]))
	for row := a.Row + 1; row < z.Row; row++ {
		out.WriteByte('\n')
		out.WriteString(b.lines[row])
	}
	out.WriteByte('\n')
	out.WriteString(string([]rune(b.lines[z.Row])[:z.Col]))
	return out.String()
}

func (b *Buffer) splice(text string) { b.replace(text, true) }

func (b *Buffer) replace(text string, record bool) {
	a, z := b.bounds()
	parts := strings.Split(text, "\n")
	parts[0] = string([]rune(b.lines[a.Row])[:a.Col]) + parts[0]
	n := len(parts) - 1
	col := utf8.RuneCountInString(parts[n])
	parts[n] += string([]rune(b.lines[z.Row])[z.Col:])
	if !slices.Equal(parts, b.lines[a.Row:z.Row+1]) {
		if record {
			b.record()
		}
		after := a.Row + 1
		if a.Col == 0 {
			after--
		}
		// A replacement can remove several complete lines at once. Keep marks
		// on surviving lines and leave removed marks in the undo snapshot.
		removed, added := z.Row-a.Row, n
		keepBoth := removed > 0 && a.Col > 0 && z.Col == 0
		if keepBoth && added > 0 {
			// The first and last lines both survive. Only interior lines
			// lose their identities when the replacement spans newlines.
			removed--
			added--
		}
		if removed > 0 || added > 0 {
			b.spliceLines(after, removed, added, keepBoth && n == 0)
		}
		b.lines = slices.Replace(b.lines, a.Row, z.Row+1, parts...)
	}
	b.Move(a.Row+n, col)
}

func (b *Buffer) spliceLines(after, removed, added int, joined bool) {
	b.shifts = append(b.shifts, lineShift{removed, added, joined, after})
	points := map[int]bool{}
	for line := range b.points {
		if joined && line == after+removed {
			points[after] = true
			continue
		}
		if line > after && line <= after+removed {
			continue
		}
		if line > after {
			line += added - removed
		}
		points[line] = true
	}
	b.points = points
}

// Search returns the next match at or after start without wrapping or moving.
func (b *Buffer) Search(q string, start Position) (Position, bool) {
	if q == "" {
		return Position{}, false
	}
	for row := start.Row; row < b.Len(); row++ {
		line := b.lines[row]
		col := 0
		if row == start.Row && start.Col > 0 {
			runes := []rune(line)
			col = start.Col
			if col > len(runes) {
				continue
			}
			line = string(runes[col:])
		}
		if i := strings.Index(line, q); i >= 0 {
			return Position{row, col + utf8.RuneCountInString(line[:i])}, true
		}
	}
	return Position{}, false
}

// ShowMatch moves to a search result without selecting it.
func (b *Buffer) ShowMatch(p Position, q string) {
	b.Move(p.Row, p.Col)
	b.match = utf8.RuneCountInString(q)
}

// ReplaceAll replaces single-line literals in a single history entry.
func (b *Buffer) ReplaceAll(q, replacement string) {
	if q == "" || q == replacement || strings.ContainsAny(q+replacement, "\n") {
		return
	}
	recorded := false
	for i, line := range b.lines {
		if strings.Contains(line, q) {
			if !recorded {
				b.record()
				recorded = true
			}
			b.lines[i] = strings.ReplaceAll(line, q, replacement)
		}
	}
	if recorded {
		b.Move(b.row, b.col)
	}
}

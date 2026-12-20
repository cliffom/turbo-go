package editor

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Position names a zero-based row and rune column.
type Position struct{ Row, Col int }

type selectionAnchor struct {
	Position
	// A block shift can empty the last line. Its endpoint then looks
	// identical to a fresh selection that stops just before that line.
	includeEmptyLast bool
}

// Anchor returns the fixed end of a selection or the cursor.
func (b *Buffer) Anchor() Position {
	if b.anchor != nil {
		return b.anchor.Position
	}
	return Position{b.row, b.col}
}

// SelectFrom extends a selection from a previous cursor to the current one.
func (b *Buffer) SelectFrom(p Position) {
	p.Row = max(0, min(p.Row, b.Len()-1))
	p.Col = max(0, min(p.Col, utf8.RuneCountInString(b.lines[p.Row])))
	b.anchor = &selectionAnchor{Position: p}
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
	suffix := string([]rune(b.lines[z.Row])[z.Col:])
	parts[n] += suffix
	if !slices.Equal(parts, b.lines[a.Row:z.Row+1]) {
		if record {
			if a.Row == z.Row && n == 0 {
				b.recordLine()
			} else {
				b.record()
			}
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
		edit := lineShift{shiftAfter: after, removed: removed, added: added, joined: keepBoth && n == 0}
		switch {
		case a != z && a == (Position{}) && z.Row == b.Len()-1 && suffix == "":
			// No original line survives a whole-document selection.
			edit.bookmark = bookmarkReset
		case text == "" && z.Row == a.Row+1 && z.Col == 0 && b.lines[a.Row] == "":
			edit.bookmark = bookmarkEmptyJoin
		case z.Row > a.Row && a.Col > 0 && z.Col > 0 && suffix != "":
			edit.bookmark = bookmarkSuffix
		}
		if removed > 0 || added > 0 || edit.bookmark != bookmarkDefault {
			b.spliceLines(edit)
			if len(b.splits) > 0 && a.Row == z.Row && a.Col > 0 && n > 0 && strings.Contains(suffix, "{") {
				b.wrapOpeners(a.Row+1, n, strings.TrimSuffix(b.lines[z.Row], suffix), strings.TrimSuffix(parts[n], suffix))
			}
		}
		b.lines = slices.Replace(b.lines, a.Row, z.Row+1, parts...)
	}
	b.Move(a.Row+n, col)
}

func (b *Buffer) spliceLines(edit lineShift) {
	b.shifts = append(b.shifts, edit)
	// Keep the old positions in the undo snapshot. A removed endpoint
	// or a join that collapses the pair ends automatic closer reuse.
	if len(b.splits) > 0 {
		shifted := make([]splitBlock, 0, len(b.splits))
		for _, pair := range b.splits {
			first, last := edit.forward(pair.open), edit.forward(pair.close)
			if first > 0 && last > first {
				pair.open, pair.close = first, last
				shifted = append(shifted, pair)
			}
		}
		b.splits = shifted
	}
	points := map[int]bool{}
	for line := range b.points {
		if dest := edit.forward(line); dest != 0 {
			points[dest] = true
		}
	}
	b.points = points
	for id, line := range b.bookmarks {
		if dest := edit.bookmarkLine(line, false); dest != 0 {
			b.bookmarks[id] = dest
		} else {
			delete(b.bookmarks, id)
		}
	}
}

// forward returns zero for a removed line.
func (e lineShift) forward(line int) int {
	switch {
	case line <= e.shiftAfter:
		return line
	case line > e.shiftAfter+e.removed:
		return line + e.added - e.removed
	case e.joined && line == e.shiftAfter+e.removed:
		return e.shiftAfter
	default:
		return 0
	}
}

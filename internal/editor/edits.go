package editor

import (
	"cmp"
	"slices"
	"unicode/utf8"
)

// Edit replaces a half-open range in the original buffer.
type Edit struct {
	Start, End Position
	Text       string
}

func comparePosition(a, b Position) int {
	if a.Row != b.Row {
		return cmp.Compare(a.Row, b.Row)
	}
	return cmp.Compare(a.Col, b.Col)
}

// Apply replaces non-overlapping ranges as a single undoable change. The
// cursor tracks the end of primary even when imports above it move lines.
func (b *Buffer) Apply(primary Edit, extra []Edit) bool {
	return b.apply(append(slices.Clone(extra), primary), &primary)
}

// ApplyEdits applies edits atomically, tracking the cursor through changes
// above it and moving to the end of a replacement enclosing it.
func (b *Buffer) ApplyEdits(edits []Edit) bool {
	return b.apply(slices.Clone(edits), nil)
}

func (b *Buffer) apply(edits []Edit, primary *Edit) bool {
	slices.SortFunc(edits, func(a, z Edit) int { return comparePosition(z.Start, a.Start) })
	valid := func(p Position) bool {
		return p.Row >= 0 && p.Row < b.Len() && p.Col >= 0 && p.Col <= utf8.RuneCountInString(b.lines[p.Row])
	}
	changed := false
	for i, e := range edits {
		if !valid(e.Start) || !valid(e.End) || comparePosition(e.Start, e.End) > 0 || !utf8.ValidString(e.Text) {
			return false
		}
		if i > 0 && (comparePosition(e.End, edits[i-1].Start) > 0 || e.Start == edits[i-1].Start) {
			return false
		}
		changed = changed || b.rangeText(e.Start, e.End) != e.Text
	}
	if !changed {
		if primary != nil {
			b.Move(primary.End.Row, primary.End.Col)
		}
		return true
	}
	b.record()
	cursor := Position{b.row, b.col}
	if primary != nil {
		cursor = primary.Start
	}
	for _, e := range edits {
		b.Move(e.End.Row, e.End.Col)
		b.SelectFrom(e.Start)
		b.replace(e.Text, false)
		switch {
		case comparePosition(cursor, e.Start) < 0:
			continue
		case comparePosition(cursor, e.End) <= 0:
			cursor = Position{b.row, b.col}
		default:
			if cursor.Row == e.End.Row {
				cursor.Col += b.col - e.End.Col
			}
			cursor.Row += b.row - e.End.Row
		}
	}
	b.Move(cursor.Row, cursor.Col)
	return true
}

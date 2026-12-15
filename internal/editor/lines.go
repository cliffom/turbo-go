package editor

import "slices"

// DeleteWord removes the selection or the text crossed by one word motion.
func (b *Buffer) DeleteWord(direction int) {
	if b.Selected() {
		b.splice("")
		return
	}
	start, end := Position{b.row, b.col}, b.wordBoundary(direction)
	if start == end {
		return
	}
	b.record()
	b.SelectFrom(end)
	b.replace("", false)
}

// touchedLines excludes the unselected line after a final selected newline.
func (b *Buffer) touchedLines() (int, int) {
	a, z := b.bounds()
	if z.Row > a.Row && z.Col == 0 {
		z.Row--
	}
	return a.Row, z.Row
}

// DeleteLines removes whole lines, leaving at least one editable line.
func (b *Buffer) DeleteLines() {
	first, last := b.touchedLines()
	if b.Len() == 1 && b.lines[0] == "" {
		return
	}
	b.record()
	shift := lineShift{shiftAfter: first, removed: last - first + 1}
	if shift.removed == b.Len() {
		// The replacement empty line has no predecessor for undo.
		shift.added = 1
		b.lines = []string{""}
	} else {
		b.lines = slices.Delete(b.lines, first, last+1)
	}
	b.spliceLines(shift)
	b.Move(first, 0)
}

// Duplicate selects the inserted copy of a selection. Without a selection
// copy the line below itself, keeping all marks on the original.
func (b *Buffer) Duplicate() {
	if b.Selected() {
		_, end := b.bounds()
		text := b.Selection()
		b.record()
		b.Move(end.Row, end.Col)
		b.replace(text, false)
		b.SelectFrom(end)
		return
	}
	b.record()
	b.spliceLines(lineShift{shiftAfter: b.row + 1, added: 1})
	b.lines = slices.Insert(b.lines, b.row+1, b.lines[b.row])
	b.Move(b.row+1, b.col)
}

// Package editor provides terminal-independent editing of a UTF-8 document.
// Cursor positions use zero-based rune indexes. Breakpoints and bookmarks use one-based lines.
package editor

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

const historyLimit = 200

// Nonnegative dirtyRow values identify the only line changed since Text.
const (
	sourceCurrent = -1
	rebuildSource = -2
)

type snapshot struct {
	lines []string
	// A history entry with nil lines exchanges only this immutable line
	// with the active table. The cursor can move before undo or redo.
	editedRow int
	oldLine   string
	row, col  int
	points    map[int]bool
	bookmarks map[BookmarkID]int
	shifts    []lineShift
	splits    []splitBlock
}

type lineShift struct {
	removed, added int
	joined         bool // Both boundary lines survive on one line.
	bookmark       bookmarkShift
	shiftAfter     int // Last line before this edit shifted lines. Negative for whole-document replacements.
	format         *formatLines
}

// Buffer owns source text, the insertion point, history and line markers.
// Use New to create a buffer with at least one editable line.
type Buffer struct {
	snapshot
	context    pairContext
	version    uint64
	undo, redo []snapshot
	source     string
	dirtyRow   int
	anchor     *selectionAnchor
	match      int
}

// New loads normalized source without creating an undo entry.
func New(src string) *Buffer {
	return &Buffer{
		snapshot: snapshot{lines: strings.Split(src, "\n"), points: map[int]bool{}},
		source:   src,
		dirtyRow: sourceCurrent,
	}
}

// Row returns the cursor's line index.
func (b *Buffer) Row() int { return b.row }

// Col returns the cursor's rune offset in its line.
func (b *Buffer) Col() int { return b.col }

// Line returns an immutable line without its newline.
func (b *Buffer) Line(i int) string { return b.lines[i] }

// LineSuffix returns the rest of a line starting at a rune position.
func (b *Buffer) LineSuffix(pos Position) string {
	line := b.lines[pos.Row]
	for i := range line {
		if pos.Col == 0 {
			return line[i:]
		}
		pos.Col--
	}
	return ""
}

// Len reports the number of lines, including a trailing empty line.
func (b *Buffer) Len() int { return len(b.lines) }

// HasBreakpoints reports whether any lines are marked without copying them.
func (b *Buffer) HasBreakpoints() bool { return len(b.points) > 0 }

// BreakpointCount reports the number of marked lines without copying them.
func (b *Buffer) BreakpointCount() int { return len(b.points) }

// Breakpoints returns a sorted copy for the debugger.
func (b *Buffer) Breakpoints() []int { return slices.Sorted(maps.Keys(b.points)) }

// Marked reports whether line has a breakpoint.
func (b *Buffer) Marked(line int) bool { return b.points[line] }

// ToggleBreakpoint switches the breakpoint at the cursor.
func (b *Buffer) ToggleBreakpoint() {
	line := b.row + 1
	on := !b.points[line]
	b.mark(line, on)
	b.propagate(line, on, b.undo, true)
	b.propagate(line, on, b.redo, false)
}

func (s snapshot) mark(line int, on bool) {
	if on {
		s.points[line] = true
	} else {
		delete(s.points, line)
	}
}

// Toggling a breakpoint isn't a text edit. Carry it through the bounded
// history while its line exists and can be identified.
func (s snapshot) propagate(line int, on bool, history []snapshot, back bool) {
	for i, next := range slices.Backward(history) {
		shifts := next.shifts
		if back {
			shifts = s.shifts
		}
		for j := range shifts {
			if back {
				j = len(shifts) - 1 - j
			}
			edit := shifts[j]
			if edit.format != nil {
				line = edit.format.translate(line, back)
				if line == 0 {
					return
				}
				continue
			}
			after := edit.shiftAfter
			if after < 0 {
				return
			}
			from, to := edit.removed, edit.added
			if back {
				from, to = to, from
			}
			last := after + edit.removed
			switch {
			case edit.joined && back && line == after && !on && next.points[last]:
				// Clearing a joined mark clears both originals, even if a
				// selection removed complete lines between them.
				next.mark(last, false)
				next.propagate(last, false, history[:i], true)
			case edit.joined && !back && (line == after || line == last):
				on = s.points[after] || s.points[last]
				line = after
			case line > after:
				if line <= after+from {
					return
				}
				line += to - from
			}
		}
		next.mark(line, on)
		s = next
	}
}

// CanUndo reports whether an edit can be undone.
func (b *Buffer) CanUndo() bool { return len(b.undo) > 0 }

// CanRedo reports whether an undone edit can be restored.
func (b *Buffer) CanRedo() bool { return len(b.redo) > 0 }

// Undo reverses one edit.
func (b *Buffer) Undo() { b.history(true) }

// Redo reapplies one edit.
func (b *Buffer) Redo() { b.history(false) }

// PlainNewline copies leading whitespace without interpreting Go syntax.
func (b *Buffer) PlainNewline() {
	start, _ := b.bounds()
	line := b.lines[start.Row]
	indent := len(line) - len(strings.TrimLeft(line, " \t"))
	b.Insert("\n" + line[:min(start.Col, indent)])
}

// Newline inserts a line break with Go-style indentation.
func (b *Buffer) Newline() {
	start, _ := b.bounds()
	prefix := string([]rune(b.lines[start.Row])[:start.Col])
	indent := prefix[:len(prefix)-len(strings.TrimLeft(prefix, " \t"))]
	// Split an empty pair atomically and keep the cursor on the body line.
	if !b.Selected() && strings.HasSuffix(prefix, "{") && strings.HasPrefix(b.lines[start.Row][len(prefix):], "}") {
		if mode, _ := b.pairMode(start.Row, prefix); mode == codeMode {
			b.Insert("\n" + indent + "\t\n" + indent)
			// The insertion has already detached the line markers from history.
			if len(b.splits) == historyLimit {
				b.splits = b.splits[1:]
			}
			b.splits = append(b.splits, splitBlock{open: start.Row + 1, close: b.row + 1, depth: lineBraceDepth(strings.TrimSuffix(prefix, "{"))})
			b.Move(start.Row+1, len(indent)+1)
			return
		}
	}
	if strings.Contains(prefix, "{") && b.opensBlock(start.Row, prefix) {
		indent += "\t"
	}
	b.Insert("\n" + indent)
}

// Text returns the complete source.
func (b *Buffer) Text() string {
	switch b.dirtyRow {
	case sourceCurrent:
		return b.source
	case rebuildSource:
		b.source = strings.Join(b.lines, "\n")
	default:
		// Keep the previous snapshot immutable for language and syntax workers.
		// Only the changed line can have a different byte length.
		start := b.lineStart(b.dirtyRow)
		old, _, _ := strings.Cut(b.source[start:], "\n")
		if line := b.lines[b.dirtyRow]; line != old {
			b.source = b.source[:start] + line + b.source[start+len(old):]
		}
	}
	b.dirtyRow = sourceCurrent
	return b.source
}

func (b *Buffer) invalidate(change *snapshot) {
	b.version++
	b.context.invalidate(change)
	// Join already returns the line itself for a one-line document.
	if change.lines == nil && len(b.lines) > 1 && (b.dirtyRow == sourceCurrent || b.dirtyRow == change.editedRow) {
		b.dirtyRow = change.editedRow
	} else {
		b.dirtyRow = rebuildSource
	}
}

// Length counts runes in the current line.
func (b *Buffer) Length() int { return utf8.RuneCountInString(b.lines[b.row]) }

// Move clamps a cursor position to the document.
func (b *Buffer) Move(r, c int) {
	b.anchor, b.match = nil, 0
	b.row = max(0, min(r, len(b.lines)-1))
	b.col = max(0, min(c, b.Length()))
}

// Horizontal moves one rune left or right, crossing line boundaries.
func (b *Buffer) Horizontal(delta int) {
	c := b.col + delta
	switch {
	case c < 0 && b.row > 0:
		b.Move(b.row-1, len(b.lines[b.row-1]))
	case c > b.Length() && b.row+1 < len(b.lines):
		b.Move(b.row+1, 0)
	default:
		b.Move(b.row, c)
	}
}

// Jump uses one-based line and byte coordinates from Go. Reject stale
// positions and offsets inside a UTF-8 encoding without moving the cursor.
func (b *Buffer) Jump(line, byteCol int) bool {
	if line < 1 || line > len(b.lines) || byteCol < 1 {
		return false
	}
	s, offset := b.lines[line-1], byteCol-1
	if offset > len(s) || (offset < len(s) && !utf8.RuneStart(s[offset])) {
		return false
	}
	b.Move(line-1, utf8.RuneCountInString(s[:offset]))
	return true
}

// Version changes on every text edit, including undo and redo.
func (b *Buffer) Version() uint64 { return b.version }

func (b *Buffer) record() {
	reuse := b.remember(b.snapshot)
	b.lines = append(reuse, b.lines...)
}

func (s snapshot) singleLine(row int) snapshot {
	s.editedRow, s.oldLine = row, s.lines[row]
	s.lines = nil
	return s
}

// The active buffer retains exclusive ownership of its line table.
func (b *Buffer) recordLine() {
	b.remember(b.singleLine(b.row))
}

func (b *Buffer) remember(previous snapshot) []string {
	b.invalidate(&previous)
	b.undo = append(b.undo, previous)
	var reuse []string
	if len(b.undo) > historyLimit {
		// Full snapshots own their line tables. Reuse a matching table only,
		// overwriting every line and clearing any references past the end.
		if old := b.undo[0].lines; len(old) == len(b.lines) && cap(old) == cap(b.lines) {
			clear(old[len(old):cap(old)])
			reuse = old[:0]
		}
		b.undo[0] = snapshot{}
		b.undo = b.undo[1:]
	}
	b.redo = nil
	b.shifts = nil
	b.anchor, b.match = nil, 0
	b.points = maps.Clone(b.points)
	b.bookmarks = maps.Clone(b.bookmarks)
	return reuse
}

func (b *Buffer) history(back bool) {
	from, to := &b.undo, &b.redo
	if !back {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		last := &(*from)[n-1]
		b.invalidate(last)
		inverse := b.snapshot
		if last.lines == nil {
			inverse = inverse.singleLine(last.editedRow)
			b.lines[last.editedRow] = last.oldLine
			last.lines, last.oldLine, last.editedRow = b.lines, "", 0
		}
		*to = append(*to, inverse)
		b.snapshot = *last
		*last = snapshot{}
		b.anchor, b.match = nil, 0
		*from = (*from)[:n-1]
	}
}

// Insert adds text as one undoable edit.
func (b *Buffer) Insert(text string) {
	if text == "" {
		return
	}
	b.splice(text)
}

// Erase deletes one rune before or at the cursor.
func (b *Buffer) Erase(back bool) {
	if b.Selected() {
		b.splice("")
		return
	}
	join := back && b.col == 0 || !back && b.col == b.Length()
	if join {
		if back && b.row == 0 || !back && b.row == b.Len()-1 {
			return
		}
		b.record()
	} else {
		b.recordLine()
	}
	if back {
		b.Horizontal(-1)
	}
	line := []rune(b.lines[b.row])
	if join {
		b.lines[b.row] += b.lines[b.row+1]
		b.lines = append(b.lines[:b.row+1], b.lines[b.row+2:]...)
		b.spliceLines(lineShift{shiftAfter: b.row + 1, removed: 1, joined: true})
	} else {
		b.lines[b.row] = string(append(line[:b.col], line[b.col+1:]...))
	}
}

// Find searches forward once, wrapping at the end of the document.
func (b *Buffer) Find(q string) error {
	m := Literal(q, false, false)
	for i := 0; i <= b.Len(); i++ {
		row := (b.row + i) % b.Len()
		for hit := range m.Matches(row, b.Line(row)) {
			if i > 0 || hit.Start.Col > b.col {
				b.ShowMatch(hit)
				return nil
			}
		}
	}
	return fmt.Errorf("cannot find %q", q)
}

// ReplaceText records a whole-document change, retaining the closest cursor
// position. Line breakpoints have no reliable mapping across a replacement.
func (b *Buffer) ReplaceText(src string) {
	if src == b.Text() {
		return
	}
	// The replacement owns a new line table. Give history the old one
	// directly instead of copying the entire file just to discard it.
	b.remember(b.snapshot)
	b.splits = nil
	b.lines = strings.Split(src, "\n")
	b.Move(b.row, b.col)
	b.shifts = []lineShift{{shiftAfter: -1}}
	b.points = map[int]bool{}
	b.bookmarks = nil
}

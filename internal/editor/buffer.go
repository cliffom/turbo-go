// Package editor provides terminal-independent editing of a UTF-8 document.
// Cursor positions use zero-based rune indexes. Breakpoints use one-based lines.
package editor

import (
	"fmt"
	"go/format"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

type snapshot struct {
	lines      []string
	row, col   int
	points     map[int]bool
	shiftAfter int // Last line before this edit shifted lines. Negative after gofmt.
}

// Buffer owns source text, the insertion point, history and breakpoint positions.
// Use New to create a buffer with at least one editable line.
type Buffer struct {
	snapshot
	undo, redo []snapshot
	source     string
	cached     bool
}

// New loads normalized source without creating an undo entry.
func New(src string) *Buffer {
	return &Buffer{
		snapshot: snapshot{lines: strings.Split(src, "\n"), points: map[int]bool{}},
		source:   src,
		cached:   true,
	}
}

// Row returns the cursor's line index.
func (b *Buffer) Row() int { return b.row }

// Col returns the cursor's rune offset in its line.
func (b *Buffer) Col() int { return b.col }

// Line returns an immutable line without its newline.
func (b *Buffer) Line(i int) string { return b.lines[i] }

// Len reports the number of lines, including a trailing empty line.
func (b *Buffer) Len() int { return len(b.lines) }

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
// history while its line exists, stopping at a new line or a reformat.
func (s snapshot) propagate(line int, on bool, history []snapshot, back bool) {
	for i, next := range slices.Backward(history) {
		after := next.shiftAfter
		if back {
			after = s.shiftAfter
		}
		if after < 0 {
			return
		}
		delta := len(next.lines) - len(s.lines)
		switch {
		case back && delta > 0 && line == after && !on && next.points[line+1]:
			// Clearing a joined line clears either original mark on undo.
			next.mark(line+1, false)
			next.propagate(line+1, false, history[:i], true)
		case !back && delta < 0 && (line == after || line == after+1):
			// Redoing a join combines the two original lines.
			line = after
			on = s.points[line] || s.points[line+1]
		case line > after:
			line += delta
			if line <= after {
				return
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

// Newline inserts a line break with Go-style indentation.
func (b *Buffer) Newline() {
	prefix := string([]rune(b.lines[b.row])[:b.col])
	indent := prefix[:len(prefix)-len(strings.TrimLeft(prefix, " \t"))]
	if strings.HasSuffix(prefix, "{") {
		indent += "\t"
	}
	b.Insert("\n" + indent)
}

// Text returns the complete source.
func (b *Buffer) Text() string {
	// Moving the cursor and redrawing menus should never rejoin the source.
	if !b.cached {
		b.source = strings.Join(b.lines, "\n")
		b.cached = true
	}
	return b.source
}

// Length counts runes in the current line.
func (b *Buffer) Length() int { return utf8.RuneCountInString(b.lines[b.row]) }

// Move clamps a cursor position to the document.
func (b *Buffer) Move(r, c int) {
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
	b.row, b.col = line-1, utf8.RuneCountInString(s[:offset])
	return true
}

func (b *Buffer) record() {
	b.cached = false
	b.undo = append(b.undo, b.snapshot)
	if len(b.undo) > 200 {
		b.undo = b.undo[1:]
	}
	b.redo = nil
	b.shiftAfter = 0
	// Text lines are immutable. Only the slice and breakpoint map need a copy.
	b.lines = slices.Clone(b.lines)
	b.points = maps.Clone(b.points)
}

func (b *Buffer) history(back bool) {
	from, to := &b.undo, &b.redo
	if !back {
		from, to = to, from
	}
	if n := len(*from); n > 0 {
		*to = append(*to, b.snapshot)
		b.cached = false
		b.snapshot = (*from)[n-1]
		*from = (*from)[:n-1]
	}
}

func (b *Buffer) shift(after, delta int) {
	b.shiftAfter = after
	points := map[int]bool{}
	for line := range b.points {
		if line > after {
			line += delta
		}
		points[line] = true
	}
	b.points = points
}

// Insert adds text as one undoable edit.
func (b *Buffer) Insert(text string) {
	if text == "" {
		return
	}
	b.record()
	parts := strings.Split(text, "\n")
	line := []rune(b.lines[b.row])
	parts[0] = string(line[:b.col]) + parts[0]
	n := len(parts) - 1
	col := utf8.RuneCountInString(parts[n])
	parts[n] += string(line[b.col:])
	if n > 0 {
		after := b.row + 1
		if b.col == 0 {
			after--
		}
		b.shift(after, n)
	}
	b.lines = slices.Replace(b.lines, b.row, b.row+1, parts...)
	b.Move(b.row+n, col)
}

// Erase deletes one rune before or at the cursor.
func (b *Buffer) Erase(back bool) {
	if back && b.col == 0 && b.row == 0 || !back && b.row == len(b.lines)-1 && b.col == b.Length() {
		return
	}
	b.record()
	if back {
		b.Horizontal(-1)
	}
	line := []rune(b.lines[b.row])
	if b.col == len(line) {
		b.lines[b.row] += b.lines[b.row+1]
		b.lines = append(b.lines[:b.row+1], b.lines[b.row+2:]...)
		b.shift(b.row+1, -1)
	} else {
		b.lines[b.row] = string(append(line[:b.col], line[b.col+1:]...))
	}
}

// Find searches forward once, wrapping at the end of the document.
func (b *Buffer) Find(q string) error {
	for i := 0; i <= len(b.lines); i++ {
		row := (b.row + i) % len(b.lines)
		start := 0
		if i == 0 {
			start = min(b.col+1, b.Length())
		}
		s := string([]rune(b.lines[row])[start:])
		if off := strings.Index(s, q); off >= 0 {
			b.Move(row, start+utf8.RuneCountInString(s[:off]))
			return nil
		}
	}
	return fmt.Errorf("cannot find %q", q)
}

// Format applies gofmt as a single undoable edit.
func (b *Buffer) Format() error {
	data, err := format.Source([]byte(b.Text()))
	if err != nil {
		return err
	}
	b.ReplaceText(string(data))
	return nil
}

// ReplaceText records a whole-document change, retaining the closest cursor
// position. Line breakpoints have no reliable mapping across a replacement.
func (b *Buffer) ReplaceText(src string) {
	if src == b.Text() {
		return
	}
	b.record()
	b.lines = strings.Split(src, "\n")
	b.Move(b.row, b.col)
	b.shiftAfter = -1
	b.points = map[int]bool{}
}

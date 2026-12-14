package editor

import "slices"

// BookmarkID identifies one assignment. The workspace supplies a fresh ID
// when reusing a digit, even if an older assignment is still in undo history.
type BookmarkID uint64

// BookmarkLine returns the one-based line for id, or zero if absent.
func (b *Buffer) BookmarkLine(id BookmarkID) int { return b.bookmarks[id] }

// SetBookmark attaches id to the cursor line without recording a text edit.
func (b *Buffer) SetBookmark(id BookmarkID) {
	b.ClearBookmark(id)
	line := b.row + 1
	b.setBookmark(id, line)
	b.trackBookmark(id, line, b.undo, true)
	b.trackBookmark(id, line, b.redo, false)
}

// ClearBookmark retires id even if its line is currently deleted.
func (b *Buffer) ClearBookmark(id BookmarkID) {
	delete(b.bookmarks, id)
	for _, s := range b.undo {
		delete(s.bookmarks, id)
	}
	for _, s := range b.redo {
		delete(s.bookmarks, id)
	}
}

func (s *snapshot) setBookmark(id BookmarkID, line int) {
	if s.bookmarks == nil {
		s.bookmarks = make(map[BookmarkID]int)
	}
	s.bookmarks[id] = line
}

// Carry a new assignment through existing history while its line survives.
// A single edit (such as a completion with imports) can have several shifts.
func (s snapshot) trackBookmark(id BookmarkID, line int, history []snapshot, back bool) {
	for i := range slices.Backward(history) {
		next := &history[i]
		shifts := next.shifts
		if back {
			shifts = s.shifts
		}
		for j := range shifts {
			if back {
				j = len(shifts) - 1 - j
			}
			line = shifts[j].bookmarkLine(line, back)
			if line == 0 {
				return
			}
		}
		next.setBookmark(id, line)
		s = *next
	}
}

// Some selections affect bookmark identity differently from breakpoints.
type bookmarkShift uint8

const (
	bookmarkDefault bookmarkShift = iota
	bookmarkReset
	bookmarkEmptyJoin
	bookmarkSuffix
)

func (e lineShift) bookmarkLine(line int, back bool) int {
	if e.format != nil {
		if back {
			return e.format.backward[line]
		}
		return e.format.forward[line]
	}
	if e.shiftAfter < 0 || e.bookmark == bookmarkReset {
		return 0
	}
	if e.bookmark == bookmarkEmptyJoin {
		// Selecting only the newline after an empty line joins the same
		// two lines as pressing Backspace at the start of the next line.
		e.shiftAfter++
		e.joined = true
	}
	if back {
		// A new mark on a joined line belongs to its first original line.
		e.removed, e.added = e.added, e.removed
		e.joined = false
	}
	// Unlike breakpoints, keep both bookmarks when a selection joins
	// the first line's prefix to a surviving part of the last line.
	if e.bookmark == bookmarkSuffix && line > e.shiftAfter && line == e.shiftAfter+e.removed {
		return e.shiftAfter + e.added
	}
	return e.forward(line)
}

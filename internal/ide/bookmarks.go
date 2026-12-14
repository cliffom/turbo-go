package ide

import (
	"slices"
	"strings"
	"unicode"

	"github.com/cliffom/turbo-go/internal/editor"
)

// Keep the assignment while its line is deleted. Undo can bring it back
// until the digit is explicitly cleared or assigned again.
type bookmarkSlot struct {
	doc *document
	id  editor.BookmarkID
}

func (w *workspace) setBookmark(digit int) {
	w.clearBookmark(digit)
	w.nextBookmark++
	d := w.current()
	d.SetBookmark(w.nextBookmark)
	w.bookmarks[digit] = bookmarkSlot{d, w.nextBookmark}
}

func (w *workspace) clearBookmark(digit int) {
	slot := w.bookmarks[digit]
	if slot.doc != nil {
		slot.doc.ClearBookmark(slot.id)
		w.bookmarks[digit] = bookmarkSlot{}
	}
}

func (w *workspace) hasBookmark(d *document) bool {
	for _, slot := range w.bookmarks {
		if slot.doc == d && d.BookmarkLine(slot.id) != 0 {
			return true
		}
	}
	return false
}

// Resolve the live document and one-based line, never a saved path or window index.
func (w *workspace) bookmarkLocation(digit int) (*document, int) {
	slot := w.bookmarks[digit]
	if slot.doc != nil && slices.Contains(w.windows, slot.doc) {
		if line := slot.doc.BookmarkLine(slot.id); line != 0 {
			return slot.doc, line
		}
	}
	return nil, 0
}

func (a *app) jumpBookmark(digit int) bool {
	d, line := a.bookmarkLocation(digit)
	if d == nil {
		return false
	}
	origin := a.bookmark()
	col := strings.IndexFunc(d.Line(line-1), func(r rune) bool { return !unicode.IsSpace(r) })
	d.Jump(line, max(0, col)+1)
	a.raise(d)
	if a.bookmark() != origin {
		a.lang.recordJump(origin)
	}
	return true
}

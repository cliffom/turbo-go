package ide

import (
	"slices"
	"strconv"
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
	return len(w.bookmarkDigits(d)) > 0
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

// Capture only live digits. A deleted line may still have an assignment in undo history.
func (w *workspace) bookmarkDigits(d *document) []int {
	var digits []int
	for digit, slot := range w.bookmarks {
		if slot.doc == d && d.BookmarkLine(slot.id) != 0 {
			digits = append(digits, digit)
		}
	}
	return digits
}

// Keep the digits visible when a tile cannot fit the full status.
type markerNotice struct {
	full, digits string
	breakpoints  int
}

func (n markerNotice) fit(status string, width int) string {
	if status == "" || status != n.full || len([]rune(status)) <= width {
		return status
	}
	short := "Marks cleared " + n.digits
	if n.breakpoints > 0 {
		count := strconv.Itoa(n.breakpoints)
		if n.digits == "" {
			return count + " BP cleared"
		}
		if combined := short + " + " + count + " BP"; len(combined) <= width {
			return combined
		}
		if combined := "Cleared " + n.digits + " +" + count + " BP"; len(combined) <= width {
			return combined
		}
		if combined := "Lost " + n.digits + "+BP"; len(combined) <= width {
			return combined
		}
		return n.digits + "+BP lost"
	}
	if len(short) <= width {
		return short
	}
	if len("Cleared "+n.digits) <= width {
		return "Cleared " + n.digits
	}
	return n.digits + " cleared"
}

func (a *app) replacementStatus(action string, d *document, digits []int, points int) {
	var lost []string
	for _, digit := range digits {
		if d.BookmarkLine(a.bookmarks[digit].id) == 0 {
			lost = append(lost, strconv.Itoa(digit))
		}
	}
	status := ""
	if len(lost) == 1 {
		status = " • bookmark " + lost[0] + " cleared"
	} else if len(lost) > 1 {
		status = " • bookmarks " + strings.Join(lost, ",") + " cleared"
	}
	pointsCleared := points - d.BreakpointCount()
	if pointsCleared > 0 {
		switch {
		case !d.HasBreakpoints():
			status += " • breakpoints cleared"
		case pointsCleared == 1:
			status += " • 1 breakpoint cleared"
		default:
			status += " • " + strconv.Itoa(pointsCleared) + " breakpoints cleared"
		}
	}
	if status != "" {
		a.status = action + status
		a.markerNotice = markerNotice{a.status, strings.Join(lost, ""), pointsCleared}
	}
}

package ide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

func (selected problem) uniqueMessageIndex(rows []problem) int {
	match := -1
	for i, p := range rows {
		if p.doc != selected.doc || p.diagnostic.Message != selected.diagnostic.Message || p.diagnostic.Severity != selected.diagnostic.Severity {
			continue
		}
		if match >= 0 {
			return -1
		}
		match = i
	}
	return match
}

// A publication can insert, move or remove diagnostics before the selected
// row. Follow a changed range only for a message unique in both versions.
// If the problem vanished, return the gap where it used to be.
func (l *language) problemIndex(rows []problem) (int, bool) {
	selected := l.selectedProblem
	if selected.doc == nil {
		return min(l.problem, len(rows)-1), true
	}
	if i := slices.Index(rows, selected); i >= 0 {
		return i, true
	}
	if l.uniqueProblem {
		if i := selected.uniqueMessageIndex(rows); i >= 0 {
			return i, true
		}
	}
	return min(l.problem, len(rows)), false
}

func (l *language) selectProblem(rows []problem, index int) {
	l.problem = min(index, len(rows)-1)
	if l.selectedProblem != rows[l.problem] {
		l.offset = 0
	}
	l.selectedProblem = rows[l.problem]
	l.uniqueProblem = l.selectedProblem.uniqueMessageIndex(rows) >= 0
}

func (p problem) level() string {
	switch p.diagnostic.Severity {
	case 1:
		return "Error"
	case 2:
		return "Warning"
	case 3:
		return "Info"
	case 4:
		return "Hint"
	default:
		return "Problem"
	}
}

func (a *app) problemLocation(item problem) string {
	start := item.diagnostic.Range.Start
	col := 0
	if p, ok := bufferPosition(item.doc, start); ok {
		col = widthOf(string([]rune(item.doc.Line(p.Row))[:p.Col]))
	}
	return fmt.Sprintf("%s:%d:%d", a.windowName(item.doc), start.Line+1, col+1)
}

// Keep clipped locations distinct using the same numbers as the Window menu.
func (a *app) problemLocationPreview(d *document, location string, width int) string {
	preview := shortName(location, width)
	if len(a.windows) == 1 || preview == location {
		return preview
	}
	prefix := fmt.Sprintf("#%d ", slices.Index(a.windows, d)+1)
	return prefix + shortName(location, width-len(prefix))
}

// Keep the shorter column visible while the longer one scrolls.
func problemColumn(lines []string, offset, height int) []string {
	start := min(offset, max(0, len(lines)-height))
	return lines[start:min(start+height, len(lines))]
}

func (a *app) drawProblems(w, h int) { a.paintProblems(w, h, 0) }

func (a *app) paintProblems(w, h, panelHeight int) {
	items, l := a.problems(), &a.lang
	width := floatingWidth(w, 104)
	x := floatingX(w, width, (w-width)/2)
	base := a.palette[dialogText]
	dock := panelHeight > 0
	if dock {
		width, x = w, 0
	}
	if len(items) == 0 {
		l.offset, l.problemLimit = 0, 0
		msg := l.status
		if msg == "" {
			msg = "No problems reported"
		}
		if dock {
			a.put(2, h-1-panelHeight/2, width-4, msg, base)
			return
		}
		a.box(x, h/2-1, width, 3, " Live Problems ", base, raisedFrame)
		a.put(x+2, h/2, width-4, msg, base)
		return
	}
	index, _ := l.problemIndex(items)
	if dock && !a.diagnosticList() {
		// A stale selection is a gap for Next Error, even when the panel
		// displays its nearest remaining row.
		snapshot := *l
		l = &snapshot
	}
	l.selectProblem(items, index)
	locations := make([]string, len(items))
	locWidth := len("Location")
	for i, item := range items {
		locations[i] = a.problemLocation(item)
		locWidth = max(locWidth, uniseg.StringWidth(locations[i]))
	}
	locWidth = min(locWidth, width/3, width-25)
	gap := 2
	if width < 38 {
		gap = 1
	}
	locX := x + 9 + gap
	msgX := locX + locWidth + gap
	msgWidth := x + width - 2 - msgX
	text := strings.ReplaceAll(items[l.problem].diagnostic.Message, "\r\n", "\n")
	messages := wrapDoc(text, msgWidth)
	paths := wrapText(locations[l.problem], locWidth, "/")
	lines := max(len(messages), len(paths))
	// Keep half the rows for navigation when the list is crowded.
	room := h - 8
	if dock {
		room = panelHeight - 4
	}
	extra := min(lines-1, max(room/2, room-len(items)))
	l.problemLimit = lines - 1 - extra
	l.offset = min(l.offset, l.problemLimit)
	n := min(len(items), room-extra)
	first := max(0, l.problem-n+1)
	height := n + extra + 4
	y := (h - height) / 2
	if dock {
		height = panelHeight
		y = h - 1 - height
	} else {
		a.box(x, y, width, height, " Live Problems ", base, raisedFrame)
	}
	header := base.Bold(true)
	a.put(x+2, y+1, 7, "Level", header)
	a.put(locX, y+1, locWidth, "Location", header)
	a.put(msgX, y+1, msgWidth, "Message", header)
	a.put(x, y+2, width, "├"+strings.Repeat("─", width-2)+"┤", base)
	count := fmt.Sprintf(" %d / %d ", l.problem+1, len(items))
	a.put(x+width-3-len(count), y+height-1, len(count), count, base)
	if l.problemLimit > 0 {
		info := fmt.Sprintf(" %d–%d of %d ", l.offset+1, l.offset+extra+1, lines)
		a.put(x+2, y+height-1, width-len(count)-6, info, base)
	}
	row := y + 3
	for i := first; i < first+n; i++ {
		item := items[i]
		st, level := base, base
		if item.diagnostic.Severity == 1 {
			level = a.palette[diagnosticText]
		}
		if i == l.problem {
			st, level = a.palette[selectedDiagnostic], a.palette[selectedMnemonic]
			for j := range extra + 1 {
				a.fill(x+1, row+j, width-2, st)
			}
			for j, line := range problemColumn(paths, l.offset, extra+1) {
				a.put(locX, row+j, locWidth, line, st)
			}
			for j, line := range problemColumn(messages, l.offset, extra+1) {
				a.put(msgX, row+j, msgWidth, line, st)
			}
			a.put(x+1, row, 1, "›", st)
		} else {
			a.put(locX, row, locWidth, a.problemLocationPreview(item.doc, locations[i], locWidth), st)
			a.put(msgX, row, msgWidth, problemPreview(item.diagnostic.Message, msgWidth), st)
		}
		a.put(x+2, row, 7, item.level(), level.Bold(true))
		row++
		if i == l.problem {
			row += extra
		}
	}
}

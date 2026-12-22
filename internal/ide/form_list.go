package ide

import (
	"fmt"
	"image"

	"github.com/gdamore/tcell/v2"
)

// A list borrows the feature's selection and formats only the visible rows.
// Page movement and drawing always use the same viewport height.
type formList struct {
	index                *int
	count, page          int
	title, status, empty string
	row                  func(index, width int) string
	matches              func(index int, dst []int) []int
	rowKey               func(int) string // Distinguish actions that can change between press and release.
	distinct             bool
	selectRow            func(int)
	navigate             func(tcell.Key) bool
	typeRune             func(rune)
	historyTop           int // History can scroll independently of the list beneath it.
	parent               func()
	open                 func()
}

// Reserve both frames, a notice and the buttons. Keep both scroll arrows
// visible before spending a row on button shadows or a separate notice.
func listPage(height, contextRows, requested int) int {
	available := formBodyRows(height) - 3 - contextRows
	const minScrollRows = 2
	if height > 14 {
		available--
	}
	return min(max(minScrollRows, available), max(1, requested))
}

func (l *formList) hints(h []hint, verb string) []hint {
	if l.count > 1 {
		h = append(h, hint{key: "↑↓", label: verb})
	}
	if l.count > l.page {
		h = append(h, hint{key: "PgUp/Dn", label: "Page"})
	}
	return h
}

func listIndex(key tcell.Key, index, page, count int) int {
	switch key {
	case tcell.KeyHome:
		index = 0
	case tcell.KeyEnd:
		index = count - 1
	case tcell.KeyUp:
		index--
	case tcell.KeyDown:
		index++
	case tcell.KeyPgUp:
		index -= page
	case tcell.KeyPgDn:
		index += page
	}
	return max(0, min(count-1, index))
}

func (l *formList) selectIndex(i int) {
	if l.selectRow != nil {
		l.selectRow(i)
		return
	}
	*l.index = i
}

func (l *formList) move(key tcell.Key) {
	if l.navigate != nil && l.navigate(key) {
		return
	}
	if l.count > 0 {
		l.selectIndex(listIndex(key, *l.index, l.page, l.count))
	}
}

// When even the distinguishing text has to be clipped, number the
// collisions on this page. Never scan the whole directory during paint.
func (l *formList) visibleRows(first, width int) []string {
	rows := make([]string, min(l.page, l.count-first))
	for i := range rows {
		rows[i] = l.row(first+i, width)
	}
	if !l.distinct {
		return rows
	}
	counts := make(map[string]int)
	for _, label := range rows {
		counts[label]++
	}
	for i, label := range rows {
		if counts[label] > 1 {
			id := fmt.Sprintf("#%d ", first+i+1)
			rows[i] = id + l.row(first+i, width-len(id))
		}
	}
	return rows
}

func (a *app) drawFormList(l *formList, x, y, width int, f form, stop int) {
	focused := !f.inactive && f.focus == stop
	st := a.palette[dialogText]
	index := *l.index
	if l.title != "" {
		label := "  " + l.title
		if focused {
			label = focusMarker + " " + l.title
		}
		status := l.status
		if status == "" {
			status = fmt.Sprintf("%d / %d", min(index+1, l.count), l.count)
		}
		a.box(x, y, width, l.page+2, "", st, singleFrame)
		x++
		width -= 2
		end := x + width - widthOf(status) - 1
		a.put(end, y, width, " "+status, st)
		if l.parent != nil {
			end -= 6
			a.put(end, y, 5, "[../]", a.palette[selection])
			a.control(end, y, 5, l.parent)
		}
		if f.history == l && !f.inactive {
			a.closeBox(x, y)
			a.put(x+4, y, end-x-4, label+" ", st.Bold(true))
		} else {
			a.put(x, y, end-x, label+" ", st.Bold(true))
		}
		y++
	} else if l.count > l.page {
		width-- // An unframed list needs its own scrollbar column.
	}
	// Keep a clicked row under the pointer for the second click.
	viewport := &f.listTop
	if l == f.history {
		viewport = &l.historyTop
	}
	first := max(0, min(index, l.count-l.page, max(*viewport, index-l.page+1)))
	*viewport = first
	// Use the same inset surface as input fields, including unused rows.
	st = a.palette[inputText]
	for i := range l.page {
		a.fill(x, y+i, width, st)
	}
	if l.count > l.page {
		a.mouse.listArea = image.Rect(x, y, x+width+1, y+l.page)
		a.mouse.listWheel = func(key tcell.Key) { f.move(stop); l.move(key) }
		a.drawListScroll(l, x+width, y, viewport, f, stop)
	}
	if l.count == 0 {
		a.put(x+2, y, width-2, l.empty, st)
		return
	}
	var matches []int
	for offset, label := range l.visibleRows(first, width-2) {
		i, row := first+offset, y+offset
		base := st
		if i == index {
			base = a.palette[selection]
			a.fill(x, row, width, base)
			marker := "›"
			if focused && l.title == "" {
				marker = focusMarker
			}
			a.put(x, row, 1, marker, base)
		}
		if l.matches != nil {
			matches = l.matches(i, matches)
		}
		a.putMatches(x+2, row, width-2, label, base, matches)
		choose := func() { f.move(stop); l.selectIndex(i) }
		if l.open == nil {
			a.control(x, row, width, choose)
		} else {
			name := fmt.Sprintf("row:%d", i)
			if l.rowKey != nil {
				name += "/" + l.rowKey(i)
			}
			a.actionControl(x, row, width, name, choose, func() { choose(); l.open() })
		}
	}
}

// The two end cells step a row. The track above and below the thumb pages.
func (a *app) drawListScroll(l *formList, x, y int, viewport *int, f form, stop int) {
	track := l.page - 2
	size := max(1, min(track-1, track*l.page/l.count))
	travel, extent := track-size, l.count-l.page
	top := 1 + (*viewport*travel+extent/2)/extent
	if track > size {
		a.mouse.listSlide = func(row int) {
			offset := max(0, min(travel, row-y-1))
			// Drag the viewport, preserving the point grabbed on the thumb.
			// Interpolate selection separately so either endpoint remains reachable.
			*viewport = (offset*extent + travel/2) / travel
			l.selectIndex(offset * (l.count - 1) / travel)
		}
	}
	for i := range l.page {
		ch, key := "░", tcell.KeyPgUp
		switch {
		case i == 0:
			ch, key = "▲", tcell.KeyUp
		case i == l.page-1:
			ch, key = "▼", tcell.KeyDown
		case i >= top+size:
			key = tcell.KeyPgDn
		case i >= top:
			ch = "█"
		}
		a.put(x, y+i, 1, ch, a.palette[dialogText])
		a.control(x, y+i, 1, func() {
			f.move(stop)
			if ch == "█" {
				a.mouse.thumbOffset = i - top + 1
				return
			}
			l.move(key)
		})
	}
}

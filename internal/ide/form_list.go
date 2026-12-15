package ide

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// A list borrows the feature's selection and formats only the visible rows.
// Page movement and drawing always use the same viewport height.
type formList struct {
	index                *int
	count, page          int
	title, status, empty string
	row                  func(index, width int) string
	selectRow            func(int)
	navigate             func(tcell.Key) bool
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

func (a *app) drawFormList(l *formList, x, y, width int, f form, stop int) {
	focused := f.focus == stop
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
		n := widthOf(status)
		a.put(x, y, width, strings.Repeat("─", width), st)
		a.put(x, y, width-n-1, label+" ", st.Bold(true))
		a.put(x+width-n-1, y, n+1, " "+status, st)
		y++
	}
	first := max(0, min(index-l.page/2, l.count-l.page))
	if l.count == 0 {
		a.put(x+2, y, width-2, l.empty, st)
		return
	}
	for i := first; i < min(l.count, first+l.page); i++ {
		row := y + i - first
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
		a.put(x+2, row, width-2, l.row(i, width-2), base)
		a.control(x, row, width, func() { f.move(stop); l.selectIndex(i) })
	}
}

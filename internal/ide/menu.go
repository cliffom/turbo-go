package ide

import (
	"fmt"
	"image"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Groups belong to commands, so rules never participate in navigation.
var groupStart = map[string]bool{
	"open": true, "save": true, "openWorkspace": true, "exit": true,
	"cut": true, "completion": true, "wordLeft": true, "deleteLine": true,
	"goToLine": true, "definition": true, "jumpBookmark": true,
	"messages": true, "prevError": true, "stepIn": true, "restart": true,
	"tile": true, "close": true, "screen": true,
}

const (
	menuRule = -1
	fileRule = -2
)

type menuPosition struct {
	item, offset int
}

// Only navigation changes the preferred scroll position. A resize may
// temporarily clamp it without losing the old viewport.
func (a *app) selectMenuItem(item int) {
	a.item = item
	m := a.activeMenu()
	_, h := a.screen.Size()
	l := layoutMenu(m, a.menuSize()-len(m.commands), max(14, h)-4, item, a.offset)
	a.offset = max(l.rows[0], l.first)
}

type menuLayout struct {
	rows        []int
	first, last int // visible file range, excluding last
}

// Pin commands only when the list can still show a useful slice of files.
// Otherwise scroll both sections as one, charging the divider only on a crossing.
func layoutMenu(m menu, files, budget, item, offset int) menuLayout {
	n := len(m.commands)
	var l menuLayout
	if n+min(files, 2)+min(files, 1) > budget || files > 0 && budget <= 10 {
		total := n + files
		start := min(max(0, offset), item, max(0, total-budget))
		count := func(i int) int {
			if i < n && n < min(total, i+budget) {
				return budget - 1
			}
			return budget
		}
		for start+count(start) <= item {
			start++
		}
		for start > 0 && start-1+count(start-1) >= total {
			start--
		}
		end := min(total, start+count(start))
		for i := start; i < end; i++ {
			if i == n && i > start {
				l.rows = append(l.rows, fileRule)
			}
			l.rows = append(l.rows, i)
		}
		l.first, l.last = max(0, start-n), max(0, end-n)
		return l
	}
	rules := 0
	for _, c := range m.commands {
		if groupStart[c.id] {
			rules++
		}
	}
	// At normal height prioritize the two major breaks over minor groups.
	space := budget - n - min(files, 1) - min(files, 2)
	full := budget > 21 && rules <= space
	if m.name != "Edit" && m.name != "Window" {
		full = budget > 10 && rules <= space
	}
	for i, c := range m.commands {
		major := c.id == "completion" || c.id == "wordLeft" || c.id == "close" || c.id == "screen"
		if i > 0 && groupStart[c.id] && (full || major && space > 0 && budget > 10) {
			l.rows = append(l.rows, menuRule)
			space--
		}
		l.rows = append(l.rows, i)
	}
	if files > 0 {
		l.rows = append(l.rows, fileRule)
		count := min(files, budget-len(l.rows))
		l.first = max(0, min(files-count, max(item-n-count+1, min(item-n, offset))))
		l.last = l.first + count
		for i := l.first; i < l.last; i++ {
			l.rows = append(l.rows, n+i)
		}
	}
	return l
}

func compactHeadings(ms []menu, w int) bool {
	used := 1
	for _, m := range ms {
		used += widthOf(m.name) + 2
	}
	return used > w
}

func (a *app) menuBar(w int) {
	a.fill(0, 0, w, a.palette[menuText])
	compact := compactHeadings(menus, w)
	x, start := 1, 0
	for i, m := range menus {
		base, accent := a.palette[menuText], a.palette[mnemonicText]
		if i == a.menu {
			start = x
			base, accent = a.palette[selection], a.palette[selectedMnemonic]
		}
		label := m.name
		if compact {
			label = label[:1]
		}
		cells := widthOf(label) + 2
		a.control(x, 0, cells, func() { a.dismissLanguage(); a.focusMenu(i, 0) })
		a.mnemonic(x, 0, " "+label+" ", m.mnemonic(), base, accent)
		if i == a.menu && a.item == headingOnly {
			a.put(x, 0, 1, "›", base)
		}
		x += cells
	}
	if a.menu < 0 {
		return
	}
	a.screen.HideCursor()
	if a.item == headingOnly {
		return
	}
	m := a.activeMenu()
	_, h := a.screen.Size()
	n := len(m.commands)
	files := a.menuSize() - n
	a.item = min(a.item, n+files-1)
	width := 34
	for _, c := range m.commands {
		width = max(width, 6+widthOf(a.label(c))+widthOf(a.menuShortcut(c)))
	}
	width = floatingWidth(w, width)
	start = floatingX(w, width, start)
	l := layoutMenu(m, files, h-4, a.item, a.offset)
	title := ""
	if compact {
		title = " " + m.name + " "
	}
	last := l.rows[len(l.rows)-1]
	scrolling := l.rows[0] > 0 || last < n+files-1 || l.first > 0
	if scrolling && (l.rows[0] > 0 || files == 0 || l.last == 0) {
		title = fmt.Sprintf(" %s %d–%d / %d ", m.name, l.rows[0]+1, last+1, n+files)
	}
	a.box(start, 1, width, len(l.rows)+2, title, a.palette[menuText], raisedFrame)
	a.mouse.listArea = image.Rect(start, 1, start+width, len(l.rows)+3)
	a.mouse.menuRows = l.rows
	a.mouse.listWheel = func(key tcell.Key) { a.menuKey(tcell.NewEventKey(key, 0, 0)) }
	if scrolling {
		for i, key := range []tcell.Key{tcell.KeyUp, tcell.KeyDown} {
			y := 1 + i*(len(l.rows)+1)
			a.put(start+width-3, y, 1, []string{"↑", "↓"}[i], a.palette[menuText])
			a.control(start+width-3, y, 1, func() { a.mouse.listWheel(key) })
		}
	}
	for i, item := range l.rows {
		y := 2 + i
		if item < 0 {
			a.put(start, y, width, "├"+strings.Repeat("─", width-2)+"┤", a.palette[menuText])
			if item == fileRule {
				count := fmt.Sprintf(" %d open ", files)
				if l.last-l.first < files {
					count = fmt.Sprintf(" %d–%d / %d ", l.first+1, l.last, files)
				}
				a.put(start+2, y, width-4, count, a.palette[menuText])
			}
			continue
		}
		a.menuRow(start+1, y, width-2, item)
	}
}

func (a *app) hoverMenu(p image.Point) {
	if a.item == headingOnly {
		return
	}
	m := &a.mouse
	i := p.Y - 2
	if p.In(m.listArea.Inset(1)) && i >= 0 && i < len(m.menuRows) && m.menuRows[i] >= 0 {
		a.selectMenuItem(m.menuRows[i])
	}
}

func (a *app) menuRow(x, y, w, item int) {
	commands := a.activeMenu().commands
	base, accent := a.palette[menuText], a.palette[mnemonicText]
	active := item == a.item
	if active {
		base, accent = a.palette[selection], a.palette[selectedMnemonic]
	}
	disabled := a.menuReason(item) != ""
	if disabled {
		base = a.palette[unavailable]
		if active {
			base = a.palette[selectedUnavailable]
		}
		accent = base
	}
	a.fill(x, y, w, base)
	if active {
		a.put(x, y, 1, "›", base)
	}
	name := fmt.Sprintf("menu/%d/%d", a.menu, item)
	// A disabled row can be inspected, but a job finishing during a
	// press must not turn that press into a command on release.
	if disabled {
		name += "/disabled"
	}
	if item >= len(commands) {
		i := item - len(commands)
		d := a.windows[i]
		name += fmt.Sprintf("/%p", d)
		if d == a.current() {
			a.put(x+1, y, 1, "✓", base)
		}
		a.put(x+3, y, 3, fmt.Sprintf("%2d", i+1), base)
		suffix := ""
		if d.dirty() {
			suffix = " *"
		}
		a.put(x+7, y, w-8, a.windowLabel(d, w-8-len(suffix))+suffix, base)
	} else {
		c := commands[item]
		if groupStart[c.id] {
			base = base.Bold(true)
		}
		label, key := a.label(c), a.menuShortcut(c)
		underline := c.underline
		if c.id == "break" {
			// Toggle and Clear share the same marked suffix.
			underline += len(label) - len(c.label)
		}
		pad := 1
		if widthOf(label)+widthOf(key)+4 > w {
			pad = 0
		}
		a.mnemonicAt(x+1+pad, y, label, underline, base, accent)
		if widthOf(label)+widthOf(key)+2+2*pad <= w {
			a.put(x+w-pad-widthOf(key), y, widthOf(key), key, base)
		}
	}
	a.actionControl(x, y, w, name, func() { a.selectMenuItem(item); a.activateMenuItem() }, nil)
}

func (a *app) menuReason(item int) string {
	commands := a.activeMenu().commands
	if item < len(commands) {
		if commands[item].child != nil {
			return ""
		}
		return a.disabled(commands[item].id)
	}
	if a.job != nil {
		return "Stop the current job first"
	}
	return ""
}

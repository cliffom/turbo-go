package ide

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Groups belong to commands, so rules never participate in navigation.
var groupStart = map[commandID]bool{
	cmdOpen: true, cmdSave: true, cmdOpenWorkspace: true, cmdExit: true,
	cmdCut: true, cmdCompletion: true, cmdWordLeft: true, cmdDeleteLine: true,
	cmdGoToLine: true, cmdDefinition: true, cmdJumpBookmark: true,
	cmdMessages: true, cmdPrevError: true, cmdStepIn: true, cmdRestart: true,
	cmdTile: true, cmdClose: true, cmdScreen: true,
}

const (
	menuRule = -1
	fileRule = -2
)

type menuPosition struct {
	item, offset int
}

// Resizing only clamps the displayed viewport. When navigation resumes,
// start from that viewport so hovering a visible row cannot move it.
func (a *app) selectMenuItem(item int) {
	m := *a.activeMenu()
	_, h := a.screen.Size()
	files, budget := a.menuSize()-len(m.commands), max(14, h)-4
	l := layoutMenu(m, files, budget, max(0, a.item), a.offset)
	if !slices.Contains(l.rows, item) {
		l = layoutMenu(m, files, budget, item, l.offset())
	}
	a.menuPosition = menuPosition{item, l.offset()}
}

type menuLayout struct {
	rows        []int
	first, last int // visible file range, excluding last
}

func (l menuLayout) offset() int {
	// Window scrolls either the whole dropdown or just the files.
	return max(l.rows[0], l.first)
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
		major := c.id == cmdCompletion || c.id == cmdWordLeft || c.id == cmdClose || c.id == cmdScreen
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
	_, h := a.screen.Size()
	m := *a.activeMenu()
	files := a.menuSize() - len(m.commands)
	a.item = min(a.item, len(m.commands)+files-1)
	panel := a.menuPanel(m, a.menuPosition, files, start, w, h)
	if a.menuParent != nil {
		root := menus[a.menu]
		parent := a.menuPanel(root, *a.menuParent, a.windowCount(root), start, w, h)
		if cascadeMenus(&parent, &panel, w, h) {
			a.drawMenu(parent, false, compact)
		} else {
			panel.name = root.name + " → " + m.name
			// Reserve both title margins and the two spaces inside the frame.
			panel.place(start, w, max(panel.rect.Dx(), widthOf(panel.name)+6))
			compact = true
		}
	}
	a.drawMenu(panel, true, compact)
}

type menuPanel struct {
	menu
	menuLayout
	rect        image.Rectangle
	item, files int
}

func (a *app) menuPanel(m menu, pos menuPosition, files, start, w, h int) menuPanel {
	width := 34
	for _, c := range m.commands {
		width = max(width, 6+widthOf(a.label(c))+widthOf(a.menuShortcut(c)))
	}
	l := layoutMenu(m, files, h-4, pos.item, pos.offset)
	p := menuPanel{menu: m, menuLayout: l, item: pos.item, files: files}
	p.place(start, w, width)
	return p
}

func (p *menuPanel) place(start, w, preferred int) {
	width := floatingWidth(w, preferred)
	x := floatingX(w, width, start)
	p.rect = image.Rect(x, 1, x+width, len(p.rows)+3)
}

// Prefer the side with room at the heading. If neither fits there,
// slide the pair just far enough to clear the frame and both shadows.
func cascadeMenus(parent, child *menuPanel, w, h int) bool {
	gap := shadowWidth(w)
	pw, cw := parent.rect.Dx(), child.rect.Dx()
	total := pw + gap + cw
	if total > floatingWidth(w, total) {
		return false
	}
	px := parent.rect.Min.X
	left := px - gap - cw
	right := floatingX(w, total, px)
	cx := right + pw + gap
	if px-right > max(0, 1-left) {
		cx = max(1, left)
		right = cx + cw + gap
	}
	parent.rect = parent.rect.Add(image.Pt(right-px, 0))
	y := min(1+slices.Index(parent.rows, parent.item), h-1-child.rect.Dy())
	child.rect = child.rect.Add(image.Pt(cx, y).Sub(child.rect.Min))
	return true
}

func (a *app) drawMenu(p menuPanel, live, compact bool) {
	start, top, width := p.rect.Min.X, p.rect.Min.Y, p.rect.Dx()
	title := ""
	if compact {
		title = " " + p.name + " "
	}
	last := p.rows[len(p.rows)-1]
	total := len(p.commands) + p.files
	scrolling := p.rows[0] > 0 || last < total-1 || p.first > 0
	if scrolling && (p.rows[0] > 0 || p.files == 0 || p.last == 0) {
		rangeTitle := fmt.Sprintf(" %s %d–%d / %d ", p.name, p.rows[0]+1, last+1, total)
		if widthOf(rangeTitle) <= width-6 {
			title = rangeTitle
		}
	}
	a.box(start, top, width, p.rect.Dy(), title, a.palette[menuText], raisedFrame)
	if live {
		a.mouse.setMenuRows(p.rect, p.rows)
		a.mouse.listWheel = func(key tcell.Key) { a.menuKey(tcell.NewEventKey(key, 0, 0)) }
		if compact && a.menuParent != nil {
			const back = "← Back"
			y := p.rect.Max.Y - 1
			a.put(start+2, y, width-4, " "+back+" ", a.palette[menuText])
			a.actionControl(start+3, y, widthOf(back), "back/"+p.name, func() { a.menuKey(tcell.NewEventKey(tcell.KeyLeft, 0, 0)) }, nil)
		}
		if scrolling {
			for i, key := range []tcell.Key{tcell.KeyUp, tcell.KeyDown} {
				y := top + i*(len(p.rows)+1)
				a.put(start+width-3, y, 1, []string{"↑", "↓"}[i], a.palette[menuText])
				a.control(start+width-3, y, 1, func() { a.mouse.listWheel(key) })
			}
		}
	}
	for i, item := range p.rows {
		y := top + 1 + i
		if item < 0 {
			a.put(start, y, width, "├"+strings.Repeat("─", width-2)+"┤", a.palette[menuText])
			if item == fileRule {
				count := fmt.Sprintf(" %d open ", p.files)
				if p.last-p.first < p.files {
					count = fmt.Sprintf(" %d–%d / %d ", p.first+1, p.last, p.files)
				}
				a.put(start+2, y, width-4, count, a.palette[menuText])
			}
			continue
		}
		a.menuRow(p, y, item, live)
	}
}

func (a *app) hoverMenu(p image.Point) {
	if a.item == headingOnly {
		return
	}
	m := &a.mouse
	i := p.Y - m.listArea.Min.Y - 1
	if p.In(m.listArea.Inset(1)) && i >= 0 && i < len(m.menuRows) && m.menuRows[i] >= 0 {
		a.selectMenuItem(m.menuRows[i])
	}
}

func (a *app) menuRow(p menuPanel, y, item int, live bool) {
	x, w := p.rect.Min.X+1, p.rect.Dx()-2
	commands := p.commands
	base, accent := a.palette[menuText], a.palette[mnemonicText]
	active := item == p.item
	if active {
		base, accent = a.palette[selection], a.palette[selectedMnemonic]
	}
	disabled := a.menuReason(&p.menu, item) != ""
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
	parent := headingOnly
	if a.menuParent != nil {
		parent = a.menuParent.item
	}
	name := fmt.Sprintf("menu/%d/%d/%d", a.menu, parent, item)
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
		if c.child != nil {
			key = "►"
		}
		underline := c.underline
		if c.id == cmdBreak {
			// Toggle and Clear share the same marked suffix.
			underline += len(label) - len(c.label)
		}
		pad := 1
		if widthOf(label)+widthOf(key)+4 > w {
			pad = 0
		}
		// Drop the shortcut first. Keep the marked letter inside the
		// frame even if the label itself needs shortening.
		limit := w - 1
		if c.child != nil {
			limit -= 2
		}
		if widthOf(label) > limit {
			if widthOf(label[:underline]) >= limit-1 {
				prefix := shortName(label[:underline], limit/2)
				label, underline = prefix+label[underline:], len(prefix)
			}
			if widthOf(label) > limit {
				label = wrapText(label, limit-1, "")[0] + "…"
			}
		}
		if !live {
			underline = -1
		}
		a.mnemonicAt(x+1+pad, y, label, underline, base, accent)
		if widthOf(label)+widthOf(key)+2+2*pad <= w {
			a.put(x+w-pad-widthOf(key), y, widthOf(key), key, base)
		}
	}
	if !live {
		return
	}
	a.actionControl(x, y, w, name, func() { a.selectMenuItem(item); a.activateMenuItem(a.mouse.pressedAt) }, nil)
}

func (a *app) menuReason(m *menu, item int) string {
	commands := m.commands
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

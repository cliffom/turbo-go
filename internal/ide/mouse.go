package ide

import (
	"image"
	"slices"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/editor"
)

// Keep only the last frame's painted cells. Windows are in paint order,
// including the effective viewport of unfocused documents.
type pointer struct {
	program, motion, canceled bool
	button                    tcell.ButtonMask
	programChanged            time.Time

	disabled, held        bool
	trackingMenu          *menu
	size                  image.Point
	controls              []control
	footer, nextFooter    []footerHit
	windows               []viewport
	drag                  *drag
	selecting             *sourceDrag
	listArea              image.Rectangle
	menuRows              []int
	listWheel             func(tcell.Key)
	listSlide             func(int)
	thumbOffset           int // one-based grab position, zero when released
	pressed, lastClick    actionTarget
	inside                bool
	pressedAt, lastWhen   time.Time
	menuChanged, scrolled time.Time
}

// Identify an action across redraws without retaining its callback. Only a
// matching control on the current top layer can handle a release.
type actionTarget struct {
	rect  image.Rectangle
	name  string
	owner inputOwner
}

type control struct {
	actionTarget
	invoke func()
	double func()
}

// A queued mouse-down belongs to the command painted when it was sent.
// Keep only hit regions and bindings, never callbacks from an older frame.
type footerHit struct {
	rect    image.Rectangle
	binding command
	since   time.Time
}

func (m *pointer) commitFooter() {
	// Timestamp new bindings after Show. An unrelated repaint must leave a
	// queued press on an unchanged button valid.
	for i := range m.nextFooter {
		hit := &m.nextFooter[i]
		for j := range m.footer {
			old := &m.footer[j]
			if old.rect == hit.rect && old.binding == hit.binding {
				hit.since = old.since
				break
			}
		}
		if hit.since.IsZero() {
			hit.since = time.Now()
		}
	}
	m.footer, m.nextFooter = m.nextFooter, m.footer[:0]
}

func (m *pointer) cancelAction() {
	m.pressed, m.lastClick = actionTarget{}, actionTarget{}
	m.selecting = nil
}

const doubleClickInterval = 400 * time.Millisecond

func (m *pointer) releaseAction(p image.Point, when time.Time) {
	target, last := m.pressed, m.lastClick
	m.cancelAction()
	if target.name == "" || !p.In(target.rect) {
		return
	}
	for _, c := range m.controls {
		if c.actionTarget != target {
			continue
		}
		if c.double != nil {
			if last == target && when.Sub(m.lastWhen) <= doubleClickInterval {
				c.double()
				return
			}
			m.lastClick, m.lastWhen = target, when
		}
		c.invoke()
		return
	}
}

type viewport struct {
	doc                *document
	rect               image.Rectangle
	first, left, start int
	tabWidth           int
}

type sourceDrag struct {
	viewport
	anchor editor.Position
	last   image.Point
	moved  bool
}

type drag struct {
	viewport
	origin         image.Point
	resize, scroll bool
}

func (a *app) enableMouse(disabled bool) {
	a.screen.EnableFocus()
	a.mouse.disabled = disabled || !a.screen.HasMouse()
	if !a.mouse.disabled {
		a.screen.EnableMouse(tcell.MouseDragEvents)
	}
}

func (a *app) beginFrame(w, h int) {
	m := &a.mouse
	var active *menu
	if !m.disabled && w >= 40 && h >= 14 && a.menu >= 0 && a.item != headingOnly && a.topic == nil && a.prompt == "" {
		active = a.activeMenu()
	}
	size := image.Pt(w, h)
	program := (a.programVisible() || a.recalling() && !a.recallFooter()) && a.menu < 0 && a.topic == nil && a.prompt == ""
	if m.program != program || program && size != m.size {
		m.cancelProgram()
		m.program = program
		m.programChanged = time.Now()
	}
	motion := !m.disabled && (active != nil || program && a.liveProgram() && a.job.program.screen.MouseMotion())
	if motion != m.motion {
		m.motion = motion
		if motion {
			a.screen.EnableMouse(tcell.MouseMotionEvents)
		} else {
			a.screen.EnableMouse(tcell.MouseDragEvents)
		}
	}
	m.listWheel, m.listSlide = nil, nil
	if m.size != size || active != m.trackingMenu {
		// Both halves of a click may already be queued for the old dropdown.
		if a.menu >= 0 || m.trackingMenu != nil {
			m.menuChanged = time.Now()
		}
		m.trackingMenu = active
		m.cancelAction()
		m.thumbOffset = 0
	}
	if d := m.selecting; d != nil && (!a.editable() || a.current() != d.doc) {
		m.cancelAction()
	}
	if m.size != size || !a.sourceFocused() || a.job != nil {
		a.cancelDrag()
	}
	m.size = size
	clear(m.controls)
	clear(m.windows)
	m.controls = m.controls[:0]
	m.windows = m.windows[:0]
}

func (m *pointer) setMenuRows(area image.Rectangle, rows []int) {
	if m.trackingMenu != nil && (area != m.listArea || !slices.Equal(rows, m.menuRows)) {
		m.scrolled = time.Now()
		m.cancelAction()
	}
	m.listArea, m.menuRows = area, rows
}

func (a *app) control(x, y, width int, invoke func()) image.Rectangle {
	r := image.Rect(x, y, x+width, y+1)
	a.mouse.controls = append(a.mouse.controls, control{actionTarget: actionTarget{rect: r}, invoke: invoke})
	return r
}

// Buttons and actionable rows wait for release. Scrollbars, text fields
// and window drags still take ownership on mouse-down.
func (a *app) actionControl(x, y, width int, name string, invoke, double func()) bool {
	m := &a.mouse
	target := actionTarget{image.Rect(x, y, x+width, y+1), name, a.inputOwner()}
	m.controls = append(m.controls, control{target, invoke, double})
	return m.pressed == target && m.inside
}

// A press owns the entire gesture, even if it closes a modal layer.
// Cancellation drops the preview but consumes motion until button-up.
func (a *app) cancelDrag() {
	if a.mouse.drag != nil {
		a.draft = nil
		a.mouse.drag = nil
	}
}

// Dispatch every event. Program input waits for damage and passive menu motion can reuse the previous
// frame in place. A button release can commit a gesture even on the same row.
func (a *app) dispatchInput(ev tcell.Event) bool {
	m := &a.mouse
	e, mouse := ev.(*tcell.EventMouse)
	grid := mouse && m.program
	hover := mouse && e.Buttons() == tcell.ButtonNone && m.trackingMenu != nil &&
		!m.held && m.pressed.name == "" && m.drag == nil && m.selecting == nil && m.thumbOffset == 0 &&
		!a.pasting && !a.loading && !a.switching && m.size == image.Pt(a.screen.Size())
	before := a.menuPosition
	a.inputEvent(ev)
	if grid {
		return !a.programVisible() && !a.recalling()
	}
	return !hover || before != a.menuPosition
}

func (a *app) mouseEvent(e *tcell.EventMouse) {
	m := &a.mouse
	if m.disabled {
		return
	}
	buttons := e.Buttons()
	if m.canceled || !e.When().After(m.programChanged) {
		if buttons == 0 {
			m.canceled = false
			m.held = false
			m.button = 0
			m.cancelAction()
		} else if buttons&pointerButtons != 0 {
			m.canceled = true
		}
		return
	}
	if m.program {
		a.programMouse(e)
		return
	}
	// The IDE ignores secondary presses, but owns their motion and release
	// even if a keyboard command returns to the program mid-gesture.
	if a.job != nil && a.job.program != nil && buttons&(pointerButtons&^tcell.ButtonPrimary) != 0 {
		m.cancelProgram()
		m.canceled = true
		return
	}
	p := image.Pt(e.Position())
	if buttons != tcell.ButtonNone && !m.held {
		// Only a visible footer control may use a pending command.
		footerHit := buttons == tcell.Button1 && p.Y == m.size.Y-1 &&
			slices.ContainsFunc(m.controls, func(c control) bool { return p.In(c.rect) })
		if a.topic == nil && !footerHit {
			a.localNav = false
			a.prefix = pendingPrefix{}
		}
		a.interruptPaste()
	}
	// Wheel ticks navigate the dropdown. Clicks and hover target its rows.
	stale := !e.When().After(a.inputInvalidated) || !e.When().After(m.menuChanged)
	if buttons == tcell.Button1 && !m.held && p.Y == m.size.Y-1 {
		stale = stale || slices.ContainsFunc(m.footer, func(hit footerHit) bool {
			return p.In(hit.rect) && !e.When().After(hit.since)
		})
	}
	if buttons != tcell.WheelUp && buttons != tcell.WheelDown {
		stale = stale || !e.When().After(m.scrolled)
	}
	if (p.Y == m.size.Y-1 || a.prompt == promptPalette) && !e.When().After(a.discoveryEnded) {
		// A queued press could hit a different command. For a press we
		// already tracked, releaseAction checks the target after redraw.
		tracked := a.prompt == promptPalette && m.pressed.name != ""
		stale = stale || !tracked
	}
	if m.size != image.Pt(a.screen.Size()) || a.loading || a.pasting || stale {
		m.cancelAction()
		a.cancelDrag()
		m.thumbOffset = 0
		if buttons == 0 || buttons == tcell.Button1 {
			m.held = buttons != 0
		}
		return
	}
	switch buttons {
	case tcell.ButtonNone:
		if !m.held && m.trackingMenu != nil {
			a.hoverMenu(p)
		}
		m.held = false
		if d := m.selecting; d != nil {
			d.extend(p)
			a.finishSelection(d, e.When())
			return
		}
		if m.pressed.name != "" {
			m.releaseAction(p, e.When())
			return
		}
		m.thumbOffset = 0
		if m.drag != nil {
			a.dragTo(p)
			if a.draft != nil && a.draft.rect != m.drag.rect {
				a.adjustKey(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			}
			a.cancelDrag()
		}
	case tcell.Button1:
		if m.held {
			if m.selecting != nil {
				m.selecting.extend(p)
				return
			}
			m.inside = p.In(m.pressed.rect)
			if m.thumbOffset != 0 && m.listSlide != nil && a.topic == nil {
				m.listSlide(p.Y - m.thumbOffset + 1)
			}
			if m.drag != nil {
				a.dragTo(p)
			}
			return
		}
		m.held, m.pressedAt = true, e.When()
		a.mousePress(p)
		if m.pressed.name == "" && m.selecting == nil {
			m.cancelAction()
		}
	case tcell.WheelUp, tcell.WheelDown:
		m.cancelAction()
		if !m.held && a.topic == nil && m.listWheel != nil && p.In(m.listArea) {
			key := tcell.KeyDown
			if buttons == tcell.WheelUp {
				key = tcell.KeyUp
			}
			m.listWheel(key)
			return
		}
		if !m.held && a.editable() {
			a.interruptNavigation()
			a.dismissLanguage()
			a.wheel(p, buttons)
		}
	default:
		m.cancelAction()
		a.cancelDrag()
	}
}

func (a *app) mousePress(p image.Point) {
	m := &a.mouse
	if !p.In(image.Rectangle{Max: m.size}) || m.size.X < 40 || m.size.Y < 14 {
		return
	}
	if a.topic != nil || a.prompt != "" {
		for _, c := range m.controls {
			if p.In(c.rect) {
				if c.name != "" {
					m.pressed, m.inside = c.actionTarget, true
					return
				}
				c.invoke()
				break
			}
		}
		return
	}
	if (a.draft != nil || (a.view != "" && a.menu < 0 && p.Y != 0)) && p.Y != m.size.Y-1 {
		return
	}
	if p.Y != m.size.Y-1 {
		a.interruptNavigation()
		popup := a.lang.popup.visible()
		a.dismissLanguage()
		if popup && p.Y != 0 {
			return
		}
	}
	for _, c := range m.controls {
		if p.In(c.rect) {
			if c.name != "" {
				m.pressed, m.inside = c.actionTarget, true
				return
			}
			c.invoke()
			return
		}
	}
	if a.menu >= 0 {
		a.closeMenus()
		return
	}
	if !a.editable() {
		return
	}
	if v, ok := a.windowAt(p); ok {
		a.pressWindow(v, p)
	}
}

func (a *app) windowAt(p image.Point) (viewport, bool) {
	for _, v := range slices.Backward(a.mouse.windows) {
		if p.In(v.rect) {
			// An inactive window can be drawn at clamped offsets after a
			// resize. Adopt them before moving its cursor.
			v.doc.top, v.doc.left = v.first, v.left
			a.raise(v.doc)
			a.status = ""
			return v, true
		}
	}
	return viewport{}, false
}

func (a *app) pressWindow(v viewport, p image.Point) {
	r := v.rect
	resize := p == r.Max.Sub(image.Pt(1, 1))
	if resize || p.Y == r.Min.Y {
		if !a.tiled || canTile(a.desktop(), len(a.windows)) {
			a.mouse.drag = &drag{viewport: v, origin: p, resize: resize}
		}
		return
	}
	if p.X == r.Max.X-1 && p.Y < r.Max.Y-1 && v.doc.Len() > v.rows() {
		thumb := v.thumb()
		switch {
		case p.Y < thumb.Min.Y:
			v.scrollTo(v.first - v.rows())
		case p.Y >= thumb.Max.Y:
			v.scrollTo(v.first + v.rows())
		default:
			a.mouse.drag = &drag{viewport: v, origin: p, scroll: true}
		}
		return
	}
	if !p.In(r.Inset(1)) {
		return
	}
	pos := v.sourcePosition(p)
	v.doc.Move(pos.Row, pos.Col)
	if p.X >= v.start && v.first+p.Y-r.Min.Y-1 < v.doc.Len() {
		a.mouse.selecting = &sourceDrag{viewport: v, anchor: pos, last: p}
	}
}

// Keep the pointer tied to the original window, including when the drag
// crosses another window or its controls. Clamp to the visible source edges.
func (v viewport) sourcePosition(p image.Point) editor.Position {
	row := v.first + max(0, min(v.rows()-1, p.Y-v.rect.Min.Y-1))
	row = min(row, v.doc.Len()-1)
	col := 0
	if p.X >= v.start {
		cell := min(p.X, v.rect.Max.X-1) - v.start + v.left
		col = v.sourceColumn(v.doc.Line(row), cell)
	}
	return editor.Position{Row: row, Col: col}
}

func (d *sourceDrag) extend(p image.Point) {
	// The cursor may have scrolled the view since the last report.
	// Button-up at the same cell must not extend into newly revealed text.
	if p == d.last {
		return
	}
	d.last, d.moved = p, true
	// A gutter click goes to column zero. Dragging into the gutter
	// stops at the first visible cell, even on a scrolled line.
	p.X = max(p.X, d.start)
	d.left = d.doc.left
	pos := d.sourcePosition(p)
	d.doc.Move(pos.Row, pos.Col)
	d.doc.SelectFrom(d.anchor)
}

func (a *app) finishSelection(d *sourceDrag, when time.Time) {
	m := &a.mouse
	last := m.lastClick
	m.cancelAction()
	if d.moved {
		return
	}
	cell := image.Rectangle{Min: d.last, Max: d.last.Add(image.Pt(1, 1))}
	click := actionTarget{cell, "source", a.inputOwner()}
	if last == click && when.Sub(m.lastWhen) <= doubleClickInterval {
		selectSourceWord(d.doc)
		return
	}
	m.lastClick, m.lastWhen = click, when
}

// Use the editor's identifier rule on the leading rune of each displayed
// grapheme so replacing a selected word never strands a combining mark.
func selectSourceWord(d *document) {
	col, start := 0, 0
	g := uniseg.NewGraphemes(d.Line(d.Row()))
	for g.Next() {
		word := editor.WordRune(g.Runes()[0])
		if !word && col >= d.Col() {
			break
		}
		col += len(g.Runes())
		if !word {
			start = col
		}
	}
	if start <= d.Col() && d.Col() < col {
		d.Move(d.Row(), col)
		d.SelectFrom(editor.Position{Row: d.Row(), Col: start})
	}
}

// Both halves of a wide glyph and all cells of a tab belong to its
// leading rune. Keep combining sequences together.
func (v viewport) sourceColumn(line string, cell int) int {
	col, x := 0, 0
	g := uniseg.NewGraphemes(line)
	for g.Next() {
		x = nextSourceCell(g, x, v.tabWidth)
		if x > cell {
			break
		}
		col += len(g.Runes())
	}
	return col
}

func (a *app) dragTo(p image.Point) {
	d := a.mouse.drag
	delta := p.Sub(d.origin)
	if d.scroll {
		if delta.Y == 0 {
			d.scrollTo(d.first)
			return
		}
		thumb := d.thumb()
		travel := d.rows() - thumb.Dy()
		offset := thumb.Min.Y - d.rect.Min.Y - 1 + delta.Y
		d.scrollTo((offset*(d.doc.Len()-d.rows()) + travel/2) / travel)
		return
	}
	r, area := d.rect, a.desktop()
	if d.resize {
		r.Max.X = max(r.Min.X+minWidth, min(area.Max.X, r.Max.X+delta.X))
		r.Max.Y = max(r.Min.Y+minHeight, min(area.Max.Y, r.Max.Y+delta.Y))
	} else {
		r = fit(r.Add(delta), area)
	}
	if r != d.rect || a.draft != nil {
		a.draft = &adjustment{rect: r, resize: d.resize}
	}
}

// Reuse the active layer's keyboard path, including disabled commands,
// pending picker actions and the unsaved-changes review.
func (a *app) hintControl(x, y, size int, h hint) {
	bind := func(x, n int, c command) {
		run := func() {
			if c.id == cmdHelp {
				a.contextualHelp()
				return
			}
			if c.key == 0 {
				a.execute(c.id)
				return
			}
			a.key(c.keyEvent())
		}
		if a.prompt != "" || a.topic != nil {
			a.actionControl(x, y, n, "hint:"+h.key+" "+h.label, run, nil)
			return
		}
		rect := a.control(x, y, n, run)
		m := &a.mouse
		m.nextFooter = append(m.nextFooter, footerHit{rect: rect, binding: c})
	}
	if h.binding.key != 0 || h.binding.id != "" {
		bind(x, size, h.binding)
		return
	}
	// Split directional hints at the printed second key.
	var first, second tcell.Key
	split := 1
	switch h.key {
	case "↑↓":
		first, second = tcell.KeyUp, tcell.KeyDown
	case "←→":
		first, second = tcell.KeyLeft, tcell.KeyRight
	case "PgUp/Dn":
		first, second, split = tcell.KeyPgUp, tcell.KeyPgDn, 4
	default:
		return
	}
	bind(x, split, command{key: first})
	bind(x+split, size-split, command{key: second})
}

func (v viewport) rows() int { return v.rect.Dy() - 2 }

// Use the right frame between the corners. A long document
// always leaves at least one cell of travel, even with only one hidden row.
func (v viewport) thumb() image.Rectangle {
	rows := v.rows()
	last := v.doc.Len() - rows
	height := max(1, rows*rows/v.doc.Len())
	y := v.rect.Min.Y + 1 + (min(v.first, last)*(rows-height)+last/2)/last
	return image.Rect(v.rect.Max.X-1, y, v.rect.Max.X, y+height)
}

func (a *app) scrollbar(v viewport, border tcell.Style) {
	if v.doc.Len() <= v.rows() || a.job != nil {
		return
	}
	thumb := v.thumb()
	for y := v.rect.Min.Y + 1; y < v.rect.Max.Y-1; y++ {
		glyph := "░"
		if y >= thumb.Min.Y && y < thumb.Max.Y {
			glyph = "█"
		}
		a.cells.Put(thumb.Min.X, y, glyph, border)
	}
}

// Keep the cursor where it is until it would leave the viewport. This
// preserves scroll on redraw and makes the next edit land on visible text.
func (v viewport) scrollTo(first int) {
	d := v.doc
	d.top = max(0, min(first, d.Len()-v.rows()))
	d.Move(max(d.top, min(d.Row(), d.top+v.rows()-1)), d.Col())
}

func (a *app) wheel(p image.Point, button tcell.ButtonMask) {
	if v, ok := a.windowAt(p); ok && v.doc.Len() > v.rows() {
		delta := 3
		if button == tcell.WheelUp {
			delta = -delta
		}
		v.scrollTo(v.first + delta)
	}
}

const pointerButtons = tcell.Button1 | tcell.Button2 | tcell.Button3 | tcell.Button4 | tcell.Button5 | tcell.Button6 | tcell.Button7 | tcell.Button8

// Keep consuming the old gesture even when the grid is covered or gone.
func (m *pointer) cancelProgram() {
	if m.button != 0 || m.held {
		m.canceled = true
	}
	m.button = 0
	m.held = false
	m.cancelAction()
}

func (a *app) programMouse(e *tcell.EventMouse) {
	m := &a.mouse
	down := e.Buttons() & pointerButtons
	// tcell can report a competing button without releasing the first.
	if m.button != 0 && down != 0 && down != m.button {
		return
	}
	if !a.liveProgram() || a.menu >= 0 || a.topic != nil || a.prompt != "" || a.pasting || m.size.X < 40 || m.size.Y < 14 || m.size != image.Pt(a.screen.Size()) || !e.When().After(a.inputInvalidated) {
		m.canceled = down != 0
		m.button = 0
		return
	}
	p := a.job.program
	sent, err := p.screen.Mouse(e, m.button, p.transport.Send)
	if e.Buttons() == 0 {
		m.button = 0
	} else if down != 0 && m.button == 0 {
		if sent {
			m.button = down
		} else {
			m.canceled = true
		}
	}
	a.terminalInputError(err)
}

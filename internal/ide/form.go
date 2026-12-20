package ide

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

const focusMarker = "▶"

// A form is rebuilt from the dialog's draft for each event and frame.
// Declaration order is tab order. Each panel is one stop, and the first
// button is the default when enabled. A nil action is disabled.
type form struct {
	*formState
	inactive   bool // A help or history layer owns the visible focus.
	letter     func(rune) bool
	title      string
	fields     []formField
	panels     []formPanel
	buttons    []formButton
	shortcut   func(tcell.Key) bool
	width      int
	lines      []string
	list       *formList
	extra      []hint
	changed    func()
	focusField func()
	top        func(h, height int) (y int, fits bool)
	notice     string
	detail     string
}

type formState struct {
	localNav   bool
	focus      int
	listTop    int
	recall     int
	draftField textField
	history    *formList
}

type formField struct {
	label, short  string
	value         *textField
	history       *[]string
	formatHistory func([]string) func(int, int) string
}

type formPanel struct {
	title string
	// Checkboxes move independently of their values. Radio focus follows
	// the selected value instead.
	cursor  *int
	choices []formChoice
}

type formChoice struct {
	full, short       accessLabel
	checked, disabled bool
	choose            func()
}

func panelChoice(full, short string, checked, disabled bool, choose func()) formChoice {
	c := formChoice{markedLabel(full), markedLabel(short), checked, disabled, choose}
	if c.full.key != c.short.key {
		panic("inconsistent dialog mnemonic for " + full)
	}
	return c
}

type formButton struct {
	accessLabel
	run func()
}

func (p formPanel) current() int {
	if p.cursor != nil {
		return *p.cursor
	}
	for i, c := range p.choices {
		if c.checked {
			return i
		}
	}
	return 0
}

func (p formPanel) selectChoice(i int, activate bool) {
	c := p.choices[i]
	if c.disabled {
		return
	}
	if p.cursor != nil {
		*p.cursor = i
	}
	if p.cursor == nil || activate {
		c.choose()
	}
}

func (f form) field() *textField {
	if f.focus < len(f.fields) {
		return f.fields[f.focus].value
	}
	return nil
}

func (f form) move(i int) {
	if f.history == nil && i < len(f.fields) && f.focusField != nil {
		f.focusField()
	}
	if i != f.focus {
		f.recall = 0
	}
	f.focus = i
}

func (f form) buttonStart() int {
	n := len(f.fields) + len(f.panels)
	if f.list != nil {
		n++
	}
	return n
}

func (f form) activate(i int) {
	if run := f.buttons[i].run; run != nil {
		run()
	}
}

func (f form) button() int {
	return max(0, f.focus-f.buttonStart())
}

func (f form) clearProblems() {
	for _, field := range f.fields {
		field.value.problem = ""
	}
}

func (f form) paste(text string) {
	if f.history != nil {
		return
	}
	if field := f.field(); field != nil {
		f.recall = 0
		f.clearProblems()
		field.typeInput(text)
		if f.changed != nil {
			f.changed()
		}
	}
}

// Let the dialog owner handle Escape unless it unwinds history recall.
func (f form) handle(k *tcell.EventKey) bool {
	if f.history != nil {
		f.historyKey(k.Key())
		return true
	}
	if field := f.field(); field != nil {
		history := f.fields[f.focus].history
		if history != nil {
			// Leave Up and Down for the file list in Open.
			if f.list != nil {
				if k.Key() == tcell.KeyCtrlY {
					f.showHistory()
					return true
				}
			} else if k.Key() == tcell.KeyDown && f.recall == 0 {
				f.showHistory()
				return true
			} else if f.recallText(field, *history, k.Key()) {
				return true
			}
		}
	}
	if k.Key() == tcell.KeyEsc {
		return false
	}
	if f.shortcut == nil || !f.shortcut(k.Key()) {
		f.key(k)
	}
	return true
}

func (f form) typingInList() bool {
	return f.list != nil && f.list.typeRune != nil && f.focus == f.buttonStart()-1
}

func (f form) key(k *tcell.EventKey) {
	switch k.Key() {
	case tcell.KeyTab, tcell.KeyBacktab:
		count := f.buttonStart() + len(f.buttons)
		step := 1
		if k.Key() == tcell.KeyBacktab || k.Modifiers()&tcell.ModShift != 0 {
			step = -1
		}
		for i := f.focus; ; {
			i = (i + step + count) % count
			if i < f.buttonStart() || f.buttons[i-f.buttonStart()].run != nil {
				f.move(i)
				break
			}
		}
		return
	case tcell.KeyEnter:
		f.activate(f.button())
		return
	}
	if f.list != nil && f.focus < f.buttonStart() {
		switch k.Key() {
		case tcell.KeyHome, tcell.KeyEnd:
			if f.field() == nil {
				f.list.move(k.Key())
				return
			}
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
			f.list.move(k.Key())
			return
		}
	}
	if field := f.field(); field != nil {
		before := len(field.input)
		f.clearProblems()
		field.edit(k)
		if f.changed != nil && len(field.input) != before {
			f.changed()
		}
		return
	}
	letter := rune(0)
	if k.Key() == tcell.KeyRune {
		if k.Modifiers()&^tcell.ModShift != 0 {
			return
		}
		if f.typingInList() {
			f.list.typeRune(k.Rune())
			return
		}
		letter = unicode.ToLower(k.Rune())
		if f.letter != nil && f.letter(letter) {
			return
		}
	}
	if index := f.focus - len(f.fields); index < len(f.panels) {
		p := f.panels[index]
		i := p.current()
		switch k.Key() {
		case tcell.KeyUp, tcell.KeyLeft, tcell.KeyDown, tcell.KeyRight:
			step := 1
			if k.Key() == tcell.KeyUp || k.Key() == tcell.KeyLeft {
				step = -1
			}
			for range p.choices {
				i = (i + step + len(p.choices)) % len(p.choices)
				if !p.choices[i].disabled {
					p.selectChoice(i, false)
					break
				}
			}
			return
		}
		if letter == ' ' {
			p.selectChoice(i, true)
			return
		}
		for j, c := range p.choices {
			if c.full.key == letter {
				p.selectChoice(j, true)
				return
			}
		}
	} else if letter == ' ' && f.focus >= f.buttonStart() {
		f.activate(f.button())
		return
	}
	for _, b := range f.buttons {
		if letter != 0 && b.key == letter && b.run != nil {
			b.run()
			return
		}
	}
}

func (s *formState) recallText(field *textField, list []string, key tcell.Key) bool {
	if s.recall > 0 && key == tcell.KeyEsc {
		*field, s.recall = s.draftField, 0
		return true
	}
	if key != tcell.KeyUp && key != tcell.KeyDown {
		s.recall = 0
		return false
	}
	if len(list) == 0 {
		field.problem = "No history yet"
		return true
	}
	if s.recall == 0 {
		s.draftField = *field
	}
	if key == tcell.KeyUp {
		s.recall = min(len(list), s.recall+1)
	} else {
		s.recall = max(0, s.recall-1)
	}
	if s.recall == 0 {
		*field = s.draftField
		return true
	}
	*field = textField{input: []rune(list[s.recall-1])}
	field.caret = len(field.input)
	return true
}

func (f form) message() string {
	if f.notice != "" {
		return f.notice
	}
	for _, field := range f.fields {
		if field.value.problem != "" {
			return "! " + field.value.problem
		}
	}
	if f.recall > 0 {
		return fmt.Sprintf("History %d • Esc restores draft", f.recall)
	}
	return ""
}

func (a *app) formWidth(preferred int) int {
	w, _ := a.screen.Size()
	return floatingWidth(w, preferred)
}

// On compact screens trade the padding inside the frame for usable cells.
func formContent(width int) int {
	if width < 38 {
		return width - 2
	}
	return width - 4
}

func (a *app) formInner(preferred int) int {
	return formContent(a.formWidth(preferred))
}

// Reserve three desktop rows inside each bar, including room for the
// shadow. On short screens shrink the margins before reducing the page.
func formHeight(h int) int {
	const (
		preferredInset = 4 // bar plus three rows
		compactInset   = 2 // bar plus one row
		compactHeight  = 14
	)
	return min(h-2*compactInset, max(compactHeight, h-2*preferredInset))
}

func formInset(h int) int { return (h - formHeight(h)) / 2 }

// A standard form has two borders and one row of buttons.
func formBodyRows(h int) int { return formHeight(h) - 3 }

func (a *app) closeBox(x, y int) {
	style := a.palette[dialogText]
	if a.actionControl(x, y, 3, "close", func() { a.key(tcell.NewEventKey(tcell.KeyEsc, 0, 0)) }, nil) {
		style = a.palette[selection]
	}
	a.put(x, y, 3, "[■]", style)
}

// Lay panels out in pairs, sharing the taller panel's row count.
func (a *app) drawForm(w, h int, f form) {
	f.inactive = f.localNav || f.history != nil || a.topic != nil && f.formState != &a.topic.formState
	preferred := f.width
	if preferred == 0 {
		preferred = 64
	}
	width := floatingWidth(w, preferred)
	inner := formContent(width)
	// A small single-field form can use its regular labels at full size.
	narrow := width < 56 && (len(f.fields) != 1 || width < preferred)
	actions := f.buttonRows(inner, narrow)
	rows := len(f.fields) + len(f.lines) + 2 + len(actions)
	if f.list != nil {
		rows += f.list.page
		if f.list.title != "" {
			rows += 2
		}
	}
	limit := formHeight(h)
	panelRows, compactPanels := f.panelLayout(limit - rows)
	rows += panelRows
	// Bracket adjacent inputs when a blank separator would consume a margin.
	gaps := max(0, len(f.fields)-1)
	bracketed := gaps > 0 && rows+gaps > limit
	if !bracketed {
		rows += gaps
	}
	extra := 3 + (len(f.panels)+1)/2 // field margins, panel spacing and message
	roomy := rows+extra <= limit && f.list == nil && f.top == nil
	// Separate instructions from entry fields or fields from option panels.
	// The message row already separates the last control from the actions.
	spacer := len(f.panels) > 0 || len(f.fields) > 0 && len(f.lines) > 0
	if roomy {
		rows += extra
		if !spacer {
			rows--
		}
	}
	messageRow := f.list != nil && rows < limit
	if messageRow {
		rows++
	}
	shadows := len(actions) == 1 && rows < limit && (f.top == nil || h >= 25)
	if shadows {
		rows++
	}
	x, y := floatingX(w, width, (w-width)/2), (h-rows)/2
	if f.top != nil {
		var fits bool
		y, fits = f.top(h, rows)
		if !fits && shadows {
			// Give up the button shadows before covering the source match.
			shadows = false
			rows--
			y, _ = f.top(h, rows)
		}
	}
	st := a.palette[dialogText]
	border := dialogFrame
	if f.inactive {
		border = raisedFrame
	}
	a.box(x, y, width, rows, "", st, border)
	title := " " + f.title + " "
	a.put(x+max(6, (width-widthOf(title))/2), y, width-8, title, st)
	if !f.inactive {
		a.closeBox(x+2, y)
	}
	a.screen.HideCursor()

	left := x + (width-inner)/2
	row := y + 1
	if roomy {
		row++
	}
	for _, line := range f.lines {
		a.put(left, row, inner, line, st)
		row++
	}
	if roomy && spacer && len(f.panels) == 0 {
		row++
	}
	var historyX, historyY int
	for i, field := range f.fields {
		if i > 0 && !bracketed {
			row++
		}
		label, size := field.label, 17
		if narrow || f.list != nil {
			label, size = field.short, 10
		}
		if i == f.focus {
			if !f.inactive {
				a.put(left, row, 1, focusMarker, st)
			}
			historyX, historyY = left+size, row+1
		}
		a.put(left+2, row, size-2, label, st)
		fieldWidth := inner - size
		if field.history != nil {
			fieldWidth -= 2
			a.put(left+inner-2, row, 2, "▼ ", a.palette[inputText])
			a.control(left+inner-2, row, 1, func() {
				f.move(i)
				f.showHistory()
			})
		}
		clippedLeft, clippedRight := a.paintField(left+size, row, fieldWidth, field.value, i == f.focus && !f.inactive)
		if bracketed {
			if !clippedLeft {
				a.cells.Put(left+size, row, "[", a.palette[inputText])
			}
			a.cells.Put(left+inner-1, row, "]", a.palette[inputText])
		}
		if clippedLeft {
			a.control(left+size, row, 1, func() { f.move(i); field.value.caret = 0 })
		}
		if clippedRight {
			a.control(left+size+fieldWidth-1, row, 1, func() { f.move(i); field.value.caret = len(field.value.input) })
		}
		a.control(left+2, row, widthOf(label), func() { f.move(i) })
		a.control(left+size, row, fieldWidth, func() { f.move(i) })
		row++
	}
	if roomy && len(f.panels) > 0 {
		row++
	}
	stop := len(f.fields)
	column, columnWidth := left, inner*55/100
	for pair := range slices.Chunk(f.panels, 2) {
		if compactPanels {
			y := row
			for _, p := range pair {
				a.drawFormPanel(f, p, stop, column, y, narrow)
				y += len(p.choices)
				stop++
			}
			column += columnWidth
			continue
		}
		for i, p := range pair {
			px := left + i*columnWidth
			a.put(px+2, row, widthOf(p.title), p.title, a.palette[dialogText].Underline(true))
			a.drawFormPanel(f, p, stop, px, row+1, narrow)
			stop++
		}
		row += panelHeight(pair)
		if roomy {
			row++
		}
	}
	if compactPanels {
		row += panelRows
	}
	if f.list != nil {
		l := f.list
		a.drawFormList(l, left, row, inner, f, stop)
		row += l.page
		if l.title != "" {
			row += 2
		}
	}
	msg := excerpt(f.message(), 0, inner, false)
	if roomy || messageRow {
		style := a.palette[unavailable]
		if msg == "" && f.detail != "" {
			msg, style = f.detail, st
		}
		if strings.HasPrefix(msg, "! ") {
			style = a.palette[diagnosticText].Bold(true)
		}
		a.put(left, row, inner, msg, style)
		row++
	} else if msg != "" {
		a.put(left, y+rows-1, inner, msg, st)
	}
	offset := 0
	for _, buttons := range actions {
		a.drawFormButtons(f, left, row, inner, buttons, offset, shadows)
		offset += len(buttons)
		row++
	}
	if l := f.history; l != nil {
		a.mouse.controls = a.mouse.controls[:0]
		a.mouse.listWheel, a.mouse.listSlide = nil, nil
		historyY = min(historyY, h-formInset(h)-l.page-2)
		size := left + inner - historyX
		a.box(historyX, historyY, size, l.page+2, "", st, raisedFrame)
		f.inactive = a.topic != nil
		a.drawFormList(l, historyX, historyY, size, f, f.focus)
	}
}

// On short screens stack each pair of search groups in its own column
// without headings. Tab still visits the groups in declaration order.
func (f form) panelLayout(available int) (rows int, compact bool) {
	for pair := range slices.Chunk(f.panels, 2) {
		rows += panelHeight(pair)
	}
	if rows <= available || len(f.panels) != 4 {
		return rows, false
	}
	rows = 0
	for pair := range slices.Chunk(f.panels, 2) {
		rows = max(rows, len(pair[0].choices)+len(pair[1].choices))
	}
	return rows, true
}

func panelHeight(pair []formPanel) int {
	rows := 0
	for _, p := range pair {
		rows = max(rows, len(p.choices))
	}
	return rows + 1
}

func (a *app) drawFormPanel(f form, p formPanel, stop, px, row int, narrow bool) {
	for j, c := range p.choices {
		yy := row + j
		m := c.full
		if narrow {
			m = c.short
		}
		label := m.label
		if p.cursor != nil {
			label = checkOption(label, c.checked)
		} else if c.checked {
			label = "(•) " + label
		} else {
			label = "( ) " + label
		}
		base, accent := a.palette[dialogText], a.palette[mnemonicText]

		if !f.inactive && f.focus == stop && j == p.current() {
			base, accent = a.palette[selection], a.palette[selectedMnemonic]
			a.put(px, yy, 2, focusMarker+" ", base)
		}
		if c.disabled {
			a.put(px+2, yy, widthOf(label), label, a.palette[unavailable])
			continue
		}
		if !f.inactive && f.focus == stop {
			a.mnemonicAt(px+2, yy, label, len(label)-len(m.label)+m.underline, base, accent)
		} else {
			a.put(px+2, yy, widthOf(label), label, base)
		}
		a.control(px+2, yy, widthOf(label), func() { f.move(stop); p.selectChoice(j, true) })
	}
}

// Wrap complete actions, including a reserved focus cell, before drawing.
func (f form) buttonRows(width int, narrow bool) [][]string {
	rows := [][]string{{}}
	used := 0
	for i, b := range f.buttons {
		label := b.label
		if !narrow {
			label = " " + label + " "
		}
		if !f.inactive && i == f.button() && b.run != nil {
			label = "«" + label + "»"
		} else {
			label = "[" + label + "]"
		}
		n := widthOf(label) + 1
		if used+n > width {
			rows = append(rows, []string{})
			used = 0
		}
		rows[len(rows)-1] = append(rows[len(rows)-1], label)
		used += n
	}
	return rows
}

func (a *app) drawFormButtons(f form, x, y, width int, labels []string, offset int, shadows bool) {
	total := 0
	for _, label := range labels {
		total += widthOf(label) + 1
	}
	right := x + width
	gap := (width - total) / (len(labels) + 1)
	x += (width - total - gap*(len(labels)-1)) / 2
	for j, label := range labels {
		i := offset + j
		b := f.buttons[i]
		size := widthOf(label) + 1
		stop := f.buttonStart() + i
		base := a.palette[selection]
		start := x + 1
		if b.run == nil {
			a.put(start, y, size-1, label, a.palette[unavailable])
		} else {
			if !f.inactive && f.focus == stop {
				base = a.palette[inputText]
				a.put(x, y, 1, focusMarker, base)
				start = x
			}
			pressed := a.actionControl(start, y, x+size-start, "button:"+f.title+"/"+b.label, func() { f.move(stop); b.run() }, nil)
			at := x + 1
			if pressed {
				base = a.palette[inputText]
				if gap > 0 {
					at++
				} else {
					base = base.Reverse(true)
				}
			} else if shadows {
				if gap > 0 {
					a.put(x+size, y, 1, "▄", a.palette[dialogText])
				}
				a.put(x+2, y+1, min(size-1, right-x-2), strings.Repeat("▀", size-1), a.palette[dialogText])
			}
			accent := a.palette[selectedMnemonic]
			_, bg, _ := base.Decompose()
			if b.key != 0 && !f.inactive && f.field() == nil && !f.typingInList() {
				prefix := strings.Index(label, b.label)
				a.mnemonicAt(at, y, label, prefix+b.underline, base, accent.Background(bg))
			} else {
				a.put(at, y, size-1, label, base)
			}
		}
		x += size + gap
	}
}

func buttonHints(buttons []formButton) []hint {
	var out []hint
	for _, b := range buttons {
		if b.run != nil && b.key != 0 {
			out = append(out, hint{strings.ToUpper(string(b.key)), b.label, command{key: tcell.KeyRune, mnemonic: b.key}})
		}
	}
	return out
}

func (f form) hints() []hint {
	if f.history != nil {
		h := []hint{keyHint(tcell.KeyEnter, "Enter", "Select"), keyHint(tcell.KeyEsc, "Esc", "Back")}
		return f.history.hints(h, "Move")
	}
	traversal := []hint{keyHint(tcell.KeyTab, "Tab", "Next"), keyHint(tcell.KeyBacktab, "Shift+Tab", "Back")}
	if len(f.buttons)+f.buttonStart() == 1 {
		traversal = nil
	}
	escape := keyHint(tcell.KeyEsc, "Esc", "Cancel")
	var action []hint
	if b := f.buttons[f.button()]; b.run != nil {
		action = []hint{keyHint(tcell.KeyEnter, "Enter", b.label)}
	}
	h := slices.Concat(traversal, action, []hint{escape})
	if f.field() != nil && f.list != nil && f.fields[f.focus].history != nil {
		f.extra = append([]hint{keyHint(tcell.KeyCtrlY, "Ctrl+Y", "History")}, f.extra...)
	}
	if len(f.extra) > 0 {
		// Keep the current action and the way out ahead of traversal hints.
		h = slices.Concat(action, []hint{escape}, f.extra, traversal)
	}
	if f.list != nil && f.focus < f.buttonStart() {
		h = f.list.hints(h, "Select")
	}
	if f.field() != nil {
		if f.list != nil || f.fields[f.focus].history == nil {
			return h
		}
		return append(h, hint{key: "↑↓", label: "History"})
	}
	if f.focus < len(f.fields)+len(f.panels) {
		h = append(h, hint{key: "↑↓", label: "Move"})
		if f.panels[f.focus-len(f.fields)].cursor != nil {
			h = append(h, hint{"Space", "Toggle", command{key: tcell.KeyRune, mnemonic: ' '}})
		}
	}
	return h
}

// Browse a snapshot of the active field's history without touching its draft.
func (f form) showHistory() {
	field := f.fields[f.focus]
	items := slices.Clone(*field.history)
	if len(items) == 0 {
		f.field().problem = "No history yet"
		return
	}
	index := max(0, f.recall-1)
	row := func(i, width int) string { return shortName(items[i], width) }
	if field.formatHistory != nil {
		row = field.formatHistory(items)
	}
	f.history = &formList{index: &index, count: len(items), page: min(5, len(items)), title: "History", row: row, distinct: true,
		open: func() {
			text := items[index]
			f.history = nil
			f.recall = 0
			f.clearProblems()
			*field.value = textField{input: []rune(text)}
			field.value.caret = len(field.value.input)
			if f.changed != nil {
				f.changed()
			}
		}}
}

func (f form) historyKey(key tcell.Key) {
	switch key {
	case tcell.KeyEsc:
		f.history = nil
	case tcell.KeyEnter:
		f.history.open()
	case tcell.KeyHome, tcell.KeyEnd, tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
		f.history.move(key)
	}
}

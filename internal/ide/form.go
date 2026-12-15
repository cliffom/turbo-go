package ide

import (
	"fmt"
	"slices"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

// A form is rebuilt from the dialog's draft for each event and frame.
// Declaration order is tab order. Each panel is one stop, and the first
// button is the default. Only formState survives between frames.
type form struct {
	*formState
	title    string
	fields   []formField
	panels   []formPanel
	buttons  []formButton
	shortcut func(tcell.Key) bool
}

type formState struct {
	focus      int
	recall     int
	draftField textField
}

type formField struct {
	label, short string
	value        *textField
	history      *[]string
}

type formPanel struct {
	title string
	// Checkboxes move independently of their values. Radio focus follows
	// the selected value instead.
	cursor  *int
	choices []formChoice
}

type formChoice struct {
	label, short      string
	key               rune
	checked, disabled bool
	choose            func()
}

type formButton struct {
	label string
	key   rune
	run   func()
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
	f.clearProblems()
	if i != f.focus {
		f.recall = 0
	}
	f.focus = i
}

func (f form) button() int {
	return max(0, f.focus-len(f.fields)-len(f.panels))
}

func (f form) clearProblems() {
	for _, field := range f.fields {
		field.value.problem = ""
	}
}

func (f form) paste(text string) {
	if field := f.field(); field != nil {
		f.recall = 0
		f.clearProblems()
		field.typeInput(text)
	}
}

// Let the dialog owner handle Escape unless it unwinds history recall.
func (f form) handle(k *tcell.EventKey) bool {
	if field := f.field(); field != nil {
		history := f.fields[f.focus].history
		if history != nil && f.recallText(field, *history, k.Key()) {
			return true
		}
	}
	if k.Key() == tcell.KeyEsc {
		return false
	}
	f.clearProblems()
	if f.shortcut == nil || !f.shortcut(k.Key()) {
		f.key(k)
	}
	return true
}

func (f form) key(k *tcell.EventKey) {
	switch k.Key() {
	case tcell.KeyTab, tcell.KeyBacktab:
		count := len(f.fields) + len(f.panels) + len(f.buttons)
		step := 1
		if k.Key() == tcell.KeyBacktab || k.Modifiers()&tcell.ModShift != 0 {
			step = -1
		}
		f.move((f.focus + step + count) % count)
		return
	case tcell.KeyEnter:
		f.buttons[f.button()].run()
		return
	}
	if field := f.field(); field != nil {
		field.edit(k)
		return
	}
	letter := rune(0)
	if k.Key() == tcell.KeyRune {
		if k.Modifiers()&^tcell.ModShift != 0 {
			return
		}
		letter = unicode.ToLower(k.Rune())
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
			if c.key == letter {
				p.selectChoice(j, true)
				return
			}
		}
	} else if letter == ' ' {
		f.buttons[f.button()].run()
		return
	}
	for _, b := range f.buttons {
		if b.key == letter {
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
	for _, field := range f.fields {
		if field.value.problem != "" {
			return field.value.problem
		}
	}
	if f.recall > 0 {
		return fmt.Sprintf("History %d • Esc restores draft", f.recall)
	}
	return ""
}

// Lay panels out in pairs, sharing the taller panel's row count.
func (a *app) drawForm(w, h int, f form) {
	width := min(64, w-2)
	rows := len(f.fields) + 3
	for pair := range slices.Chunk(f.panels, 2) {
		rows += panelHeight(pair)
	}
	// Separate adjacent inputs even when both are empty. Reserve the footer
	// and use brackets when there isn't room for a blank row between fields.
	gaps := max(0, len(f.fields)-1)
	bracketed := gaps > 0 && rows+gaps >= h
	if !bracketed {
		rows += gaps
	}
	extra := 3 + (len(f.panels)+1)/2 // field margins, panel spacing and message
	roomy := h >= rows+extra+2
	if roomy {
		rows += extra
	}
	x, y := (w-width)/2, (h-rows)/2
	st := a.palette[dialogText]
	a.box(x, y, width, rows, " "+f.title+" ", st, raisedFrame)
	a.screen.HideCursor()
	narrow := width < 56
	left, inner := x+2, width-4
	row := y + 1
	if roomy {
		row++
	}
	for i, field := range f.fields {
		if i > 0 && !bracketed {
			row++
		}
		label, size := field.label, 17
		if narrow {
			label, size = field.short, 10
		}
		if i == f.focus {
			a.put(left, row, 1, "►", st)
		}
		a.put(left+2, row, size-2, label, st)
		fieldWidth := inner - size
		if field.history != nil {
			fieldWidth -= 2
			a.put(left+inner-2, row, 2, "▼ ", a.palette[inputText])
			a.control(left+inner-2, row, 2, func() {
				f.move(i)
				f.recallText(field.value, *field.history, tcell.KeyUp)
			})
		}
		a.paintField(left+size, row, fieldWidth, field.value, i == f.focus)
		if bracketed {
			a.screen.Put(left+size, row, "[", a.palette[inputText])
			a.screen.Put(left+inner-1, row, "]", a.palette[inputText])
		}
		a.control(left, row, size+fieldWidth, func() { f.move(i) })
		row++
	}
	if roomy {
		row++
	}
	stop := len(f.fields)
	for pair := range slices.Chunk(f.panels, 2) {
		for i, p := range pair {
			a.drawFormPanel(f, p, stop, left+i*inner*55/100, row, narrow)
			stop++
		}
		row += panelHeight(pair)
		if roomy {
			row++
		}
	}
	msg := f.message()
	if roomy {
		a.put(left, row, inner, msg, a.palette[unavailable])
		row++
	} else if msg != "" {
		a.put(left, y+rows-1, inner, msg, st)
	}
	a.drawFormButtons(f, left, row, inner, narrow)
}

func panelHeight(pair []formPanel) int {
	rows := 0
	for _, p := range pair {
		rows = max(rows, len(p.choices))
	}
	return rows + 1
}

func (a *app) drawFormPanel(f form, p formPanel, stop, px, row int, narrow bool) {
	a.put(px+2, row, widthOf(p.title), p.title, a.palette[dialogText].Underline(true))
	for j, c := range p.choices {
		yy := row + 1 + j
		label := c.label
		if narrow {
			label = c.short
		}
		if p.cursor != nil {
			label = checkOption(label, c.checked)
		} else if c.checked {
			label = "(•) " + label
		} else {
			label = "( ) " + label
		}
		base, accent := a.palette[dialogText], a.palette[mnemonicText]

		if f.focus == stop && j == p.current() {
			base, accent = a.palette[selection], a.palette[selectedMnemonic]
			a.put(px, yy, 2, "► ", base)
		}
		if c.disabled {
			a.put(px+2, yy, widthOf(label), label, a.palette[unavailable])
			continue
		}
		a.mnemonic(px+2, yy, label, c.key, base, accent)
		a.control(px, yy, widthOf(label)+2, func() { f.move(stop); p.selectChoice(j, true) })
	}
}

func (a *app) drawFormButtons(f form, x, y, width int, narrow bool) {
	labels := make([]string, len(f.buttons))
	total := 0
	for i, b := range f.buttons {
		label := b.label
		if !narrow {
			label = " " + label + " "
		}
		if i == 0 {
			label = "«" + label + "»"
		} else {
			label = "[" + label + "]"
		}
		labels[i] = label
		total += widthOf(label) + 1
	}
	gap := (width - total) / (len(labels) + 1)
	x += (width - total - gap*(len(labels)-1)) / 2
	for i, b := range f.buttons {
		size := widthOf(labels[i]) + 1
		stop := len(f.fields) + len(f.panels) + i
		base := a.palette[selection]
		start := x + 1
		if f.focus == stop {
			base = a.palette[inputText]
			a.put(x, y, 1, "►", base)
			start = x
		}
		a.mnemonic(x+1, y, labels[i], b.key, base, a.palette[selectedMnemonic])
		a.control(start, y, x+size-start, func() { f.move(stop); b.run() })
		x += size + gap
	}
}

func (f form) hints() []hint {
	h := []hint{keyHint(tcell.KeyTab, "Tab", "Next"), keyHint(tcell.KeyBacktab, "Shift+Tab", "Back"), keyHint(tcell.KeyEnter, "Enter", f.buttons[f.button()].label), keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	if f.field() != nil {
		if f.fields[f.focus].history == nil {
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

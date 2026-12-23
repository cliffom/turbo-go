package ide

import (
	"fmt"
	"image"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"weak"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) fill(x, y, n int, st tcell.Style) {
	for i := 0; i < n; i++ {
		a.cells.Put(x+i, y, " ", st)
	}
}

func printableASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// Match put, which draws zero-width clusters and controls as a space.
func displayCells(s string) int {
	if printableASCII(s) {
		return len(s)
	}
	_, cells := leadingCells(s, math.MaxInt)
	return cells
}

func (a *app) put(x, y, width int, s string, st tcell.Style) {
	a.putMatches(x, y, width, s, st, nil)
}

// Color a whole display cell when any rune in its grapheme matched.
func (a *app) putMatches(x, y, width int, s string, st tcell.Style, matches []int) {
	g := uniseg.NewGraphemes(s)
	for g.Next() && width > 0 {
		glyph, w := g.Str(), g.Width()
		if w == 0 || unicode.IsControl(g.Runes()[0]) {
			glyph = " "
			w = 1
		}
		if w > width {
			break
		}
		style := st
		if len(matches) > 0 {
			_, end := g.Positions()
			for len(matches) > 0 && matches[0] < end {
				yellow, _, _ := a.palette[statusText].Decompose()
				style = st.Foreground(yellow)
				matches = matches[1:]
			}
		}
		a.cells.Put(x, y, glyph, style)
		x += w
		width -= w
	}
}

type frame uint8

const (
	doubleFrame frame = iota
	singleFrame
	raisedFrame
	dialogFrame
)

func (a *app) box(x, y, w, h int, title string, st tcell.Style, kind frame) {
	raised := kind == raisedFrame || kind == dialogFrame
	if raised {
		// Only the right and bottom strips of the shadow are visible.
		screenWidth, screenHeight := a.screen.Size()
		shadow := shadowWidth(screenWidth)
		for row := y + 1; row < min(y+h, screenHeight-2); row++ {
			a.fill(x+w, row, shadow, a.palette[dropShadow])
		}
		if y+h < screenHeight-2 {
			a.fill(x+shadow, y+h, w, a.palette[dropShadow])
		}
	}
	corners := []rune("╔═╗║╚╝")
	if kind == singleFrame || kind == raisedFrame {
		corners = []rune("┌─┐│└┘")
	}
	for i := 0; i < h; i++ {
		// tcell paints a wide glyph from its first cell. Erase a glyph
		// straddling the left edge before replacing its second cell.
		if x > 0 {
			if _, style, width := a.cells.Get(x-1, y+i); width > 1 {
				a.cells.Put(x-1, y+i, " ", style)
			}
		}
		if i == 0 || i == h-1 {
			continue // The horizontal edges include the corners.
		}
		if raised {
			a.fill(x+1, y+i, w-2, st)
		}
		a.cells.Put(x, y+i, string(corners[3]), st)
		a.cells.Put(x+w-1, y+i, string(corners[3]), st)
	}
	edge := strings.Repeat(string(corners[1]), w-2)
	a.put(x, y, w, string(corners[0])+edge+string(corners[2]), st)
	a.put(x, y+h-1, w, string(corners[4])+edge+string(corners[5]), st)
	a.put(x+max(2, (w-uniseg.StringWidth(title))/2), y, w-4, title, st)
}

func widthOf(s string) int {
	n := 0
	for i, part := range strings.Split(s, "\t") {
		if i > 0 {
			n = nextTab(n, project.DefaultTabWidth)
		}
		n += uniseg.StringWidth(part)
	}
	return n
}

func (a *app) editors() {
	area := a.desktop()
	if a.job != nil && a.paused != nil && a.source == nil {
		// Never present the launch document as a different, unavailable frame.
		w := area.Dx()
		a.box(0, area.Min.Y, w, area.Dy(), " Paused ", a.palette[activeFrame], doubleFrame)
		a.put(2, area.Min.Y+1, w-4, a.status, a.palette[statusText])
		if a.paused.Path != "" {
			path := fmt.Sprintf("%s:%d", a.paused.Path, a.paused.Line)
			a.put(2, area.Min.Y+2, w-4, shortName(path, w-4), a.palette[sourceText])
		}
		return
	}
	if a.fullDesktopEditor() {
		a.editor(a.active(), area, a.status, nil)
		return
	}
	rects := a.restored(area)
	if rects == nil {
		status := a.status
		if status == "" {
			status = "Too small to tile"
		}
		a.editor(a.current(), area, status, nil)
		return
	}
	status := a.status
	if a.draft != nil {
		r := fit(a.draft.rect, area)
		rects[a.current()] = r
		status = fmt.Sprintf("%d×%d  [%d,%d]", r.Dx(), r.Dy(), r.Min.X+1, r.Min.Y)
	}
	// Cascade offsets repeat on crowded desktops. Skip fully covered
	// documents so scrolling never highlights a stack of hidden files.
	front := make(map[image.Rectangle]*document)
	layers := make([]image.Rectangle, len(a.stack))
	for i, d := range a.stack {
		layers[i] = rects[d]
		front[layers[i]] = d
	}
	for i, d := range a.stack {
		r := layers[i]
		if front[r] != d {
			continue
		}
		// Overlapping windows must cover text even under tabs and blank lines.
		if i > 0 && (!a.tiled || len(a.custom) > 0 || a.draft != nil) {
			for y := r.Min.Y + 1; y < r.Max.Y-1; y++ {
				a.fill(r.Min.X+1, y, r.Dx()-2, a.palette[sourceText])
			}
		}
		a.editor(d, r, status, layers[i+1:])
	}
}

// The renderer reserves a cell even for a standalone combining mark.
// Keep that fallback identical in source drawing, cursor and pointer geometry.
func nextSourceCell(g *uniseg.Graphemes, x, tabWidth int) int {
	if g.Str() == "\t" {
		return nextTab(x, tabWidth)
	}
	return x + max(1, g.Width())
}

// Measure the rune prefix without converting the hidden suffix to []rune.
func (a *app) cursorWidth(line string, col int) int {
	g := uniseg.NewGraphemes(line)
	x := 0
	for col > 0 && g.Next() {
		x = nextSourceCell(g, x, a.tabWidth)
		col -= utf8.RuneCountInString(g.Str())
	}
	return x
}

func (a *app) editor(b *document, rect image.Rectangle, status string, above []image.Rectangle) {
	x, top := rect.Min.X, rect.Min.Y
	w, bottom := rect.Dx(), rect.Max.Y
	active := b == a.active()
	kind, border := doubleFrame, a.palette[activeFrame]
	if !active {
		kind = singleFrame
	}
	if !active || !a.sourceFocused() {
		border = a.palette[inactiveFrame]
	}
	a.box(x, top, w, rect.Dy(), "", border, kind)
	emphasis := border
	if active {
		emphasis = a.palette[sourceText].Bold(true)
	}
	a.windowTitle(b, rect, emphasis)
	// Execution, breakpoint and diagnostic cells never shift the source.
	gutter := a.sourceGutter(b, x+4)
	start := gutter.start()
	rows, cols := rect.Dy()-2, rect.Max.X-start-1
	first := b.firstVisible(rows)
	gutter.extend(a, top+1, rows, b.Len()-first)
	cx := a.cursorWidth(b.Line(b.Row()), b.Col())
	left := max(0, min(cx, max(b.left, cx-cols+1)))
	// A resize under a navigation dialog must not change the starting viewport.
	if active && a.topic == nil && a.draft == nil && a.prompt == "" {
		b.top, b.left = first, left
	}
	v := viewport{doc: b, rect: rect, first: first, left: left, start: start, tabWidth: a.tabWidth}
	a.mouse.windows = append(a.mouse.windows, v)
	colors := a.sourceColors(b, active && a.sourceFocused() && a.draft == nil)
	issues := a.diagnosticLines(b, first, rows)
	offset := 0
	rightOverflow := false
	for i := 0; i < b.Len(); i++ {
		line := b.Line(i)
		if i >= first+rows {
			break
		}
		if i < first {
			offset += len(line) + 1
			continue
		}
		y := top + 1 + i - first
		point := b.Marked(i + 1)
		stopped := a.paused != nil && a.paused.Path == b.path && a.paused.Line == i+1
		bar := a.palette[lineNumber]
		if stopped {
			bar = a.palette[execution]
			a.fill(x+1, y, w-2, bar)
			marker := "▶"
			if a.inspectingCaller() {
				marker = "◆"
			}
			a.put(x+1, y, 1, marker, bar)
		}
		if point {
			dot := a.palette[breakpoint]
			if stopped {
				dot = bar
			}
			a.put(x+2, y, 1, "●", dot)
		}
		gutter.draw(a, i, y, bar, active && i == b.Row(), stopped)
		overflow := a.sourceLine(b, i, line, start, y, cols, left, offset, colors, bar, stopped, issues[i], above)
		if issues[i].fallback() {
			a.put(x+3, y, 1, "!", a.palette[diagnosticText])
		}
		if i == b.Row() {
			rightOverflow = overflow
		}
		offset += len(line) + 1
	}
	a.scrollbar(v, border)
	loc := fmt.Sprintf(" %d:%d ", b.Row()+1, cx+1)
	a.put(x+3, bottom-1, len(loc), loc, emphasis)
	if left > 0 {
		a.put(x+1, bottom-1, 1, "‹", border)
	}
	if rightOverflow {
		a.put(rect.Max.X-2, bottom-1, 1, "›", border)
	}
	if !active {
		return
	}
	if a.lastExport != "" && status == "Built "+a.lastExport {
		status = "Built " + shortName(a.lastExport, w-len(loc)-15)
	}
	if a.lang.query.Method == lsp.OrganizeImports {
		status = "Organizing… Esc cancels"
	}
	if status == breakpointSet {
		if full := status + " • " + commandByID(cmdDebug).menuKeys() + " to debug"; widthOf(full) <= w-len(loc)-9 {
			status = full
		}
	}
	status = a.markerNotice.fit(status, w-len(loc)-9)
	status = fitProblemStatus(status, w-len(loc)-9)
	if status == "" {
		if i := b.currentProblem(); i >= 0 {
			status = problemPreview(b.problems[i].Message, w-len(loc)-9)
		}
	}
	notice := a.lang.status
	if a.lang.offline {
		available := w - len(loc) - 9
		if status != "" {
			available -= widthOf(status + " • ")
		}
		notice = recoveryHint(available)
	} else if a.lang.restarted {
		notice = "gopls ready"
	}
	if notice != "" && a.draft == nil {
		if status == "" {
			status = notice
		} else if uniseg.StringWidth(status+" • "+notice) <= w-len(loc)-9 {
			status += " • " + notice
		}
	}
	if status == "" && a.target.Dir == "" && a.targetHint != "" {
		if a.targetHint == noCommand {
			status = setupRoute(cmdNew)
		} else {
			status = setupRoute(cmdTarget)
		}
	}
	if status == "" && b.path == "" {
		status = scratchHint(w - len(loc) - 9)
	}
	if status != "" {
		a.put(x+4+len(loc), bottom-1, w-len(loc)-7, " "+prefixCells(status, w-len(loc)-9)+" ", a.palette[statusText])
	}
	if a.sourceFocused() {
		a.lang.popup.cursor = image.Pt(start+cx-left, top+1+b.Row()-first)
		a.screen.ShowCursor(start+cx-left, top+1+b.Row()-first)
	}
}

// A gutter shares its geometry with the viewport, including mouse hit testing.
type sourceGutter struct {
	from, divider int
}

func (a *app) sourceGutter(d *document, from int) sourceGutter {
	d.digits = max(3, d.digits, len(strconv.Itoa(d.Len())))
	g := sourceGutter{from: from, divider: from}
	if a.lineNumbers {
		g.divider += d.digits
	}
	return g
}

func (g sourceGutter) start() int { return g.divider + 1 }

// Continue the divider through the unused rows below the file.
func (g sourceGutter) extend(a *app, top, rows, used int) {
	for i := used; i < rows; i++ {
		a.put(g.divider, top+i, 1, "│", a.palette[lineNumber])
	}
}

func (g sourceGutter) draw(a *app, row, y int, style tcell.Style, current, fullRow bool) {
	rule := a.palette[lineNumber]
	if fullRow {
		rule = style
	}
	if current {
		if style == a.palette[lineNumber] {
			style = a.palette[currentLine]
		} else if style == style.Bold(true) {
			// The limited palette already uses bold for execution.
			style = style.Reverse(true)
		} else {
			style = style.Bold(true)
		}
	}
	if digits := g.divider - g.from; digits > 0 {
		a.put(g.from, y, digits, fmt.Sprintf("%*d", digits, row+1), style)
	} else if current {
		rule = style
	}
	a.put(g.divider, y, 1, "│", rule)
}

// sourceLine reports right overflow and records which diagnostics are visible.
func (a *app) sourceLine(b *document, row int, line string, start, y, cols, left, offset int, colors lineColors, bar tcell.Style, marked bool, issues diagnosticLine, above []image.Rectangle) bool {
	lo, hi, selected := b.Highlight(row)
	var current span
	spans, shift := colors.lexical(offset)
	x, col := 0, 0
	g := uniseg.NewGraphemes(line)

	for g.Next() {
		if x >= left+cols {
			return true
		}
		pos, _ := g.Positions()
		if s, ok := spans[offset+pos-shift]; ok {
			current = s
			current.end += shift
		} else if s, ok := colors.names[offset+pos]; ok {
			current = s
		}
		st := a.palette[sourceText]
		if current.end > offset+pos {
			st = a.palette[current.role]
		}
		if offset+pos == colors.partner {
			st = a.palette[bracketMatch]
		}
		if marked {
			st = bar
		}
		next := col + len(g.Runes())
		paint := col < hi && next > lo
		if paint {
			if selected {
				st = a.palette[selection]
			} else {
				st = a.palette[selectedMnemonic].Underline(true)
			}
		}
		end := nextSourceCell(g, x, a.tabWidth)
		tab := g.Str() == "\t"
		visible := x >= left && end <= left+cols || tab && end > left
		if visible {
			st, underline := issues.style(st, col, next)
			from, to := start+max(x, left)-left, start+min(end, left+cols)-left
			if underline && underlineVisible(above, y, from, to, tab) {
				issues.reveal(col, next)
			}
			if tab && (paint || underline) {
				a.fill(from, y, to-from, st)
			} else if !tab {
				glyph := g.Str()
				if unicode.IsControl(g.Runes()[0]) {
					glyph = " "
				}
				a.cells.Put(start+x-left, y, glyph, st)
			}
		}
		col = next
		x = end
	}
	if selected && hi > col && x >= left && x < left+cols {
		a.cells.Put(start+x-left, y, " ", a.palette[selection])
	}
	return x > left+cols
}

func (a *app) panel(w, h int) {
	y := h - 7
	lines := a.paused.Locals
	count := strconv.Itoa(len(lines))
	if len(lines) > 4 {
		count = "1–4 of " + count
	}
	title := " Locals • " + count + " "
	if route := commandByID(cmdLocals).menuKeys(); widthOf(title+route)+3 <= w-4 {
		title += "• " + route + " "
	}
	if len(a.watches) > 0 && a.paused.Selected != 0 {
		watches := a.watchLines()
		title = " Locals / Watches • " + commandByID(cmdLocals).menuKeys() + " "
		lines = append(lines[:min(len(lines), 2):min(len(lines), 2)], watches[:min(len(watches), 2)]...)
	}
	a.box(0, y, w, 6, title, a.palette[activeFrame], doubleFrame)
	if len(lines) == 0 {
		lines = []string{"(no local variables)"}
	}
	for i, line := range lines[:min(4, len(lines))] {
		a.put(2, y+1+i, w-4, line, a.palette[sourceText])
	}
}

// Keep the whole raised surface, including its shadow, between the
// window frame and the scrollbar. A one-cell shadow at minimum width
// leaves 36 columns for the frame, its content and keyboard shortcuts.
func shadowWidth(w int) int {
	if w <= 40 {
		return 1
	}
	return 2
}

func floatingWidth(w, preferred int) int {
	return min(preferred, max(40, w)-3-shadowWidth(w))
}

func floatingX(w, width, preferred int) int {
	return max(1, min(preferred, w-2-shadowWidth(w)-width))
}

func overlayWidth(w int) int { return floatingWidth(w, 74) }

func (a *app) overlay(w, h int) {
	a.screen.HideCursor()
	if a.view == viewUserScreen {
		if a.acceptingInput() {
			h--
			a.drawField(0, h-1, w, &a.job.line)
		}
		lines := strings.Split(strings.TrimSuffix(a.output, "\n"), "\n")
		a.scroll = min(a.scroll, max(0, len(lines)-h+2))
		start := max(0, len(lines)-h+2-a.scroll)
		for y := 1; y < h-1; y++ {
			a.fill(0, y, w, a.palette[programOutput])
			if i := start + y - 1; i < len(lines) {
				a.put(0, y, w, lines[i], a.palette[programOutput])
			}
		}
		return
	}
	if a.view == viewProblems {
		a.drawProblems(w, h)
		return
	}
	rows := a.items
	list := a.view == viewMessages
	selected, offset := a.selected, a.messageOffset
	if a.view == viewHelp {
		a.index.resize(w, &a.scroll, a.helpRows)
		if a.index.open {
			a.drawRows(w, h, "Index", a.index.list(h-6), false, 0, 0, 0)
			return
		}
		rows = a.helpRows(w)
	}
	if !list {
		a.scroll = min(a.scroll, max(0, len(rows)-(h-6)))
	}
	a.drawRows(w, h, a.view, rows, list, selected, offset, a.scroll)
}

func (a *app) drawRows(w, h int, title string, rows []string, list bool, selected, offset, scroll int) {
	n := min(h-6, len(rows))
	width := overlayWidth(w)
	x, y := floatingX(w, width, (w-width)/2), (h-n-2)/2
	a.box(x, y, width, n+2, " "+title+" ", a.palette[dialogText], raisedFrame)
	start := 0
	if list {
		start = max(0, selected-n+1)
	} else {
		start = scroll
	}
	if len(rows) > n {
		info := fmt.Sprintf(" %d–%d / %d ", start+1, start+n, len(rows))
		a.put(x+width-3-uniseg.StringWidth(info), y+n+1, width-4, info, a.palette[dialogText])
	}
	a.paintRows(x, y, width, start, n, rows, list, selected, offset)
}

func (a *app) paintRows(x, y, width, start, n int, rows []string, list bool, selected, offset int) {
	for i := 0; i < n; i++ {
		st := a.palette[dialogText]
		if list {
			if start+i == selected {
				st = a.palette[selectedDiagnostic]
			} else if diagnostic.MatchString(rows[start+i]) {
				st = a.palette[diagnosticText]
			}
		}
		a.fill(x+1, y+1+i, width-2, st)
		row := rows[start+i]
		if list && start+i == selected {
			a.put(x+1, y+1+i, 1, "›", st)
			r := []rune(row)
			row = string(r[min(len(r), offset):])
		}
		a.put(x+2, y+1+i, width-4, row, st)
	}
}

// Both the terminal and the modal scratch buffer use tcell's cell semantics.
type cellSurface interface {
	Fill(rune, tcell.Style)
	Put(int, int, string, tcell.Style) (string, int)
	Get(int, int) (string, tcell.Style, int)
}

func (a *app) beginModalFrame(w, h int) {
	// Keep the buffer alive across redraws and nested dialogs. A quick reopen
	// can reuse it until the garbage collector reclaims it.
	if a.modalCells == nil {
		a.modalCells = a.lastModalCells.Value()
		if a.modalCells == nil {
			a.modalCells = new(tcell.CellBuffer)
			a.lastModalCells = weak.Make(a.modalCells)
		}
	}
	a.modalCells.Resize(w, h)
	a.cells = a.modalCells
}

// Clearing the terminal before repainting the editor marks unchanged glyphs
// dirty. Compose the layers first so tcell sees only the final cell values.
func (a *app) flushModal(w, h int) {
	a.cells = a.screen
	for y := range h {
		for x := range w {
			glyph, style, _ := a.modalCells.Get(x, y)
			a.screen.Put(x, y, glyph, style)
		}
	}
	// Clear source strings while reusing the storage for the next modal frame.
	a.modalCells.Fill(' ', tcell.StyleDefault)
}

func (a *app) draw() {
	defer a.scheduleParse()
	a.validateInput()
	s := a.screen
	w, h := s.Size()
	a.beginFrame(w, h)
	defer a.mouse.commitFooter()
	s.HideCursor()
	tooSmall := w < 40 || h < 14
	modal := !tooSmall && (a.prompt != "" || a.topic != nil)
	program := a.programVisible() || a.recalling()
	if modal {
		a.beginModalFrame(w, h)
	} else {
		a.modalCells = nil
	}
	// Changing the screen default does not invalidate unchanged spaces.
	// Give editor blanks their own style so switches repaint both ways.
	if !program || tooSmall {
		a.cells.Fill(' ', a.palette[sourceText])
	}
	if tooSmall {
		a.put(0, 0, w, "Resize to 40 x 14 or larger", a.palette[sourceText])
		s.Show()
		return
	}
	if program {
		if a.recalling() {
			a.drawProgram(a.recall.Final, w, h)
		} else {
			p := a.job.program
			a.drawProgram(p.screen.FrameForDraw(&p.scratch), w, h)
		}
		if a.menu < 0 && !modal {
			if a.recallFooter() {
				a.footer(w, h-1)
			}
			s.Show()
			return
		}
	} else {
		if a.paused != nil {
			a.panel(w, h)
		}
		if a.peek != nil && a.useProblems && a.topic == nil {
			a.syncProblemPreview()
		}
		panelHeight := a.diagnosticHeight()
		if panelHeight > 0 && a.peek != nil {
			a.drawPreview()
		} else {
			a.editors()
		}
		if panelHeight > 0 {
			a.drawDiagnostics(w, h, panelHeight)
		} else if a.view != "" && (!a.diagnosticList() || a.topic == nil && a.prompt == "") {
			a.overlay(w, h)
		}
		if a.lang.popup.visible() && a.sourceFocused() {
			a.drawPopup(w, h)
		}
	}
	a.menuBar(w)
	if f, ok := a.activeForm(); ok {
		// A job can open a picker over an existing menu. Only the form
		// may register wheel and drag handlers while it is active.
		a.mouse.listWheel, a.mouse.listSlide = nil, nil
		a.mouse.controls = a.mouse.controls[:0]
		a.drawForm(w, h, f)
	}
	if a.topic != nil {
		a.mouse.controls = a.mouse.controls[:0]
		a.drawForm(w, h, a.contextForm())
	}
	a.footer(w, h-1)
	if modal {
		a.flushModal(w, h)
	}
	s.Show()
	if i := &a.identifiers; i.doc != nil && i.shown.IsZero() && a.sourceFocused() && len(a.lang.popup.items) > 0 {
		i.shown = time.Now()
	}
}

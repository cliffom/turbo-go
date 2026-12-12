package ide

import (
	"fmt"
	"go/scanner"
	"go/token"
	"strconv"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

func style(fg, bg int32) tcell.Style {
	return tcell.StyleDefault.Foreground(tcell.NewHexColor(fg)).Background(tcell.NewHexColor(bg))
}

var (
	code    = style(0xffffff, 0x0000aa)
	frame   = style(0x55ffff, 0x0000aa)
	paper   = style(0x000000, 0xd4d4d4)
	hot     = style(0x8c0000, 0xd4d4d4)
	focus   = style(0xffffff, 0x00575f)
	red     = style(0xffffff, 0xaa0000)
	pc      = style(0x000000, 0x55ffff)
	console = style(0xdddddd, 0x101010)
	shadow  = style(0x000000, 0x000000)
	yellow  = code.Foreground(tcell.NewHexColor(0xffff55))
)

func (a *app) fill(x, y, n int, st tcell.Style) {
	for i := 0; i < n; i++ {
		a.screen.Put(x+i, y, " ", st)
	}
}

func (a *app) put(x, y, width int, s string, st tcell.Style) {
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
		a.screen.Put(x, y, glyph, st)
		x += w
		width -= w
	}
}

func (a *app) box(x, y, w, h int, title string, st tcell.Style, raised bool) {
	corners := []rune("╔═╗║╚╝")
	if raised {
		corners = []rune("┌─┐│└┘")
	}
	for i := 0; i < h; i++ {
		if raised {
			a.fill(x+2, y+i+1, w, shadow)
			a.fill(x, y+i, w, st)
		}
		a.screen.Put(x, y+i, string(corners[3]), st)
		a.screen.Put(x+w-1, y+i, string(corners[3]), st)
	}
	edge := strings.Repeat(string(corners[1]), w-2)
	a.put(x, y, w, string(corners[0])+edge+string(corners[2]), st)
	a.put(x, y+h-1, w, string(corners[4])+edge+string(corners[5]), st)
	a.put(x+max(2, (w-uniseg.StringWidth(title))/2), y, w-4, title, st)
}

type span struct {
	end   int
	style tcell.Style
}

// Scan the complete source so multiline strings and comments survive scrolling.
func highlight(src string) map[int]span {
	out := map[int]span{}
	f := token.NewFileSet().AddFile("", -1, len(src))
	var scan scanner.Scanner
	scan.Init(f, []byte(src), func(token.Position, string) {}, scanner.ScanComments)
	for {
		p, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		var st tcell.Style
		switch {
		case tok.IsKeyword():
			st = yellow
		case tok == token.COMMENT:
			st = code.Foreground(tcell.NewHexColor(0xaaaaaa))
		case tok == token.STRING || tok == token.CHAR:
			st = frame
		case tok == token.INT || tok == token.FLOAT:
			st = code.Foreground(tcell.NewHexColor(0x55ff55))
		default:
			continue
		}
		start := f.Offset(p)
		color := span{start + len(lit), st}
		out[start] = color
		// Mark continuation lines so the renderer can start at any scroll offset.
		for i, r := range lit {
			if r == '\n' {
				out[start+i+1] = color
			}
		}
	}
	return out
}

func widthOf(s string) int {
	n := 0
	for i, part := range strings.Split(s, "\t") {
		if i > 0 {
			n += 4 - n%4
		}
		n += uniseg.StringWidth(part)
	}
	return n
}

func (a *app) editor(w, bottom int) {
	b := a.active()
	a.box(0, 1, w, bottom-1, a.title(), frame, false)
	digits := max(2, len(strconv.Itoa(b.Len())))
	start := digits + 5
	rows, cols := bottom-3, w-start-2
	b.top = max(0, min(b.Row(), max(b.top, b.Row()-rows+1)))
	cx := widthOf(string([]rune(b.Line(b.Row()))[:b.Col()]))
	b.left = max(0, min(cx, max(b.left, cx-cols+1)))
	var spans map[int]span
	if a.highlight {
		if src := b.Text(); src != b.colorSource {
			b.colors = highlight(src)
			b.colorSource = src
		}
		spans = b.colors
	}
	offset := 0

	for i := 0; i < b.Len(); i++ {
		line := b.Line(i)
		if i >= b.top+rows {
			break
		}
		if i < b.top {
			offset += len(line) + 1
			continue
		}
		y := 2 + i - b.top
		var mark string
		var bar tcell.Style
		if b.Marked(i + 1) {
			mark = "●"
			bar = red
		}
		if a.paused != nil && a.paused.Path == b.path && a.paused.Line == i+1 {
			mark = "▶"
			bar = pc
		}
		if mark != "" {
			a.fill(1, y, w-2, bar)
			a.put(1, y, 2, mark, bar)
		}
		number := gutter
		if i == b.Row() {
			number = yellow.Bold(true)
		}
		if mark != "" {
			number = bar
		}
		a.put(2, y, digits, fmt.Sprintf("%*d", digits, i+1), number)
		a.put(start-2, y, 1, "│", number)
		a.sourceLine(line, start, y, cols, b.left, offset, spans, bar, mark != "")
		offset += len(line) + 1
	}
	loc := fmt.Sprintf(" %d:%d ", b.Row()+1, cx+1)
	a.put(w-len(loc)-3, bottom-1, len(loc), loc, code)
	status := a.status
	if status == "" && b.path == "" {
		status = commandByID("new").shortcut() + " New Program   Ctrl+P Menu"
	}
	if status != "" {
		a.put(3, bottom-1, w-len(loc)-7, " "+status+" ", yellow)
	}
	a.screen.ShowCursor(start+cx-b.left, 2+b.Row()-b.top)
}

func (a *app) sourceLine(line string, start, y, cols, left, offset int, spans map[int]span, bar tcell.Style, marked bool) {
	var current span
	x := 0
	g := uniseg.NewGraphemes(line)

	for g.Next() {
		pos, _ := g.Positions()
		if s, ok := spans[offset+pos]; ok {
			current = s
		}
		st := code
		if current.end > offset+pos {
			st = current.style
		}
		if marked {
			st = bar
		}
		if g.Str() == "\t" {
			x += 4 - x%4
			continue
		}
		n := max(1, g.Width())
		if x >= left+cols {
			break
		}
		if x >= left && x+n <= left+cols {
			if unicode.IsControl(g.Runes()[0]) {
				a.screen.Put(start+x-left, y, " ", st)
			} else {
				a.screen.Put(start+x-left, y, g.Str(), st)
			}
		}
		x += n
	}

}

func (a *app) panel(w, h int) {
	y := h - 7
	a.box(0, y, w, 6, " Locals ", frame, false)
	lines := a.paused.Locals
	if len(lines) == 0 {
		lines = []string{"(no local variables)"}
	}
	for i, line := range lines[:min(4, len(lines))] {
		a.put(2, y+1+i, w-4, line, code)
	}
}

func (a *app) overlay(w, h int) {
	a.screen.HideCursor()
	if a.view == "User Screen" {
		lines := strings.Split(strings.TrimSuffix(a.output, "\n"), "\n")
		a.scroll = min(a.scroll, max(0, len(lines)-h+2))
		start := max(0, len(lines)-h+2-a.scroll)
		for y := 1; y < h-1; y++ {
			a.fill(0, y, w, console)
			if i := start + y - 1; i < len(lines) {
				a.put(0, y, w, lines[i], console)
			}
		}
		return
	}
	rows := a.items
	if a.view == "Help" {
		rows = a.helpRows(w)
	}
	n := min(h-6, len(rows))
	width := min(w-6, 74)
	x, y := (w-width)/2, (h-n-2)/2
	a.box(x, y, width, n+2, " "+a.view+" ", paper, true)
	start := 0
	if a.view == "Messages" {
		start = max(0, a.selected-n+1)
	} else {
		a.scroll = min(a.scroll, len(rows)-n)
		start = a.scroll
	}
	if len(rows) > n {
		info := fmt.Sprintf(" %d–%d / %d ", start+1, start+n, len(rows))
		a.put(x+width-3-uniseg.StringWidth(info), y+n+1, width-4, info, paper)
	}
	for i := 0; i < n; i++ {
		st := paper
		if a.view == "Messages" && start+i == a.selected {
			st = focus
		}
		a.fill(x+1, y+1+i, width-2, st)
		row := rows[start+i]
		if a.view == "Messages" && start+i == a.selected {
			a.put(x+1, y+1+i, 1, "›", st)
			r := []rune(row)
			row = string(r[min(len(r), a.messageOffset):])
		}
		a.put(x+2, y+1+i, width-4, row, st)
	}
}

func (a *app) draw() {
	s := a.screen
	w, h := s.Size()
	s.SetStyle(code)
	s.Clear()
	s.HideCursor()
	if w < 40 || h < 14 {
		a.put(0, 0, w, "Resize to 40 x 14 or larger", code)
		s.Show()
		return
	}
	bottom := h - 1
	if a.paused != nil {
		bottom -= 6
		a.panel(w, h)
	}
	a.editor(w, bottom)
	if a.view != "" {
		a.overlay(w, h)
	}
	a.menuBar(w)
	if a.prompt != "" {
		a.dialog(w, h)
	}
	a.footer(w, h-1)
	s.Show()
}

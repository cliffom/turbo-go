package ide

import (
	"fmt"
	"image"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/lsp"
)

type popup struct {
	items         []lsp.Suggestion
	message       string // Completion status with no selectable edits.
	doc           string
	index         int // Selected completion, preserved while reading its documentation.
	scroll, limit int
	cursor        image.Point
}

func (p popup) visible() bool { return len(p.items) > 0 || p.doc != "" || p.message != "" }

func identifierRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// Backspace extends the search only while deleting part of the name.
// Removing the dot or crossing a line ends the completion session.
func completionEdit(d *document, k *tcell.EventKey) bool {
	if k.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) != 0 {
		return false
	}
	switch k.Key() {
	case tcell.KeyRune:
		return identifierRune(k.Rune())
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return !d.Selected() && d.Col() > 0 && identifierRune([]rune(d.Line(d.Row()))[d.Col()-1])
	}
	return false
}

func completionHelp(item lsp.Suggestion) string {
	signature := strings.TrimSpace(item.Label + " " + item.Detail)
	if strings.HasPrefix(item.Detail, "func(") {
		signature = "func " + item.Label + strings.TrimPrefix(item.Detail, "func")
	}
	doc := strings.TrimSpace(item.Documentation)
	if doc == "" {
		doc = "No documentation available."
	}
	return signature + "\n\n" + doc
}

// Handle the popup before ordinary navigation but leave global shortcuts,
// paste, and editing commands with their normal owners.
func (a *app) languageKey(k *tcell.EventKey) bool {
	l := &a.lang
	p := &l.popup
	if !p.visible() && l.query.ID == 0 {
		return false
	}
	if k.Key() == tcell.KeyEsc {
		if p.doc != "" && len(p.items) > 0 {
			p.doc, p.scroll, p.limit = "", 0, 0
		} else {
			a.dismissLanguage()
		}
		return true
	}
	if len(p.items) > 0 && a.shortcut(k) == "help" {
		p.doc = completionHelp(p.items[p.index])
		return true
	}
	if p.visible() && p.message == "" && k.Modifiers() == 0 {
		switch k.Key() {
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
			delta := 1
			if k.Key() == tcell.KeyPgUp || k.Key() == tcell.KeyPgDn {
				delta = 5
			}
			if k.Key() == tcell.KeyPgUp || k.Key() == tcell.KeyUp {
				delta = -delta
			}
			if p.doc != "" {
				p.scroll = max(0, min(p.limit, p.scroll+delta))
			} else {
				p.index = max(0, min(len(p.items)-1, p.index+delta))
			}
			return true
		case tcell.KeyEnter:
			if len(p.items) > 0 {
				a.acceptSuggestion()
			} else {
				a.dismissLanguage()
			}
			return true
		}
	}
	more := len(p.items) > 0 || p.message != "" || l.query.Method == "completion"
	a.dismissLanguage()
	if more && a.editable() && completionEdit(a.current(), k) {
		a.editorKey(k)
		a.askLanguage("completion", true)
		// Old text edits are invalid as soon as the prefix changes.
		l.popup.message = "Updating…"
		return true
	}
	return false
}

func wrapDoc(text string, width int) []string {
	var rows []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n") {
		g := uniseg.NewGraphemes(line)
		start, size, space, tail := 0, 0, 0, 0
		for g.Next() {
			if size+g.Width() > width {
				end, _ := g.Positions()
				if space > start {
					rows = append(rows, line[start:space])
					start, size = space, tail
				} else {
					rows = append(rows, line[start:end])
					start, size = end, 0
				}
			}
			size += g.Width()
			tail += g.Width()
			if g.Str() == " " {
				_, space = g.Positions()
				tail = 0
			}
		}
		rows = append(rows, line[start:])
	}
	return rows
}

func (a *app) drawPopup(w, h int) {
	p := &a.lang.popup
	width := min(60, w-4)
	title := " Go Documentation "
	var rows []string
	if p.doc != "" {
		rows = wrapDoc(p.doc, width-4)
	} else {
		width = min(46, w-4)
		title = " Complete "
		if p.message != "" {
			rows = append(rows, p.message)
		}
		for _, item := range p.items {
			rows = append(rows, item.Label+"  "+item.Detail)
		}
	}
	above, below := p.cursor.Y-1, h-p.cursor.Y-3
	n := min(len(rows), 9, max(above, below)-2)
	if n < 1 {
		return
	}
	y := p.cursor.Y + 1
	if n+2 > below {
		y = p.cursor.Y - n - 2
	}
	x := min(p.cursor.X, w-width-2)
	first := max(0, p.index-n+1)
	if p.doc != "" {
		p.limit = len(rows) - n
		p.scroll = min(p.scroll, p.limit)
		first = p.scroll
	}
	a.box(x, y, width, n+2, title, a.palette[dialogText], raisedFrame)
	for i, row := range rows[first : first+n] {
		st := a.palette[dialogText]
		if len(p.items) > 0 && p.doc == "" && first+i == p.index {
			st = a.palette[selection]
			a.fill(x+1, y+1+i, width-2, st)
			a.put(x+1, y+1+i, 1, "›", st)
		}
		a.put(x+2, y+1+i, width-4, row, st)
	}
	if n < len(rows) {
		a.put(x+2, y+n+1, width-4, fmt.Sprintf(" %d–%d / %d ", first+1, first+n, len(rows)), a.palette[dialogText])
	}
}

type problem struct {
	doc        *document
	diagnostic lsp.Diagnostic
}

func (a *app) problems() []problem {
	var all []problem
	for _, d := range a.windows {
		for _, diag := range d.problems {
			all = append(all, problem{d, diag})
		}
	}
	return all
}

func (a *app) problemKey(key tcell.Key) {
	l := &a.lang
	rows := a.problems()
	if key == tcell.KeyEsc {
		a.closeView()
		return
	}
	if len(rows) == 0 {
		return
	}
	l.problem = min(l.problem, len(rows)-1)
	switch key {
	case tcell.KeyEnter:
		entry := rows[l.problem]
		if pos, ok := bufferPosition(entry.doc, entry.diagnostic.Range.Start); ok {
			a.raise(entry.doc)
			entry.doc.Move(pos.Row, pos.Col)
			a.view, a.status = "", ""
		}
	case tcell.KeyUp:
		l.problem--
	case tcell.KeyDown:
		l.problem++
	case tcell.KeyPgUp:
		l.problem -= 8
	case tcell.KeyPgDn:
		l.problem += 8
	case tcell.KeyLeft:
		l.offset = max(0, l.offset-8)
		return
	case tcell.KeyRight:
		l.offset += 8
		return
	}
	l.problem = max(0, min(l.problem, len(rows)-1))
	l.offset = 0
}

func (a *app) problemLines() []string {
	var lines []string
	for _, item := range a.problems() {
		d := item.diagnostic
		p, ok := bufferPosition(item.doc, d.Range.Start)
		if !ok {
			p.Row = d.Range.Start.Line
		} else {
			p.Col = widthOf(string([]rune(item.doc.Line(p.Row))[:p.Col]))
		}
		lines = append(lines, fmt.Sprintf("%s:%d:%d  %s", a.windowName(item.doc), p.Row+1, p.Col+1, d.Message))
	}
	if len(lines) == 0 {
		msg := "No problems reported"
		if a.lang.status != "" {
			msg = a.lang.status
		}
		lines = append(lines, msg)
	}
	a.lang.problem = min(a.lang.problem, len(lines)-1)
	a.lang.offset = min(a.lang.offset, max(0, len([]rune(lines[a.lang.problem]))-8))
	return lines
}

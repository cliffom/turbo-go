package ide

import (
	"fmt"
	"image"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

type popup struct {
	details bool // Render diagnostic text verbatim, without documentation parsing.
	items   []lsp.Suggestion
	message string // Completion status with no selectable edits.
	docPage
	history []docPage
	index   int // Selected completion, preserved while reading its documentation.
	cursor  image.Point
}

type docPage struct {
	doc           string
	links         []lsp.DocLink
	selected      int // One-based. Zero keeps Enter available to accept a completion.
	scroll, limit int
	notice        string
}

func newDocPage(text string, completion bool) docPage {
	doc, links := lsp.Documentation(text, completion)
	return docPage{doc: doc, links: links}
}

func (p popup) visible() bool { return len(p.items) > 0 || p.doc != "" || p.message != "" }

// Backspace extends the search only while deleting part of the name.
// Removing the dot or crossing a line ends the completion session.
func completionEdit(d *document, k *tcell.EventKey) bool {
	if k.Modifiers()&(tcell.ModAlt|tcell.ModCtrl) != 0 {
		return false
	}
	switch k.Key() {
	case tcell.KeyRune:
		return editor.WordRune(k.Rune())
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		return !d.Selected() && d.Col() > 0 && editor.WordRune([]rune(d.Line(d.Row()))[d.Col()-1])
	}
	return false
}

func completionHelp(item lsp.Suggestion) string {
	signature := strings.TrimSpace(item.Label + " " + item.Detail)
	if item.HasSignature() {
		signature = "func " + item.Label + strings.TrimPrefix(item.Detail, "func")
	}
	doc := strings.TrimSpace(item.Documentation)
	if doc == "" {
		doc = "No documentation available."
	}
	return signature + "\n\n" + doc
}

func (a *app) requestDoc(method lsp.Method, link lsp.DocLink) {
	d, l := a.active(), &a.lang
	l.serial++
	l.query = lsp.Request{ID: l.serial, Method: method, Path: d.languagePath(), Position: lsp.At(d.Row(), d.Col(), d.Line(d.Row())), Target: link}
}

// Completion comments contain only names. Resolve the selected declaration
// first so its hover can provide exact links, including promoted methods.
func (a *app) followDoc(link lsp.DocLink) {
	if link.Path != "" {
		a.requestDoc(lsp.Hover, link)
		return
	}
	p := &a.lang.popup
	item := p.items[p.index]
	link.Owner = item.Label
	if item.Member() {
		a.requestDoc(lsp.TypeDefinition, link)
	} else {
		a.requestDoc(lsp.Resolve, link)
	}
}

func (a *app) docBack() {
	l := &a.lang
	p := &l.popup
	switch {
	case l.query.Target.Label != "":
		l.query = lsp.Request{}
	case len(p.history) > 0:
		last := len(p.history) - 1
		p.docPage = p.history[last]
		p.history = p.history[:last]
	case p.doc != "" && len(p.items) > 0:
		p.docPage = docPage{}
	default:
		a.dismissLanguage()
	}
}

func (p *docPage) selectLink(reverse bool) {
	p.notice = ""
	n := len(p.links)
	if n == 0 {
		return
	}
	if reverse {
		p.selected--
		if p.selected < 1 {
			p.selected = n
		}
	} else {
		p.selected = p.selected%n + 1
	}
}

// Handle the popup before ordinary navigation but leave global shortcuts,
// paste, and editing commands with their normal owners.
func (a *app) languageKey(k *tcell.EventKey) bool {
	l := &a.lang
	p := &l.popup
	identifier := a.identifiers.doc != nil
	if identifier && !a.identifierCurrent() {
		a.dismissLanguage()
		return false
	}
	if !identifier && !p.visible() && l.query.ID == 0 {
		return false
	}
	if k.Key() == tcell.KeyEsc {
		if l.query.Method == lsp.OrganizeImports {
			a.status = "Import update cancelled"
		}
		if identifier && p.doc == "" {
			i := &a.identifiers
			i.doc.dismissed = identifierDismissal{version: i.version, row: i.cursor.Row, start: i.cursor.Col - utf8.RuneCountInString(i.name), end: i.cursor.Col}
		}
		a.docBack()
		return true
	}
	if p.doc != "" && (k.Key() == tcell.KeyTab || k.Key() == tcell.KeyBacktab) {
		l.query = lsp.Request{}
		p.selectLink(k.Key() == tcell.KeyBacktab || k.Modifiers()&tcell.ModShift != 0)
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
				l.query = lsp.Request{}
				p.notice = ""
				if p.selected > 0 && (k.Key() == tcell.KeyUp || k.Key() == tcell.KeyDown) {
					// Up from the first link returns to the text. Only Tab wraps.
					p.selected = min(len(p.links), p.selected+delta)
				} else {
					p.selected = 0
					p.scroll = max(0, min(p.limit, p.scroll+delta))
				}
			} else {
				p.index = max(0, min(len(p.items)-1, p.index+delta))
			}
			return true
		case tcell.KeyEnter:
			// A queued newline can lose the event-loop race to a reply.
			if identifier && (a.identifiers.shown.IsZero() || k.When().Before(a.identifiers.shown)) {
				a.dismissLanguage()
				return false
			}
			if l.query.Target.Label != "" {
				return true
			}
			if p.selected > 0 {
				a.followDoc(p.links[p.selected-1])
				p.notice = ""
			} else if len(p.history) > 0 {
				return true
			} else if len(p.items) > 0 {
				a.acceptSuggestion()
			} else {
				a.dismissLanguage()
			}
			return true
		}
	}
	more := len(p.items) > 0 || p.message != "" || l.query.Method == lsp.Completion
	a.dismissLanguage()
	if !identifier && more && a.editable() && completionEdit(a.current(), k) {
		a.editorKey(k)
		a.askLanguage(lsp.Completion, true)
		// Old text edits are invalid as soon as the prefix changes.
		l.popup.message = "Updating…"
		return true
	}
	return false
}

func wrapDoc(text string, width int) []string {
	return wrapText(text, width, " ")
}

func wrapText(text string, width int, separator string) []string {
	var rows []string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n") {
		g := uniseg.NewGraphemes(line)
		start, size, split, tail := 0, 0, 0, 0
		for g.Next() {
			if size+g.Width() > width {
				end, _ := g.Positions()
				if split > start && tail+g.Width() <= width {
					rows = append(rows, line[start:split])
					start, size = split, tail
				} else {
					rows = append(rows, line[start:end])
					start, size = end, 0
				}
			}
			size += g.Width()
			tail += g.Width()
			if g.Str() == separator {
				_, split = g.Positions()
				tail = 0
			}
		}
		rows = append(rows, line[start:])
	}
	return rows
}

func (a *app) drawPopup(w, h int) {
	p := &a.lang.popup
	width := floatingWidth(w, 60)
	title := " Go Documentation "
	var rows []string
	signatureRows, linkStart, selected := 0, -1, -1
	if p.details {
		title = " " + commandByID(cmdProblemDetails).label + " "
		rows = wrapDoc(p.doc, width-4)
	} else if p.doc != "" {
		signature, body, _ := strings.Cut(p.doc, "\n")
		rows = wrapDoc(signature, width-4)
		signatureRows = len(rows)
		if body = strings.Trim(body, "\n"); body != "" {
			rows = append(rows, "")
			rows = append(rows, wrapDoc(body, width-4)...)
		}
		if len(p.links) > 0 {
			rows = append(rows, "", "See also")
			linkStart = len(rows)
			for _, link := range p.links {
				rows = append(rows, link.Label)
			}
			if p.selected > 0 {
				selected = linkStart + p.selected - 1
			}
		}
	} else {
		width = floatingWidth(w, 46)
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
	x := floatingX(w, width, p.cursor.X)
	first := max(0, p.index-n+1)
	if p.doc != "" {
		p.limit = len(rows) - n
		p.scroll = min(p.scroll, p.limit)
		if selected >= 0 {
			p.scroll = max(selected-n+1, min(p.scroll, selected))
		}
		first = p.scroll
	} else if len(p.items) > 0 {
		selected = p.index
	}
	a.box(x, y, width, n+2, title, a.palette[dialogText], raisedFrame)
	for i, row := range rows[first : first+n] {
		st := a.palette[dialogText]
		switch {
		case first+i < signatureRows || first+i == linkStart-1:
			st = a.palette[mnemonicText].Bold(true)
		case first+i == selected:
			st = a.palette[selection]
			a.fill(x+1, y+1+i, width-2, st)
			a.put(x+1, y+1+i, 1, "›", st)
		case linkStart >= 0 && first+i >= linkStart:
			st = st.Underline(true)
		}
		a.put(x+2, y+1+i, width-4, row, st)
	}
	if n < len(rows) {
		a.put(x+2, y+n+1, width-4, fmt.Sprintf(" %d–%d / %d ", first+1, first+n, len(rows)), a.palette[dialogText])
	}
}

// Match the diagnostic itself because gopls can reorder or replace the list.
func (d *document) currentProblem() int {
	first := -1
	for i, diag := range d.problems {
		if diag.Range.Start.Line != d.Row() {
			continue
		}
		if diag == d.lastProblem {
			return i
		}
		if first < 0 {
			first = i
		}
	}
	return first
}

func (d *document) problemDetails() string {
	first := d.currentProblem()
	if first < 0 {
		return ""
	}
	messages := []string{d.problems[first].Message}
	for i, diag := range d.problems {
		if i != first && diag.Range.Start.Line == d.Row() {
			messages = append(messages, diag.Message)
		}
	}
	return strings.ReplaceAll(strings.Join(messages, "\n\n"), "\r\n", "\n")
}

func problemPreview(message string, width int) string {
	line, _, more := strings.Cut(message, "\n")
	line = strings.TrimSuffix(line, "\r")
	g := uniseg.NewGraphemes(line)
	end := 0
	for g.Next() {
		width -= max(1, g.Width())
		if width < 0 {
			more = true
			break
		}
		if width > 0 {
			_, end = g.Positions()
		}
	}
	if more {
		return strings.TrimRight(line[:end], " ") + "…"
	}
	return line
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
	index, _ := l.problemIndex(rows)
	l.selectProblem(rows, index)
	switch key {
	case tcell.KeyEnter:
		if !a.landProblem(rows[l.problem]) {
			a.status = "Invalid source position"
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
		l.offset = max(0, l.offset-1)
		return
	case tcell.KeyRight:
		l.offset = min(l.problemLimit, l.offset+1)
		return
	}
	l.selectProblem(rows, max(0, l.problem))
	l.offset = 0
}

func problemPosition(entry problem) (editor.Position, bool) {
	d := entry.doc
	if d.snapshot.Version != 0 && (d.snapshot.Text != d.Text() || d.snapshot.Path != d.languagePath()) {
		return editor.Position{}, false
	}
	return bufferPosition(d, entry.diagnostic.Range.Start)
}

func (a *app) landProblem(entry problem) bool {
	d := entry.doc
	pos, ok := problemPosition(entry)
	if !ok {
		return false
	}
	a.raise(d)
	d.Move(pos.Row, pos.Col)
	d.lastProblem = entry.diagnostic
	a.view, a.status = "", ""
	return true
}

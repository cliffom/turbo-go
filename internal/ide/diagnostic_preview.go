package ide

import (
	"context"
	"fmt"

	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// A preview owns only its read and a temporary source. It never participates
// in editor focus, window order, language synchronization or jump history.
type diagnosticPreview struct {
	follow bool
	entry  problem
	doc    *document
	notice string
}

func (a *app) stopPreview() {
	if a.cancelPreview != nil {
		a.cancelPreview()
		a.cancelPreview = nil
	}
	a.peek = nil
	a.previewResult = nil
}

func (a *app) previewDiagnostic(follow bool) {
	a.stopPreview()
	p := &diagnosticPreview{follow: follow}
	a.peek = p
	if a.useProblems {
		rows := a.problems()
		if len(rows) == 0 {
			p.notice = "No problems reported"
			return
		}
		index, _ := a.lang.problemIndex(rows)
		a.lang.selectProblem(rows, index)
		entry := rows[a.lang.problem]
		p.entry = entry
		pos, ok := problemPosition(entry)
		if !ok {
			p.notice = "Invalid source position"
			return
		}
		p.doc = newDocument(entry.doc.path, entry.doc.Text())
		// The preview follows one entry. Other ranges can change independently.
		p.doc.problems = []lsp.Diagnostic{entry.diagnostic}
		p.doc.Move(pos.Row, pos.Col)
		return
	}
	loc, reason := a.messageLocation(a.selected)
	if reason != "" {
		p.notice = reason
		return
	}
	if d := a.exactPath(loc.path); d != nil {
		p.load(newDocument(d.path, d.Text()), loc)
		return
	}
	paths := make([]string, 0, len(a.windows))
	for _, d := range a.windows {
		if d.path != "" {
			paths = append(paths, d.path)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan navigation, 1)
	p.notice = "Loading…"
	a.previewResult, a.cancelPreview = ch, cancel
	a.scans.Go(func() {
		file, err := project.LocateSource(ctx, loc.path, paths)
		ch <- navigation{location: loc, file: file, err: err}
	})
}

// Each request has a private buffered channel. Superseding it detaches
// even a reply already waiting in the queue.
func (a *app) showPreview(n navigation) {
	a.cancelPreview()
	a.previewResult, a.cancelPreview = nil, nil
	if n.err != nil {
		a.peek.notice = "Cannot open • " + pathError(n.err)
		return
	}
	if d := a.exactPath(n.file.Path); d != nil {
		a.peek.load(newDocument(d.path, d.Text()), n.location)
		return
	}
	a.peek.load(loadedDocument(n.file.Path, n.file.Saved), n.location)
}

func (p *diagnosticPreview) load(d *document, loc location) {
	if !d.Jump(loc.line, loc.byteCol) {
		p.notice = fmt.Sprintf("Invalid position in %s at %d:%d", d.name(), loc.line, loc.byteCol)
		return
	}
	p.doc = d
	p.notice = ""
}

func (a *app) refreshPreview() {
	if p := a.peek; p != nil {
		if !p.follow {
			a.stopPreview()
			return
		}
		a.previewDiagnostic(true)
	}
}

func (a *app) drawPreview() {
	p := a.peek
	area := a.desktop()
	w, h := area.Dx(), area.Dy()
	base := a.palette[sourceText]
	title := " Preview "
	d := p.doc
	if d != nil {
		title += "• " + shortName(d.name(), w-18) + " "
	}
	a.box(0, area.Min.Y, w, h, title, a.palette[inactiveFrame], singleFrame)
	if d == nil {
		a.put(2, area.Min.Y+1, w-4, p.notice, base)
		return
	}
	var spans map[int]span
	if a.highlight {
		if d.colors == nil {
			d.colors = highlight(d.Text())
		}
		spans = d.colors
	}
	rows := h - 2
	first := max(0, min(d.Len()-rows, d.Row()-rows/2))
	// Keep the preview pointer visible even for a zero-width problem.
	gutter := a.sourceGutter(d, 3)
	gutter.extend(a, area.Min.Y+1, rows, d.Len()-first)
	start := gutter.start()
	issues := a.diagnosticLines(d, first, rows)
	cols := w - start - 1
	cx := a.cursorWidth(d.Line(d.Row()), d.Col())
	left := max(0, cx-cols+3)
	offset := 0
	for i := 0; i < min(d.Len(), first+rows); i++ {
		line := d.Line(i)
		if i >= first {
			y := area.Min.Y + 1 + i - first
			target := i == d.Row()
			style := a.palette[lineNumber]
			if target {
				style = a.palette[selectedDiagnostic]
				a.fill(1, y, w-2, style)
				a.put(1, y, 1, "›", style)
			}
			gutter.draw(a, i, y, style, false, target)
			a.sourceLine(d, i, line, start, y, cols, left, offset, spans, style, target, issues[i], nil)
			if issues[i].fallback() {
				a.put(2, y, 1, "!", a.palette[diagnosticText])
			}
		}
		offset += len(line) + 1
	}
	a.put(2, area.Max.Y-1, w-4, fmt.Sprintf(" %d:%d  Read only ", d.Row()+1, cx+1), base)
}

func (a *app) syncProblemPreview() {
	rows := a.problems()
	var current problem
	if len(rows) > 0 {
		index, _ := a.lang.problemIndex(rows)
		current = rows[min(index, len(rows)-1)]
	}
	if current != a.peek.entry {
		a.refreshPreview()
	}
}

package ide

import (
	"path/filepath"
	"slices"

	"github.com/cliffom/turbo-go/internal/lsp"
)

// Keep the identity of an editable document through Save As. For a preview
// retain only its location, so browsing the SDK doesn't retain file contents.
type visit struct {
	cursorState
	path string
}

func (a *app) bookmark() visit {
	d := a.active()
	v := visit{cursorState{d, d.Row(), d.Col(), d.top, d.left, d.Anchor()}, d.path}
	if d == a.lang.preview {
		v.doc = nil
	}
	return v
}

type jump struct {
	browse   *browseResults
	position lsp.Position
	preview  bool
	origin   visit
	target   *visit
	forward  bool
}

func (a *app) definition(e lsp.Event) {
	j := &jump{browse: a.browse, origin: a.bookmark(), position: *e.Definition, preview: e.Library}
	if !filepath.IsAbs(e.Path) || a.active().path == e.Path {
		d := a.active()
		if !filepath.IsAbs(e.Path) {
			d = a.languageDocument(e.Path)
		}
		if d != nil {
			a.land(d, j)
		} else if j.browse != nil {
			a.problem = "Source window closed"
		}
		return
	}
	a.navigate(location{path: e.Path, line: e.Definition.Line + 1, jump: j})
}

// Window lifetime is independent of gopls. Keep path-only preview visits.
func (a *app) pruneHistory() {
	if sel := a.lastFind.selection; sel != nil && !slices.Contains(a.windows, sel.doc) {
		// A repeat must never widen a closed selection to the current file.
		a.lastFind = search{}
	}
	if d := a.lang.selectedProblem.doc; d != nil && !slices.Contains(a.windows, d) {
		a.lang.selectedProblem = problem{}
	}
	closed := func(v visit) bool { return v.doc != nil && !slices.Contains(a.windows, v.doc) }
	a.lang.back = slices.DeleteFunc(a.lang.back, closed)
	a.lang.forward = slices.DeleteFunc(a.lang.forward, closed)
}

func (l *language) history(forward bool) *[]visit {
	if forward {
		return &l.forward
	}
	return &l.back
}

func (l *language) popVisit(forward bool) {
	h := l.history(forward)
	*h = slices.Delete(*h, len(*h)-1, len(*h))
}

func (a *app) retrace(forward bool) {
	history := a.lang.history(forward)
	for len(*history) > 0 {
		v := (*history)[len(*history)-1]
		j := &jump{origin: a.bookmark(), target: &v, forward: forward, preview: v.doc == nil}
		if v.doc == nil {
			a.navigate(location{path: v.path, line: v.row + 1, jump: j})
			return
		}
		if slices.Contains(a.windows, v.doc) {
			a.land(v.doc, j)
			return
		}
		a.lang.popVisit(forward)
	}
	if !forward {
		a.lang.preview = nil
	}
	a.status = "No more locations"
}

func pushVisit(history []visit, v visit) []visit {
	if len(history) == 100 {
		history = slices.Delete(history, 0, 1)
	}
	return append(history, v)
}

// Local inspection must leave Esc pointing at the preview origin and keep
// borrowed debugger documents out of Back and Forward.
func (a *app) finishJump(origin visit) {
	if !a.sourceReadOnly() && a.bookmark() != origin {
		a.lang.recordJump(origin)
	}
	if a.job == nil {
		a.status = ""
	}
}

func (l *language) recordJump(origin visit) {
	l.back = pushVisit(l.back, origin)
	l.forward = nil
}

func (a *app) land(d *document, j *jump) bool {
	l := &a.lang
	if j.browse != nil && (j.browse != a.browse || a.navigationOwner != a.inputOwner() || j.browse.stale()) {
		return false
	}
	if v := j.target; v != nil {
		d.Move(v.row, v.col)
		if v.anchor.Row != v.row || v.anchor.Col != v.col {
			d.SelectFrom(v.anchor)
		}
		d.top, d.left = v.top, v.left
		l.popVisit(j.forward)
		to := l.history(!j.forward)
		*to = pushVisit(*to, j.origin)
	} else {
		p, ok := bufferPosition(d, j.position)
		// A closed file can change on disk after a reference lookup.
		if r := j.browse; r != nil && (!ok || !r.items[r.index].MatchesLine(d.Line(p.Row))) {
			r.versions = nil
			a.status = ""
			return false
		}
		if !ok {
			a.status = "Definition is no longer available"
			return false
		}
		d.Move(p.Row, p.Col)
		l.recordJump(j.origin)
	}
	if j.browse != nil {
		a.dialogState = dialogState{}
	}
	a.view, a.status = "", ""
	l.preview = nil
	switch {
	case slices.Contains(a.windows, d):
		a.raise(d)
	case j.preview:
		l.preview = d
	default:
		a.add(d)
	}
	return true
}

package ide

import (
	"fmt"
	"iter"
	"slices"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

type search struct {
	query                 string
	all, entire           bool
	fold, whole, backward bool
	selection             *searchSelection
}
type searchSelection struct {
	doc        *document
	version    uint64
	start, end editor.Position
}

func before(p, q editor.Position) bool {
	return p.Row < q.Row || p.Row == q.Row && p.Col < q.Col
}

func (s search) contains(hit editor.Match) bool {
	r := s.selection
	return r == nil || !before(hit.Start, r.start) && !before(r.end, hit.End)
}

func (a *app) selectScope() {
	d := a.current()
	start, end := d.Anchor(), editor.Position{Row: d.Row(), Col: d.Col()}
	if before(end, start) {
		start, end = end, start
	}
	a.searchOptions.all = false
	a.searchOptions.selection = &searchSelection{d, d.Version(), start, end}
}

func (s search) valid(d *document) bool {
	r := s.selection
	return r == nil || r.doc == d && d.Version() == r.version
}

// Only edits performed by this search may extend or shrink its bounds.
func (a *app) replaceRanges(d *document, hits []editor.Match) bool {
	if !d.ReplaceMatches(hits, string(a.newText.input)) {
		a.staleReplacement()
		return false
	}
	if r := a.searchOptions.selection; r != nil {
		for _, hit := range hits {
			if hit.End.Row == r.end.Row {
				r.end.Col += len(a.newText.input) - (hit.End.Col - hit.Start.Col)
			}
		}
		r.version = d.Version()
	}
	return true
}

type replacement struct {
	doc     *document
	version uint64
	matches []editor.Match
}

func lineMatches(m editor.Matcher, d *document, row int, backward bool) iter.Seq[editor.Match] {
	hits := m.Matches(row, d.Line(row))
	if !backward {
		return hits
	}
	return func(yield func(editor.Match) bool) {
		for _, hit := range slices.Backward(slices.Collect(hits)) {
			if !yield(hit) {
				break
			}
		}
	}
}

// Entire scope traverses opening order (reversed for backward search).
// From cursor splits the current window around the other windows to wrap once.
func (a *app) candidates(s search, includeCursor bool) iter.Seq2[*document, editor.Match] {
	return func(yield func(*document, editor.Match) bool) {
		m := editor.Literal(s.query, s.fold, s.whole)
		d := a.current()
		at := editor.Position{Row: d.Row(), Col: d.Col()}
		start := slices.Index(a.windows, d)
		count, step := 1, 1
		if s.all {
			count = len(a.windows)
		}
		if s.backward {
			step = -1
		}
		visits := count + 1
		if s.entire {
			visits = count
			if s.all {
				start = 0
				if s.backward {
					start = count - 1
				}
			}
		}
		for i := 0; i < visits; i++ {
			candidate := d
			if s.all && i < count {
				candidate = a.windows[(start+i*step+count)%count]
			}
			first, last := 0, candidate.Len()-1
			if s.backward {
				first, last = last, first
			}
			if !s.entire && i == 0 {
				first = at.Row
			}
			if i == count {
				last = at.Row
			}
			for row := first; row != last+step; row += step {
				for hit := range lineMatches(m, candidate, row, s.backward) {
					if !s.contains(hit) {
						continue
					}
					if !s.entire && candidate == d && row == at.Row {
						ahead := (hit.Start.Col - at.Col) * step
						if (ahead > 0 || includeCursor && ahead == 0) != (i == 0) {
							continue
						}
					}
					if !yield(candidate, hit) {
						return
					}
				}
			}
		}
	}
}

func (a *app) findText(s search, includeCursor bool) error {
	if !s.valid(a.current()) {
		return fmt.Errorf("selection changed • select text again")
	}
	for d, hit := range a.candidates(s, includeCursor) {
		a.raise(d)
		d.ShowMatch(hit)
		a.lastFind = s
		a.status = ""
		return nil
	}
	return fmt.Errorf("cannot find %q", s.query)
}

func (a *app) searchKey(k *tcell.EventKey) bool {
	if a.prompt == "confirmReplace" {
		switch k.Key() {
		case tcell.KeyUp:
			a.previewTop = max(0, a.previewTop-1)
		case tcell.KeyDown:
			a.previewTop = min(len(a.preview)-1, a.previewTop+1)
		case tcell.KeyEnter:
			a.applyReplacements()
		}
		return true
	}
	if a.prompt != "findFiles" {
		return false
	}
	return a.fileSearchKey(k) || a.searchShortcut(k.Key())
}

func (a *app) searchShortcut(key tcell.Key) bool {
	switch key {
	case tcell.KeyCtrlA:
		// Keep Ctrl+A harmless while entering a query with an empty replacement.
		if a.prompt != "replace" || a.focus == 0 {
			return false
		}
		a.submitSearch(true)
	case tcell.KeyF5:
		if a.prompt == "replace" {
			a.promptEach = !a.promptEach
		}
	case tcell.KeyF6, tcell.KeyCtrlR:
		a.promptEach = false
		a.searchOptions = search{}
		a.problem = ""
		a.newText.problem = ""
	case tcell.KeyF4:
		a.searchOptions.backward = !a.searchOptions.backward
	case tcell.KeyF2:
		a.searchOptions.fold = !a.searchOptions.fold
	case tcell.KeyF3:
		a.searchOptions.whole = !a.searchOptions.whole
	default:
		return false
	}
	return true
}

func (a *app) submitSearch(all bool) {
	if len(a.input) == 0 {
		a.focus = 0
		a.problem = "Enter text to find"
		return
	}
	if !a.searchOptions.valid(a.current()) {
		a.problem = "Selection changed • select text again"
		return
	}
	a.searchOptions.query = string(a.input)
	if a.prompt == "find" {
		if err := a.findText(a.searchOptions, true); err != nil {
			a.problem = err.Error()
			return
		}
		a.rememberSearch(false)
		a.dialogState = dialogState{}
		a.view = ""
		return
	}
	if all || a.promptEach {
		a.previewReplacements()
		return
	}
	with := string(a.newText.input)
	for d, hit := range a.candidates(a.searchOptions, true) {
		if hit.Text == with {
			continue
		}
		a.raise(d)
		if !a.replaceRanges(d, []editor.Match{hit}) {
			return
		}
		d.Move(hit.Start.Row, hit.Start.Col+len(a.newText.input))
		a.closeSearch("Replaced one match")
		return
	}
	a.problem = "No changes"
}

func overlaps(x, y editor.Match) bool {
	return x.Start.Row == y.Start.Row && x.Start.Col < y.End.Col && y.Start.Col < x.End.Col
}

func (a *app) previewReplacements() {
	if a.promptEach {
		a.beginReview()
		return
	}
	s := a.searchOptions
	with := string(a.newText.input)
	m := editor.Literal(s.query, s.fold, s.whole)
	docs := a.windows
	if !s.all {
		docs = []*document{a.current()}
	}
	a.preview = nil
	for _, d := range docs {
		r := replacement{doc: d, version: d.Version()}
		for row := 0; row < d.Len(); row++ {
			start := len(r.matches)
			for hit := range lineMatches(m, d, row, s.backward) {
				if hit.Text == with || !s.contains(hit) {
					continue
				}
				if n := len(r.matches); n > start && overlaps(r.matches[n-1], hit) {
					continue
				}
				r.matches = append(r.matches, hit)
			}
			// ReplaceMatches expects source order, even for a backward search.
			if s.backward {
				slices.Reverse(r.matches[start:])
			}
		}
		if len(r.matches) > 0 {
			a.preview = append(a.preview, r)
		}
	}
	if len(a.preview) == 0 {
		a.problem = "No changes"
		return
	}
	if s.all {
		a.prompt = "confirmReplace"
		return
	}
	a.applyReplacements()
}

func (a *app) closeSearch(status string) {
	a.rememberSearch(true)
	a.lastFind = a.searchOptions
	a.dialogState = dialogState{}
	a.view = ""
	a.status = status
}

func searchCount(total, files int, singular, plural string) string {
	edit, unit := singular, "file"
	if total != 1 {
		edit = plural
	}
	if files != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s in %d %s", total, edit, files, unit)
}

func (a *app) staleReplacement() {
	if a.review != nil {
		a.endReview("Source changed")
		return
	}
	a.dialogState = dialogState{}
	a.status = "Source changed • run Replace again"
}

func (a *app) applyReplacements() {
	total := 0
	for _, r := range a.preview {
		if !slices.Contains(a.windows, r.doc) || r.doc.Version() != r.version {
			a.staleReplacement()
			return
		}
	}
	for _, r := range a.preview {
		if !a.replaceRanges(r.doc, r.matches) {
			return
		}
		total += len(r.matches)
	}
	if a.review != nil {
		a.review.accepted += total
		a.review.pending = nil
		a.endReview("")
		return
	}
	a.closeSearch(searchCount(total, len(a.preview), "replacement", "replacements"))
}

func (a *app) drawPreview(w, h int) {
	a.screen.HideCursor()
	width := min(w-4, 64)
	rows := min(len(a.preview), h-9)
	x, y := (w-width)/2, (h-rows-6)/2
	st := a.palette[dialogText]
	a.box(x, y, width, rows+6, " Replace All ", st, raisedFrame)
	total := 0
	for _, r := range a.preview {
		total += len(r.matches)
	}
	a.put(x+2, y+1, width-4, shortName(a.searchOptions.query, (width-8)/2)+" → "+shortName(string(a.newText.input), (width-8)/2), st)
	a.put(x+2, y+2, width-4, searchCount(total, len(a.preview), "replacement", "replacements"), st.Bold(true))
	a.previewTop = min(a.previewTop, len(a.preview)-rows)
	for i, r := range a.preview[a.previewTop : a.previewTop+rows] {
		a.put(x+2, y+4+i, width-4, fmt.Sprintf("%6d  %s", len(r.matches), a.reviewName(r.doc, width-12)), st)
	}
}

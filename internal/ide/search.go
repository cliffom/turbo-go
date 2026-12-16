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
func (a *app) candidates(d *document, s search, includeCursor bool) iter.Seq2[*document, editor.Match] {
	return func(yield func(*document, editor.Match) bool) {
		m := editor.Literal(s.query, s.fold, s.whole)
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

// Query history and defaults are shared. Only a successful Find in this
// preview, job or pause can supply its repeat command.
type inspectionSearch struct {
	owner  sourceOwner
	search search
}

func (a *app) repeatSearch() search {
	if !a.sourceReadOnly() {
		return a.lastFind
	}
	if a.inspection != nil && a.inspection.owner == a.inputOwner().sourceOwner {
		return a.inspection.search
	}
	return search{}
}

func (a *app) findText(s search, includeCursor bool) error {
	source := a.navigationSource()
	if source == nil || a.sourceReadOnly() && (s.all || s.selection != nil) {
		return fmt.Errorf("search scope unavailable")
	}
	if !s.valid(source) {
		return fmt.Errorf("selection changed • select text again")
	}
	for d, hit := range a.candidates(source, s, includeCursor) {
		if s.all {
			a.raise(d)
		}
		d.ShowMatch(hit)
		if a.sourceReadOnly() {
			a.inspection = &inspectionSearch{a.inputOwner().sourceOwner, s}
		} else {
			a.lastFind = s
		}
		if a.job == nil {
			a.status = ""
		}
		return nil
	}
	return fmt.Errorf("cannot find %q", s.query)
}

func (a *app) searchShortcut(key tcell.Key) bool {
	switch key {
	case tcell.KeyCtrlR:
		a.promptEach = false
		a.searchOptions = search{}
		a.problem = ""
		a.newText.problem = ""
	default:
		return false
	}
	return true
}

func (a *app) submitSearch(all bool) {
	if !a.validateInput() {
		return
	}
	if len(a.input) == 0 {
		a.focus = 0
		a.problem = "Enter text to find"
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
	if !a.searchOptions.valid(a.current()) {
		a.problem = "Selection changed • select text again"
		return
	}
	if all || a.promptEach {
		a.previewReplacements()
		return
	}
	with := string(a.newText.input)
	for d, hit := range a.candidates(a.current(), a.searchOptions, true) {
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
	a.previewLabels = pathLabels{}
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
		a.formState = formState{}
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

// The query can be identical to the replacement in a case-only edit.
// Show an actual pending change from the highlighted file in that mode.
func (a *app) previewChange(width int) []string {
	from, to := a.searchOptions.query, string(a.newText.input)
	if a.searchOptions.fold && a.previewIndex < len(a.preview) {
		r := a.preview[a.previewIndex]
		if len(r.matches) > 0 {
			title := "Case-insensitive • example"
			if label := title + " from " + r.doc.name(); widthOf(label) <= width {
				title = label
			}
			return []string{title, replacementSummary(r.matches[0].Text, to, width)}
		}
	}
	return []string{replacementSummary(from, to, width)}
}

func (a *app) previewForm() form {
	_, h := a.screen.Size()
	width := a.formInner(64)
	total := 0
	for _, r := range a.preview {
		total += len(r.matches)
	}
	lines := append(a.previewChange(width), searchCount(total, len(a.preview), "replacement", "replacements"))
	return form{formState: &a.formState, title: "Replace All", notice: "In memory • Undo in each window",
		lines: lines,
		list: &formList{index: &a.previewIndex, page: listPage(h, len(lines), len(a.preview)), count: len(a.preview), title: "Changes by file", row: func(i, width int) string {
			label := a.previewLabels.label(i, len(a.preview), width-8, func(j int) (string, string, string) {
				d := a.preview[j].doc
				return fmt.Sprintf("#%d ", slices.Index(a.windows, d)+1), a.windowName(d), ""
			})
			return fmt.Sprintf("%6d  %s", len(a.preview[i].matches), label)
		}},
		buttons: []formButton{{accessLabel{label: "Apply"}, a.applyReplacements}, a.cancelButton(), a.helpButton()}}
}

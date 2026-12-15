package ide

import (
	"fmt"
	"iter"
	"slices"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

type search struct {
	query       string
	all         bool
	fold, whole bool
}
type replacement struct {
	doc     *document
	version uint64
	matches []editor.Match
}

func (a *app) searchPrompt() bool {
	return a.prompt == "find" || a.prompt == "replace" || a.prompt == "with"
}

// candidates starts just after the cursor, visits the other windows and
// wraps once. It leaves focus and the underlying selection alone.
func (a *app) candidates(s search, includeCursor bool) iter.Seq2[*document, editor.Match] {
	return func(yield func(*document, editor.Match) bool) {
		m := editor.Literal(s.query, s.fold, s.whole)
		d := a.current()
		start := slices.Index(a.windows, d)
		count := 1
		if s.all {
			count = len(a.windows)
		}
		for i := 0; i <= count; i++ {
			candidate := d
			if i > 0 && i < count {
				candidate = a.windows[(start+i)%count]
			}
			for row := 0; row < candidate.Len(); row++ {
				for hit := range m.Matches(row, candidate.Line(row)) {
					if candidate == d {
						after := row > d.Row() || row == d.Row() && (hit.Start.Col > d.Col() || includeCursor && hit.Start.Col == d.Col())
						if after != (i == 0) {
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
	if !a.searchPrompt() {
		return false
	}
	switch k.Key() {
	case tcell.KeyF2:
		a.searchOptions.fold = !a.searchOptions.fold
		return true
	case tcell.KeyF3:
		a.searchOptions.whole = !a.searchOptions.whole
		return true
	}
	if k.Key() == tcell.KeyTab {
		a.searchOptions.all = !a.searchOptions.all
		a.problem = ""
		return true
	}
	if a.prompt == "replace" && k.Key() == tcell.KeyEnter {
		if len(a.input) == 0 {
			a.problem = "Enter text to find"
			return true
		}
		a.searchOptions.query = string(a.input)
		a.prompt = "with"
		a.textField = textField{}
		return true
	}
	if a.prompt != "with" {
		return false
	}
	switch k.Key() {
	case tcell.KeyEnter:
		for d, hit := range a.candidates(a.searchOptions, true) {
			if hit.Text == string(a.input) {
				continue
			}
			a.raise(d)
			d.ReplaceMatches([]editor.Match{hit}, string(a.input))
			d.Move(hit.Start.Row, hit.Start.Col+utf8.RuneCountInString(string(a.input)))
			a.closeSearch("Replaced one match")
			return true
		}
		a.problem = "No changes"
	case tcell.KeyCtrlA:
		a.previewReplacements()
	default:
		return false
	}
	return true
}

func (a *app) previewReplacements() {
	s := a.searchOptions
	m := editor.Literal(s.query, s.fold, s.whole)
	docs := a.windows
	if !s.all {
		docs = []*document{a.current()}
	}
	a.preview = nil
	for _, d := range docs {
		r := replacement{doc: d, version: d.Version()}
		for row := 0; row < d.Len(); row++ {
			end := 0
			for hit := range m.Matches(row, d.Line(row)) {
				if hit.Start.Col < end {
					continue
				}
				end = hit.End.Col
				if hit.Text != string(a.input) {
					r.matches = append(r.matches, hit)
				}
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
	a.lastFind = a.searchOptions
	a.dialogState = dialogState{}
	a.view = ""
	a.status = status
}

func replacementCount(total, files int) string {
	edit, unit := "replacement", "file"
	if total != 1 {
		edit += "s"
	}
	if files != 1 {
		unit += "s"
	}
	return fmt.Sprintf("%d %s in %d %s", total, edit, files, unit)
}

func (a *app) applyReplacements() {
	total := 0
	for _, r := range a.preview {
		if !slices.Contains(a.windows, r.doc) || r.doc.Version() != r.version {
			a.dialogState = dialogState{}
			a.status = "Source changed • run Replace again"
			return
		}
	}
	for _, r := range a.preview {
		r.doc.ReplaceMatches(r.matches, string(a.input))
		total += len(r.matches)
	}
	a.closeSearch(replacementCount(total, len(a.preview)))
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
	a.put(x+2, y+1, width-4, shortName(a.searchOptions.query, (width-8)/2)+" → "+shortName(string(a.input), (width-8)/2), st)
	a.put(x+2, y+2, width-4, replacementCount(total, len(a.preview)), st.Bold(true))
	a.previewTop = min(a.previewTop, len(a.preview)-rows)
	for i, r := range a.preview[a.previewTop : a.previewTop+rows] {
		a.put(x+2, y+4+i, width-4, fmt.Sprintf("%6d  %s", len(r.matches), a.reviewName(r.doc, width-12)), st)
	}
}

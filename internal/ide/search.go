package ide

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

type search struct {
	query string
	all   bool
}
type replacement struct {
	doc   *document
	count int
}

func (a *app) searchPrompt() bool {
	return a.prompt == "find" || a.prompt == "replace" || a.prompt == "with"
}

// Search the tail of the current file, each other window in opening order,
// then wrap to the start. Only the winning document changes focus.
func (a *app) findText(s search, includeCursor bool) error {
	d := a.current()
	at := editor.Position{Row: d.Row(), Col: d.Col()}
	if !includeCursor {
		at.Col++
	}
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
		if p, ok := candidate.Search(s.query, at); ok {
			a.raise(candidate)
			candidate.ShowMatch(p, s.query)
			a.lastFind = s
			a.status = ""
			return nil
		}
		at = editor.Position{}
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
		s := a.searchOptions
		if err := a.findText(s, true); err != nil {
			a.problem = err.Error()
			return true
		}
		d := a.current()
		start := d.Anchor()
		d.Move(d.Row(), d.Col()+utf8.RuneCountInString(s.query))
		d.SelectFrom(start)
		if len(a.input) == 0 {
			d.Erase(false)
		} else {
			d.Insert(string(a.input))
		}
		a.closeSearch("Replaced one match")
	case tcell.KeyCtrlA:
		a.previewReplacements()
	default:
		return false
	}
	return true
}

func (a *app) previewReplacements() {
	s := a.searchOptions
	if s.query == string(a.input) {
		a.problem = "Replacement is identical"
		return
	}
	docs := a.windows
	if !s.all {
		docs = []*document{a.current()}
	}
	a.preview = nil
	for _, d := range docs {
		if n := strings.Count(d.Text(), s.query); n > 0 {
			a.preview = append(a.preview, replacement{d, n})
		}
	}
	if len(a.preview) == 0 {
		a.problem = "No matches"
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
		r.doc.ReplaceAll(a.searchOptions.query, string(a.input))
		total += r.count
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
		total += r.count
	}
	a.put(x+2, y+1, width-4, shortName(a.searchOptions.query, (width-8)/2)+" → "+shortName(string(a.input), (width-8)/2), st)
	a.put(x+2, y+2, width-4, replacementCount(total, len(a.preview)), st.Bold(true))
	a.previewTop = min(a.previewTop, len(a.preview)-rows)
	for i, r := range a.preview[a.previewTop : a.previewTop+rows] {
		a.put(x+2, y+4+i, width-4, fmt.Sprintf("%6d  %s", r.count, a.reviewName(r.doc, width-12)), st)
	}
}

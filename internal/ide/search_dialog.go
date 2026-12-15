package ide

import (
	"fmt"
	"slices"

	"github.com/gdamore/tcell/v2"
)

// Search text never enters the saved workspace or recent file list.
type searchSession struct {
	files                 *fileResults
	lastFind              search
	defaults              search
	queries, replacements []string
}

func rememberText(history []string, text string) []string {
	if i := slices.Index(history, text); i >= 0 {
		history = slices.Delete(history, i, i+1)
	}
	return slices.Insert(history[:min(len(history), 19)], 0, text)
}

func (a *app) rememberSearch(replace bool) {
	s := a.searchOptions
	a.defaults = search{fold: s.fold, whole: s.whole, backward: s.backward}
	a.queries = rememberText(a.queries, s.query)
	if replace {
		a.replacements = rememberText(a.replacements, string(a.input))
	}
}

func (a *app) recallSearch(key tcell.Key) bool {
	if a.recall > 0 && key == tcell.KeyEsc {
		a.textField, a.recall = a.draftField, 0
		return true
	}
	if key != tcell.KeyUp && key != tcell.KeyDown {
		a.recall = 0
		return false
	}
	list := a.queries
	if a.prompt == "with" {
		list = a.replacements
	}
	if len(list) == 0 {
		a.problem = "No history yet"
		return true
	}
	if a.recall == 0 {
		a.draftField = a.textField
	}
	if key == tcell.KeyUp {
		a.recall = min(len(list), a.recall+1)
	} else {
		a.recall = max(0, a.recall-1)
	}
	if a.recall == 0 {
		a.textField = a.draftField
		return true
	}
	a.textField = textField{input: []rune(list[a.recall-1])}
	a.caret = len(a.input)
	return true
}

func checkOption(label string, on bool) string {
	if on {
		return "[x] " + label
	}
	return "[ ] " + label
}

func (a *app) drawSearch(w, h int) {
	width := min(66, w-4)
	x, y := (w-width)/2, (h-11)/2
	st := a.palette[dialogText]
	s := a.searchOptions
	title := prompts[a.prompt].title
	if a.prompt == "scanning" {
		title = "Find in Files • Scanning…"
	}
	a.box(x, y, width, 11, " "+title+" ", st, raisedFrame)
	x += 2
	width -= 4
	label := "Text to find"
	if a.prompt == "with" {
		label = "Find: " + s.query
	}
	a.put(x, y+1, width, label, st)
	a.inputField(x, y+2, width)
	option := func(dx, dy int, label string, key tcell.Key) {
		n := min(widthOf(label), width-dx)
		a.put(x+dx, y+dy, n, label, st.Bold(true))
		a.control(x+dx, y+dy, n, func() { a.key(tcell.NewEventKey(key, 0, 0)) })
	}
	right := width / 2
	matchCase, whole, prompt := "Match case", "Whole words", "Prompt on replace"
	if right < 19 {
		matchCase, whole = "Case", "Words"
	}
	if width-right < 24 {
		prompt = "Prompt"
	}
	option(0, 4, "F2 "+checkOption(matchCase, !s.fold), tcell.KeyF2)
	option(right, 4, "F3 "+checkOption(whole, s.whole), tcell.KeyF3)
	if a.prompt == "findFiles" || a.prompt == "scanning" {
		root := "Resolving search root…"
		if a.area.Root != "" {
			root = "Root: " + shortName(a.area.Root, width-6)
		}
		a.put(x, y+5, width, root, st)
		if a.prompt == "scanning" || a.pending == "findFiles" {
			a.screen.HideCursor()
			a.put(x, y+7, width, "Esc cancels", st)
			return
		}
		if a.files != nil {
			option(0, 6, "F5 Previous results", tcell.KeyF5)
		}
	} else {
		option(0, 5, "F4 "+s.direction(), tcell.KeyF4)
		if a.prompt != "find" {
			option(right, 5, "F5 "+checkOption(prompt, a.promptEach), tcell.KeyF5)
		}
		option(0, 6, "Tab "+s.scopeName(), tcell.KeyTab)
	}
	option(0, 8, "↑↓ History", tcell.KeyUp)
	option(right, 8, "F6 Reset", tcell.KeyF6)
	if a.problem != "" {
		a.put(x, y+9, width, a.problem, a.palette[diagnosticText].Bold(true))
	} else if a.recall > 0 {
		a.put(x, y+9, width, fmt.Sprintf("History %d • Esc restores draft", a.recall), st)
	}
}

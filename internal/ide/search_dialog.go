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
		a.replacements = rememberText(a.replacements, string(a.newText.input))
	}
}

func checkOption(label string, on bool) string {
	if on {
		return "[x] " + label
	}
	return "[ ] " + label
}

func (a *app) drawFileSearch(w, h int) {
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
	a.put(x, y+1, width, label, st)
	a.inputField(x, y+2, width)
	option := func(dx, dy int, label string, key tcell.Key) {
		n := min(widthOf(label), width-dx)
		a.put(x+dx, y+dy, n, label, st.Bold(true))
		a.control(x+dx, y+dy, n, func() { a.key(tcell.NewEventKey(key, 0, 0)) })
	}
	right := width / 2
	matchCase, whole := "Match case", "Whole words"
	if right < 19 {
		matchCase, whole = "Case", "Words"
	}
	option(0, 4, "F2 "+checkOption(matchCase, !s.fold), tcell.KeyF2)
	option(right, 4, "F3 "+checkOption(whole, s.whole), tcell.KeyF3)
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
	option(0, 8, "↑↓ History", tcell.KeyUp)
	option(right, 8, "F6 Reset", tcell.KeyF6)
	if a.problem != "" {
		a.put(x, y+9, width, a.problem, a.palette[diagnosticText].Bold(true))
	} else if a.recall > 0 {
		a.put(x, y+9, width, fmt.Sprintf("History %d • Esc restores draft", a.recall), st)
	}
}

func (a *app) searchForm() form {
	s := &a.searchOptions
	f := form{formState: &a.formState, title: prompts[a.prompt].title, shortcut: a.searchShortcut}
	f.fields = []formField{{"Text to find", "Find", &a.textField, &a.queries}}
	options := formPanel{title: "Options", cursor: &a.optionCursor, choices: []formChoice{
		{"Case sensitive", "Case", 'c', !s.fold, false, func() { s.fold = !s.fold }},
		{"Whole words only", "Words", 'w', s.whole, false, func() { s.whole = !s.whole }},
	}}
	f.buttons = []formButton{{"OK", 'o', func() { a.submitSearch(false) }}}
	if a.prompt == "replace" {
		f.fields = append(f.fields, formField{"New text", "New", &a.newText, &a.replacements})
		options.choices = append(options.choices, formChoice{"Prompt on replace", "Prompt", 'p', a.promptEach, false, func() { a.promptEach = !a.promptEach }})
		f.buttons = append(f.buttons, formButton{"Change All", 'g', func() { a.submitSearch(true) }})
	}
	f.buttons = append(f.buttons, formButton{"Cancel", 'n', a.cancelBatch}, formButton{"Help", 'h', func() { a.key(tcell.NewEventKey(tcell.KeyF1, 0, 0)) }})
	disabled := !a.current().Selected()
	if disabled {
		f.note = "Select text before opening dialog"
	}
	f.panels = []formPanel{
		options,
		{title: "Direction", choices: []formChoice{
			{"Forward", "Forward", 'f', !s.backward, false, func() { s.backward = false }},
			{"Backward", "Backward", 'b', s.backward, false, func() { s.backward = true }},
		}},
		{title: "Scope", choices: []formChoice{
			{"Current file", "Current", 'c', !s.all && s.selection == nil, false, func() { s.all, s.selection = false, nil }},
			{"Selected text", "Selected", 's', s.selection != nil, disabled, a.selectScope},
			{"All open files", "All open", 'a', s.all, false, func() { s.all, s.selection = true, nil }},
		}},
		{title: "Origin", choices: []formChoice{
			{"From cursor", "From here", 'f', !s.entire, false, func() { s.entire = false }},
			{"Entire scope", "Entire", 'e', s.entire, false, func() { s.entire = true }},
		}},
	}
	return f
}

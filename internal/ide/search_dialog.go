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

func (a *app) fileSearchForm() form {
	root := "Resolving search root…"
	if a.area.Root != "" {
		root = "Root: " + shortName(a.area.Root, a.formInner(64)-6)
	}
	f := form{formState: &a.formState, title: prompts["findFiles"].title, lines: []string{root}}
	if a.prompt == "scanning" || a.pending == "findFiles" {
		f.title += " • Scanning…"
		f.lines = append(f.lines, queryLine(string(a.input), a.formInner(64)))
		if a.scanned > 0 {
			f.lines = append(f.lines, fmt.Sprintf("%d files scanned", a.scanned))
		}
		f.buttons = []formButton{a.cancelButton()}
		return f
	}
	f.fields = []formField{{label: "Text to find", short: "Find", value: &a.textField, history: &a.queries}}
	f.panels = []formPanel{a.matchOptions()}
	previous := formButton{"Previous results", 'v', a.previousResults}
	if a.files == nil {
		previous.run = nil
	}
	f.buttons = []formButton{{"Search", 's', a.submitFileSearch}, previous, a.cancelButton(), a.helpButton()}
	if previous.run != nil {
		f.extra = append(f.extra, keyHint(tcell.KeyF5, "F5", previous.label))
	}
	f.extra = append(f.extra, keyHint(tcell.KeyF6, "F6", "Reset"))
	f.shortcut = func(key tcell.Key) bool {
		switch key {
		case tcell.KeyF5:
			if previous.run != nil {
				previous.run()
			}
			return true
		case tcell.KeyF2, tcell.KeyF3, tcell.KeyF6, tcell.KeyCtrlR:
			return a.searchShortcut(key)
		}
		return false
	}
	return f
}

func (a *app) matchOptions() formPanel {
	s := &a.searchOptions
	return formPanel{title: "Options", cursor: &a.optionCursor, choices: []formChoice{
		{"Case sensitive", "Case", 'c', !s.fold, false, func() { s.fold = !s.fold }},
		{"Whole words only", "Words", 'w', s.whole, false, func() { s.whole = !s.whole }},
	}}
}

func (a *app) searchForm() form {
	s := &a.searchOptions
	f := form{formState: &a.formState, title: prompts[a.prompt].title, shortcut: a.searchShortcut}
	f.fields = []formField{{label: "Text to find", short: "Find", value: &a.textField, history: &a.queries}}
	options := a.matchOptions()
	f.buttons = []formButton{{"OK", 'o', func() { a.submitSearch(false) }}}
	if a.prompt == "replace" {
		f.fields = append(f.fields, formField{label: "New text", short: "New", value: &a.newText, history: &a.replacements, formatHistory: replacementHistory})
		options.choices = append(options.choices, formChoice{"Prompt on replace", "Prompt", 'p', a.promptEach, false, func() { a.promptEach = !a.promptEach }})
		f.buttons = append(f.buttons, formButton{"Change All", 'g', func() { a.submitSearch(true) }})
	}
	f.buttons = append(f.buttons, a.cancelButton(), a.helpButton())
	disabled := !a.current().Selected()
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

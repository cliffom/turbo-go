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
	previous := formButton{markedLabel("&Previous results"), a.previousResults}
	if a.files == nil {
		previous.run = nil
	}
	f.buttons = []formButton{{markedLabel("&Search"), a.submitFileSearch}, previous, a.cancelButton(), a.helpButton()}
	if previous.run != nil {
		if f.field() != nil {
			f.extra = append(f.extra, keyHint(tcell.KeyF5, "F5", previous.label))
		} else {
			f.extra = buttonHints(f.buttons[1:2])
		}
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
		panelChoice("&Case sensitive", "&Case", !s.fold, false, func() { s.fold = !s.fold }),
		panelChoice("&Whole words only", "&Words", s.whole, false, func() { s.whole = !s.whole }),
	}}
}

func (a *app) searchForm() form {
	s := &a.searchOptions
	f := form{formState: &a.formState, title: prompts[a.prompt].title, shortcut: a.searchShortcut}
	f.fields = []formField{{label: "Text to find", short: "Find", value: &a.textField, history: &a.queries}}
	options := a.matchOptions()
	f.buttons = []formButton{{markedLabel("&OK"), func() { a.submitSearch(false) }}}
	if a.prompt == "replace" {
		f.fields = append(f.fields, formField{label: "New text", short: "New", value: &a.newText, history: &a.replacements, formatHistory: replacementHistory})
		options.choices = append(options.choices, panelChoice("&Prompt on replace", "&Prompt", a.promptEach, false, func() { a.promptEach = !a.promptEach }))
		f.buttons = append(f.buttons, formButton{markedLabel("Change A&ll"), func() { a.submitSearch(true) }})
		if f.field() == nil {
			f.extra = buttonHints(f.buttons[1:])
		}
	}
	f.buttons = append(f.buttons, a.cancelButton(), a.helpButton())
	disabled := !a.current().Selected()
	f.panels = []formPanel{
		options,
		{title: "Direction", choices: []formChoice{
			panelChoice("&Forward", "&Forward", !s.backward, false, func() { s.backward = false }),
			panelChoice("&Backward", "&Backward", s.backward, false, func() { s.backward = true }),
		}},
		{title: "Scope", choices: []formChoice{
			panelChoice("&Current file", "&Current", !s.all && s.selection == nil, false, func() { s.all, s.selection = false, nil }),
			panelChoice("&Selected text", "&Selected", s.selection != nil, disabled, a.selectScope),
			panelChoice("&All open files", "&All open", s.all, false, func() { s.all, s.selection = true, nil }),
		}},
		{title: "Origin", choices: []formChoice{
			panelChoice("&From cursor", "&From here", !s.entire, false, func() { s.entire = false }),
			panelChoice("&Entire scope", "&Entire", s.entire, false, func() { s.entire = true }),
		}},
	}
	return f
}

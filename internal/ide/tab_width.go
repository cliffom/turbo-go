package ide

import "strings"

const defaultTabWidth = 4

// Tab stops start at the first source cell, independent of the gutter and scrolling.
func nextTab(column, width int) int {
	return column + width - column%width
}

func (a *app) tabWidthForm() form {
	draft := &a.tabDraft
	columns := formPanel{title: "Columns", choices: []formChoice{
		panelChoice("&2", "&2", *draft == 2, false, func() { *draft = 2 }),
		panelChoice("&4 (default)", "&4 (default)", *draft == 4, false, func() { *draft = 4 }),
		panelChoice("&8", "&8", *draft == 8, false, func() { *draft = 8 }),
	}}
	apply := func() {
		a.tabWidth = *draft
		a.dialogState = dialogState{}
	}
	reset := func() {
		*draft = defaultTabWidth
		a.focus = 0
	}
	return form{
		formState: &a.formState, title: commandByID(cmdTabWidth).label, width: 56,
		lines:  []string{"All source views • This session", "Preview  |" + strings.Repeat(" ", *draft) + "name := 1"},
		panels: []formPanel{columns},
		buttons: []formButton{
			{markedLabel("&Apply"), apply},
			{markedLabel("&Reset"), reset},
			a.cancelButton(), a.helpButton(),
		},
	}
}

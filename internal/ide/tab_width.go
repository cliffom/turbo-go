package ide

import (
	"strings"

	"github.com/cliffom/turbo-go/internal/project"
)

// Tab stops start at the first source cell, independent of the gutter and scrolling.
func nextTab(column, width int) int {
	return column + width - column%width
}

func (a *app) tabWidthForm() form {
	draft := &a.tabDraft
	columns := formPanel{title: "Columns", choices: []formChoice{
		panelChoice("&2", "&2", *draft == project.NarrowTabWidth, false, func() { *draft = project.NarrowTabWidth }),
		panelChoice("&4 (default)", "&4 (default)", *draft == project.DefaultTabWidth, false, func() { *draft = project.DefaultTabWidth }),
		panelChoice("&8", "&8", *draft == project.WideTabWidth, false, func() { *draft = project.WideTabWidth }),
	}}
	apply := func() {
		a.tabWidth = *draft
		a.rememberOption(cmdTabWidth)
		a.dialogState = dialogState{}
	}
	reset := func() {
		*draft = project.DefaultTabWidth
		a.focus = 0
	}
	return form{
		formState: &a.formState, title: commandByID(cmdTabWidth).label, width: 56,
		lines:  []string{"All workspaces • Remembered", "Preview  |" + strings.Repeat(" ", *draft) + "name := 1"},
		panels: []formPanel{columns},
		buttons: []formButton{
			{markedLabel("&Apply"), apply},
			{markedLabel("&Reset"), reset},
			a.cancelButton(), a.helpButton(),
		},
	}
}

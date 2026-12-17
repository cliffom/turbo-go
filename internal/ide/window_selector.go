package ide

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Filter in opening order. Row numbers always refer to the Window menu.
func (a *app) filterWindows() {
	query := strings.ToLower(string(a.input))
	a.windowRows = a.windowRows[:0]
	a.windowIndex, a.listTop = 0, 0
	for i, d := range a.windows {
		if query == "" {
			if d == a.current() {
				a.windowIndex = i
			}
		} else if !matchesLetters(a.windowPath(d), query) {
			continue
		}
		a.windowRows = append(a.windowRows, i)
	}
}

func (a *app) focusWindowRow(row int) {
	index := a.windowRows[row]
	a.dialogState = dialogState{}
	a.chooseWindow(index)
}

func (a *app) windowSelectorForm() form {
	_, h := a.screen.Size()
	list := &formList{
		title: "Windows", index: &a.windowIndex, count: len(a.windowRows),
		page: listPage(h, 1, min(len(a.windows), 9)), empty: "No matching windows",
		row: func(row, width int) string {
			i := a.windowRows[row]
			d := a.windows[i]
			active, dirty := " ", ""
			if d == a.current() {
				active = "✓"
			}
			if d.dirty() {
				dirty = " *"
			}
			prefix := fmt.Sprintf("%s %2d  ", active, i+1)
			return prefix + a.windowLabel(d, width-widthOf(prefix)-len(dirty)) + dirty
		},
	}
	f := form{formState: &a.formState, title: "Window Selector", width: 60,
		fields: []formField{{label: "Filter", short: "Filter", value: &a.textField}},
		list:   list, changed: a.filterWindows, detail: "1–9 Jump   ↑↓ Select   ✓ Active",
		buttons: []formButton{{markedLabel("&Focus"), nil}, a.cancelButton()}}
	if f.field() != nil {
		f.extra = []hint{keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear")}
	}
	if list.count > 0 {
		list.open = func() { a.focusWindowRow(a.windowIndex) }
		f.buttons[0].run = list.open
	} else if f.field() != nil {
		f.notice = "Ctrl+U clears the filter"
	} else {
		f.notice = "Tab back to Filter"
	}
	return f
}

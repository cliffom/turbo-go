package ide

import (
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Keep fuzzy matches inside a command name. Crossing menu boundaries
// would match "save" against "Search → Viewport Top".
func commandSubsequence(text, query string) bool {
	rest := strings.ToLower(text)
	for _, r := range query {
		var ok bool
		_, rest, ok = strings.Cut(rest, string(r))
		if !ok {
			return false
		}
	}
	return true
}

func (m commandMatch) primaryKey() string {
	keys, _, _ := strings.Cut(m.keys, "\n")
	key, _, _ := strings.Cut(keys, " / ")
	return key
}

func (m commandMatch) row(width int) string {
	key := m.primaryKey()
	room := width - widthOf(key) - 1
	path := m.path
	if widthOf(path) > room {
		// Keep the menu mnemonic and the action visible on compact screens.
		_, label, _ := strings.Cut(path, " → ")
		path = excerpt(path[:1]+"→"+label, 0, room, true)
	}
	return path + strings.Repeat(" ", max(1, width-widthOf(path)-widthOf(key))) + key
}

func (a *app) paletteForm() form {
	_, h := a.screen.Size()
	matches := a.commandMatches(string(a.input), true)
	a.paletteIndex = min(a.paletteIndex, max(0, len(matches)-1))
	list := &formList{title: "Matches", index: &a.paletteIndex, count: len(matches), page: listPage(h, 1, 7),
		empty: "No matching commands", distinct: true,
		row: func(i, width int) string { return matches[i].row(width) }}
	f := form{formState: &a.formState, title: "Command Palette", width: 60,
		fields: []formField{{label: "Search", short: "Search", value: &a.textField}},
		list:   list, changed: func() { a.paletteIndex, a.listTop = 0, 0 },
		buttons: []formButton{{markedLabel("&Run"), nil}, {markedLabel("&Fill"), nil}, a.cancelButton()}}
	if len(matches) == 0 {
		f.notice = "Ctrl+U clears the search"
		return f
	}
	selected := matches[a.paletteIndex]
	f.detail = a.commandHintText(selected.id, true)
	if widthOf(selected.path)+widthOf(selected.primaryKey())+5 > a.formInner(f.width) {
		f.detail = selected.path
	}
	// A double-click selects its row before invoking open, even if the old row was disabled.
	list.open = func() {
		id := matches[a.paletteIndex].id
		if a.disabled(id) == "" {
			a.dialogState = dialogState{}
			a.execute(id)
		}
	}
	if reason := a.disabled(selected.id); reason != "" {
		f.notice = reason
	} else {
		f.buttons[0].run = list.open
	}
	fill := func() {
		a.input = []rune(selected.name)
		a.caret = len(a.input)
		f.changed()
		f.move(0)
	}
	f.buttons[1].run = fill
	f.shortcut = func(key tcell.Key) bool {
		if key != tcell.KeyRight || f.focus != 0 || a.caret != len(a.input) {
			return false
		}
		fill()
		return true
	}
	if f.focus == 0 && a.caret == len(a.input) {
		f.extra = []hint{keyHint(tcell.KeyRight, "→", "Fill")}
	}
	return f
}

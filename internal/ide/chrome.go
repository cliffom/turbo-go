package ide

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
)

var (
	disabledInk = style(0x555565, 0xd4d4d4)
	gutter      = style(0x98baff, 0x0000aa)
)

// mnemonic draws both a color and an underline, including on the selected row.
func (a *app) mnemonic(x, y int, label string, letter rune, base, accent tcell.Style) {
	a.put(x, y, len(label), label, base)
	i := strings.IndexRune(strings.ToLower(label), letter)
	if i >= 0 {
		a.put(x+i, y, 1, label[i:i+1], accent.Underline(true).Bold(true))
	}
}

func (a *app) menuBar(w int) {
	a.fill(0, 0, w, paper)
	x, start := 1, 0
	for i, m := range menus {
		base, accent := paper, hot
		if i == a.menu {
			start = x
			base = focus
			accent = focus.Foreground(tcell.NewHexColor(0xffff55))
		}
		label := m.name
		if w < 65 {
			label = label[:1]
		}
		a.mnemonic(x, 0, " "+label+" ", m.mnemonic(), base, accent)
		x += len(label) + 2
	}
	if w >= x+12 {
		a.put(w-11, 0, 10, "Turbo Go", paper.Bold(true))
	}
	if a.menu < 0 {
		return
	}
	a.screen.HideCursor()
	m := menus[a.menu]
	width := 34
	start = min(start, w-width-2)
	title := ""
	if w < 65 {
		title = " " + m.name + " "
	}
	a.box(start, 1, width, len(m.commands)+2, title, paper, true)
	for i, c := range m.commands {
		base, accent := paper, hot
		active := i == a.item
		disabled := a.disabled(c.id) != ""
		if active {
			base = focus
			accent = focus.Foreground(tcell.NewHexColor(0xffff55))
		}
		if disabled {
			base = disabledInk
			if active {
				base = style(0xffffff, 0x555565)
			}
			accent = base
		}
		a.fill(start+1, 2+i, width-2, base)
		if active {
			a.put(start+1, 2+i, 1, "›", base)
		}
		a.mnemonic(start+3, 2+i, a.label(c), c.mnemonic, base, accent)
		key := c.shortcut()
		a.put(start+width-len(key)-2, 2+i, len(key), key, base)
	}
}

type hint struct{ key, label string }

func commandHint(id string) hint {
	c := commandByID(id)
	return hint{c.shortcut(), c.label}
}

func (a *app) hints() []hint {
	back := hint{"Esc", "Back"}
	menuKey := hint{"F10", "Menu"}
	switch {
	case a.prompt == "discard":
		return []hint{{"S", "Save"}, {"D", "Discard"}, {"Esc", "Cancel"}}
	case a.prompt != "":
		return []hint{{"Enter", "Accept"}, {"Esc", "Cancel"}, {"←→", "Move"}, {"Ctrl+U", "Clear"}}
	case a.menu >= 0:
		reason := a.disabled(menus[a.menu].commands[a.item].id)
		if reason != "" {
			return []hint{{"Esc", "Cancel"}, {"↑↓", "Select"}, {"", reason}}
		}
		return []hint{{"←→", "Menu"}, {"↑↓", "Select"}, {"Enter", "Choose"}, {"Esc", "Cancel"}, {"Alt+letter", "Open menu"}}
	case a.view == "User Screen":
		h := []hint{{"Esc", "Editor"}, {"↑↓", "Scroll"}}
		if a.job != nil {
			h = append(h, commandHint("stop"))
		}
		return append(h, hint{"", a.status})
	case a.view == "Messages":
		return []hint{back, {"Enter", "Go to error"}, {"↑↓", "Select"}, {"←→", "Scroll text"}}
	case a.view == "Help":
		return []hint{back, {"↑↓", "Scroll"}, menuKey, {"Ctrl+P", "Menu"}}
	case a.paused != nil:
		return []hint{commandHint("stepIn"), commandHint("next"), {commandByID("run").shortcut(), "Continue"}, commandHint("stop"), menuKey}
	case a.job != nil:
		return []hint{commandHint("stop"), menuKey, commandHint("screen"), {"", "Source read only"}}
	default:
		return []hint{commandHint("help"), menuKey, commandHint("run"), commandHint("save"), commandHint("open"), commandHint("build"), commandHint("exit"), commandHint("find"), commandHint("break")}
	}
}

func (a *app) footer(w, y int) {
	a.fill(0, y, w, paper)
	x := 1
	for _, item := range a.hints() {
		n := uniseg.StringWidth(item.key)
		size := n + 1 + uniseg.StringWidth(item.label)
		if x+size > w && n != 0 {
			continue
		}
		a.put(x, y, n, item.key, hot.Bold(true))
		a.put(x+n+1, y, w-x-n-1, item.label, paper)
		x += size + 2
	}
}

func (a *app) helpRows(w int) []string {
	rows := []string{"F10 or Ctrl+P opens the menus. Alt + letter opens one directly.", "Use the underlined letter to choose an action."}
	for _, m := range menus {
		for i, c := range m.commands {
			key := c.shortcut()
			if c.alternate != 0 {
				key += "  /  " + keyName(c.alternate)
			}
			if w < 60 {
				rows = append(rows, fmt.Sprintf("%-18s %s", a.label(c), c.shortcut()))
			} else {
				group := ""
				if i == 0 {
					group = fmt.Sprintf("Alt+%c  %s", m.name[0], m.name)
				}
				rows = append(rows, fmt.Sprintf("%-16s %-20s %s", group, a.label(c), key))
			}
		}
	}
	return append(rows, "", "Set a breakpoint on line 7 of the starter, then Run.", "Build and Run save your changes first.")
}

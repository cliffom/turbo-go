package ide

import (
	"fmt"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"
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
	a.fill(0, 0, w, a.palette[menuText])
	x, start := 1, 0
	for i, m := range menus {
		base, accent := a.palette[menuText], a.palette[mnemonicText]
		if i == a.menu {
			start = x
			base = a.palette[selection]
			accent = a.palette[selectedMnemonic]
		}
		label := m.name
		if w < 65 {
			label = label[:1]
		}
		a.mnemonic(x, 0, " "+label+" ", m.mnemonic(), base, accent)
		x += len(label) + 2
	}
	if w >= x+12 {
		a.put(w-11, 0, 10, "Turbo Go", a.palette[menuText].Bold(true))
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
	height := len(m.commands) + 2
	rows := 0
	if m.name == "Window" {
		_, h := a.screen.Size()
		rows = min(len(a.windows), h-height-3)
		height += 1 + rows
	}
	a.box(start, 1, width, height, title, a.palette[menuText], raisedFrame)
	if rows > 0 {
		a.windowList(start, len(m.commands)+2, width, rows)
	}
	for i, c := range m.commands {
		base, accent := a.palette[menuText], a.palette[mnemonicText]
		active := i == a.item
		disabled := a.disabled(c.id) != ""
		if active {
			base = a.palette[selection]
			accent = a.palette[selectedMnemonic]
		}
		if disabled {
			base = a.palette[unavailable]
			if active {
				base = a.palette[selectedUnavailable]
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
	case a.draft != nil:
		if a.tiled && !canTile(a.desktop(), len(a.windows)) {
			return []hint{{"Esc", "Cancel"}, {"", "Enlarge terminal to adjust"}}
		}
		action, other := "Move", "Size"
		if a.draft.resize {
			action, other = other, action
		}
		return []hint{{"↔↕", action}, {"Tab", other}, {"Enter", "OK"}, {"Esc", "Cancel"}, {"Shift+arrows", "Resize"}}
	case a.prompt == "discard":
		return []hint{{"S", "Save"}, {"D", "Discard"}, {"Esc", "Cancel"}}
	case a.prompt == "target":
		if a.results != nil {
			return []hint{{"Esc", "Cancel scan"}}
		}
		return []hint{{"Enter", "Select"}, {"↑↓", "Move"}, {"PgUp/Dn", "Page"}, {"Esc", "Cancel"}}
	case a.picker != nil:
		h := []hint{{"Enter", "Open"}, {"↑↓", "Select"}, {"Esc", "Back"}}
		switch a.prompt {
		case "open":
			return append(h, hint{"Bksp", "Parent"}, hint{"Tab", "Browse path"}, hint{"Ctrl+U", "Clear"})
		case "recent":
			return append(h, hint{"Del", "Remove"})
		default:
			return append(h, hint{"Ctrl+U", "Clear"}, hint{"PgUp/Dn", "Page"})
		}
	case a.prompt != "":
		return []hint{{"Enter", "Accept"}, {"Esc", "Cancel"}, {"←→", "Move"}, {"Ctrl+U", "Clear"}}
	case a.menu >= 0:
		if a.item >= len(menus[a.menu].commands) {
			if a.job != nil {
				return []hint{{"Esc", "Cancel"}, {"", "Stop the current job first"}}
			}
			return []hint{{"Enter", "Switch"}, {"↑↓", "Select"}, {"1–9", "Window"}, {"Esc", "Cancel"}}
		}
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
		h := []hint{commandHint("help"), menuKey, commandHint("run"), commandHint("save"), commandHint("open"), commandHint("build")}
		if len(a.windows) > 1 {
			h = append(h, commandHint("nextWindow"))
		}
		return append(h, commandHint("exit"), commandHint("target"), commandHint("find"), commandHint("break"))
	}
}

func (a *app) footer(w, y int) {
	a.fill(0, y, w, a.palette[menuText])
	x := 1
	for _, item := range a.hints() {
		n := uniseg.StringWidth(item.key)
		size := n + 1 + uniseg.StringWidth(item.label)
		if x+size > w && n != 0 {
			continue
		}
		a.put(x, y, n, item.key, a.palette[mnemonicText].Bold(true))
		a.put(x+n+1, y, w-x-n-1, item.label, a.palette[menuText])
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
	return append(rows, "", "Open accepts paths. Tab browses a folder. Backspace goes up.",
		"Quick Open matches letters in order across the module.",
		"Open Recent lists files and projects. Del removes a row.",
		"Size / Move uses arrows. Tab switches move and resize.",
		"Shift+arrows resize. Enter accepts. Esc cancels.",
		"Select Target chooses a command for every source window.",
		"Messages recalls errors. Enter jumps to the selected line.",
		"Run uses breakpoints in all open files built into the target.",
		"● Breakpoint   ▶ Execution line   ▶● Both",
		"Set a breakpoint on line 7 of the starter, then Run.", "Build and Run save your changes first.")
}

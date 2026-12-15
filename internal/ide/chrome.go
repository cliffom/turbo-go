package ide

import (
	"fmt"
	"slices"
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
		a.control(x, 0, len(label)+2, func() {
			a.key(tcell.NewEventKey(tcell.KeyRune, m.mnemonic(), tcell.ModAlt))
		})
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
	if m.name == "Edit" {
		width = 38
	}
	start = min(start, w-width-2)
	title := ""
	if w < 65 {
		title = " " + m.name + " "
	}
	_, h := a.screen.Size()
	count := min(len(m.commands), h-4)
	first := max(0, min(a.item-count+1, len(m.commands)-count))
	height := count + 2
	if count < len(m.commands) {
		title = fmt.Sprintf(" %s %d–%d / %d ", m.name, first+1, first+count, len(m.commands))
	}
	rows := 0
	if m.name == "Window" {
		rows = min(len(a.windows), h-height-3)
		height += 1 + rows
	}
	a.box(start, 1, width, height, title, a.palette[menuText], raisedFrame)
	if rows > 0 {
		a.windowList(start, len(m.commands)+2, width, rows)
	}
	for i, c := range m.commands[first : first+count] {
		base, accent := a.palette[menuText], a.palette[mnemonicText]
		active := first+i == a.item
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
		a.menuRow(start+1, 2+i, width-2, first+i)
		a.fill(start+1, 2+i, width-2, base)
		if active {
			a.put(start+1, 2+i, 1, "›", base)
		}
		a.mnemonic(start+3, 2+i, a.label(c), c.mnemonic, base, accent)
		key := c.shortcut()
		cells := uniseg.StringWidth(key)
		a.put(start+width-cells-2, 2+i, cells, key, base)
	}
}

func (a *app) menuRow(x, y, width, item int) {
	a.control(x, y, width, func() {
		a.item = item
		a.key(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	})
}

type hint struct {
	key, label string
	binding    command
}

func keyHint(key tcell.Key, name, label string) hint {
	return hint{name, label, command{key: key}}
}

func commandHint(id string) hint {
	c := commandByID(id)
	return hint{c.shortcut(), c.label, c}
}

func (a *app) hints() []hint {
	back := keyHint(tcell.KeyEsc, "Esc", "Back")
	menuKey := keyHint(tcell.KeyF10, "F10", "Menu")
	if a.topic != nil {
		h := []hint{back}
		if a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		if !a.topic.shortcuts {
			all := commandHint("help")
			all.label = "Shortcuts"
			h = append(h, all)
		}
		return append(h, hint{key: "↑↓", label: "Scroll"}, hint{key: "PgUp/Dn", label: "Page"})
	}
	switch {
	case a.switching:
		return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel workspace change")}
	case a.lang.popup.doc != "":
		p := a.lang.popup
		if a.lang.query.Target.Label != "" {
			return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel"), {label: "Loading documentation…"}}
		}
		h := []hint{back}
		if len(p.links) > 0 {
			h = append(h, keyHint(tcell.KeyTab, "Tab", "Link"))
		}
		if p.notice != "" {
			h = append(h, hint{label: p.notice})
		} else if p.selected > 0 {
			h = append(h, keyHint(tcell.KeyEnter, "Enter", "Follow"))
		} else if len(p.items) > 0 && len(p.history) == 0 {
			h = append(h, keyHint(tcell.KeyEnter, "Enter", "Accept"))
		}
		arrows := "Scroll"
		if p.selected > 0 {
			arrows = "Select"
		}
		return append(h, hint{key: "↑↓", label: arrows}, hint{key: "PgUp/Dn", label: "Page"})
	case len(a.lang.popup.items) > 0:
		return []hint{commandHint("help"), keyHint(tcell.KeyEnter, "Enter", "Accept"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "↑↓", label: "Select"}}
	case a.lang.popup.message != "":
		return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.draft != nil:
		if a.tiled && !canTile(a.desktop(), len(a.windows)) {
			return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "", label: "Enlarge terminal to adjust"}}
		}
		action, other := "Move", "Size"
		if a.draft.resize {
			action, other = other, action
		}
		return []hint{{key: "↔↕", label: action}, keyHint(tcell.KeyTab, "Tab", other), keyHint(tcell.KeyEnter, "Enter", "OK"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "Shift+arrows", label: "Resize"}}
	case a.prompt == "bookmarks":
		return a.bookmarkHints()
	case a.prompt == "scanning" || a.pending == "findFiles":
		return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.prompt == "findFiles":
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Search"), keyHint(tcell.KeyEsc, "Esc", "Back")}
	case a.prompt == "fileResults":
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Open"), {key: "↑↓", label: "Select"}, keyHint(tcell.KeyF11, "F11", "New search"), keyHint(tcell.KeyEsc, "Esc", "Back")}
	case a.prompt == "reviewReplace":
		all := "All Remaining"
		if w, _ := a.screen.Size(); w < 47 {
			all = "Rest"
		}
		return []hint{{"R", "Replace", command{key: tcell.KeyRune, mnemonic: 'r'}}, {"S", "Skip", command{key: tcell.KeyRune, mnemonic: 's'}}, {"A", all, command{key: tcell.KeyRune, mnemonic: 'a'}}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.prompt == "confirmReplace":
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Apply"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "↑↓", label: "Scroll"}}
	case a.prompt == "with":
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Replace"), keyHint(tcell.KeyCtrlA, "Ctrl+A", "Replace All"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), keyHint(tcell.KeyTab, "Tab", "Scope")}
	case a.searchPrompt():
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Accept"), keyHint(tcell.KeyTab, "Tab", "Scope"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear")}
	case a.prompt == "endings":
		return []hint{{"L", "LF", command{key: tcell.KeyRune, mnemonic: 'l'}}, {"W", "CRLF", command{key: tcell.KeyRune, mnemonic: 'w'}}, {"C", "Save a Copy", command{key: tcell.KeyRune, mnemonic: 'c'}}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.prompt == "reload":
		return []hint{{"R", "Reload", command{key: tcell.KeyRune, mnemonic: 'r'}}, {"C", "Save a Copy", command{key: tcell.KeyRune, mnemonic: 'c'}}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.prompt == "discard":
		return []hint{{"S", "Save", command{key: tcell.KeyRune, mnemonic: 's'}}, {"D", "Discard", command{key: tcell.KeyRune, mnemonic: 'd'}}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.prompt == "target":
		if a.results != nil {
			return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel scan")}
		}
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Select"), {key: "↑↓", label: "Move"}, {key: "PgUp/Dn", label: "Page"}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	case a.picker != nil:
		h := []hint{keyHint(tcell.KeyEnter, "Enter", "Open"), {key: "↑↓", label: "Select"}, keyHint(tcell.KeyEsc, "Esc", "Back")}
		switch a.prompt {
		case "open":
			return append(h, keyHint(tcell.KeyBackspace, "Bksp", "Parent"), keyHint(tcell.KeyTab, "Tab", "Browse path"), keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear"))
		case "recent":
			return append(h, keyHint(tcell.KeyDelete, "Del", "Remove"))
		default:
			return append(h, keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear"), hint{key: "PgUp/Dn", label: "Page"})
		}
	case a.prompt != "":
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Accept"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "←→", label: "Move"}, keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear")}
	case a.menu >= 0:
		if a.item >= len(menus[a.menu].commands) {
			if a.job != nil {
				return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "", label: "Stop the current job first"}}
			}
			return []hint{keyHint(tcell.KeyEnter, "Enter", "Switch"), {key: "↑↓", label: "Select"}, {key: "1–9", label: "Window"}, keyHint(tcell.KeyEsc, "Esc", "Cancel")}
		}
		reason := a.disabled(menus[a.menu].commands[a.item].id)
		if reason != "" {
			return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "↑↓", label: "Select"}, {key: "", label: reason}}
		}
		return []hint{{key: "←→", label: "Menu"}, {key: "↑↓", label: "Select"}, keyHint(tcell.KeyEnter, "Enter", "Choose"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "Alt+letter", label: "Open menu"}}
	case a.acceptingInput():
		return []hint{keyHint(tcell.KeyEnter, "Enter", "Send"), keyHint(tcell.KeyCtrlD, "Ctrl+D", "EOF"), commandHint("stop"), keyHint(tcell.KeyEsc, "Esc", "Editor"), {label: a.status}}
	case a.view == "User Screen":
		h := []hint{keyHint(tcell.KeyEsc, "Esc", "Editor"), {key: "↑↓", label: "Scroll"}}
		if a.job != nil && a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		return append(h, hint{key: "", label: a.status})
	case a.view == "Problems":
		count := 0
		for _, d := range a.windows {
			count += len(d.problems)
		}
		if count == 0 {
			return []hint{back}
		}
		h := []hint{back, keyHint(tcell.KeyEnter, "Enter", "Jump")}
		if a.lang.problemLimit > 0 {
			h = append(h, hint{key: "←→", label: "Scroll"})
		}
		if count > 1 {
			h = append(h, hint{key: "↑↓", label: "Select"})
		}
		if count > 8 {
			h = append(h, hint{key: "PgUp/Dn", label: "Page"})
		}
		return h
	case a.view == "Messages":
		if a.failedPath != "" && a.failedPath == a.current().path && a.job == nil {
			return []hint{back, commandHint("reload"), commandHint("copy"), commandHint("saveAs")}
		}
		return []hint{back, keyHint(tcell.KeyEnter, "Enter", "Go to error"), {key: "↑↓", label: "Select"}, {key: "←→", label: "Scroll text"}}
	case a.view == "Help":
		return []hint{back, {key: "↑↓", label: "Scroll"}, menuKey, keyHint(tcell.KeyCtrlP, "Ctrl+P", "Menu")}
	case a.lang.preview != nil:
		return []hint{back, commandHint("definition"), commandHint("hover"), menuKey}
	case a.paused != nil:
		run := commandHint("run")
		run.label = "Continue"
		return []hint{commandHint("stepIn"), commandHint("next"), run, commandHint("stop"), menuKey}
	case a.job != nil:
		stop := commandHint("stop")
		if reason := a.disabled("stop"); reason != "" {
			stop = hint{label: reason}
		}
		return []hint{stop, menuKey, commandHint("screen"), {key: "", label: "Source read only"}}
	default:
		h := []hint{commandHint("help"), menuKey}
		if a.current().currentProblem() >= 0 {
			details := commandHint("problemDetails")
			details.label = "Details" // Keep Build visible at 80 columns.
			h = append(h, details)
		}
		h = append(h, commandHint("run"), commandHint("save"), commandHint("open"), commandHint("build"))
		if len(a.windows) > 1 {
			h = append(h, commandHint("nextWindow"))
		}
		return append(h, commandHint("exit"), commandHint("target"), commandHint("find"), commandHint("break"))
	}
}

func (a *app) footer(w, y int) {
	a.fill(0, y, w, a.palette[menuText])
	x := 1
	items := a.hints()
	if a.topic == nil && (a.menu >= 0 || a.prompt != "" || a.draft != nil) {
		items = append(items, commandHint("help"))
	}
	for _, item := range items {
		n := uniseg.StringWidth(item.key)
		size := n + 1 + uniseg.StringWidth(item.label)
		if x+size > w && n != 0 {
			continue
		}
		a.hintControl(x, y, size, item)
		a.put(x, y, n, item.key, a.palette[mnemonicText].Bold(true))
		a.put(x+n+1, y, w-x-n-1, item.label, a.palette[menuText])
		x += size + 2
	}
}

func (a *app) helpRows(w int) []string {
	rows := []string{"F10 or Ctrl+P opens the menus. Alt + letter opens one directly.", "Use the underlined letter to choose an action.", "F1 explains a menu item or dialog. F1 again lists shortcuts."}
	// Keep Run and Stop on the first Help page even on short terminals.
	groups := slices.Clone(menus)
	run := slices.IndexFunc(groups, func(m menu) bool { return m.name == "Run" })
	if run > 0 {
		group := groups[run]
		copy(groups[1:run+1], groups[:run])
		groups[0] = group
	}
	for _, m := range groups {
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
	rows = append(rows, "", "Edit (Ctrl+P, Right): Ctrl+Option+Left/Right move by word.",
		"Add Shift to select. Words contain letters, digits and _.",
		"Tab inserts a tab or indents a selection.",
		"Shift+Tab removes a preceding tab or unindents lines.",
		"A selection ending at column 1 skips that line for block edits.",
		"Duplicate keeps breakpoints on the original. Undo once per edit.",
		"Matching Bracket checks under the cursor, then just before it.",
		"Reopen Closed restores positions, never discarded edits.",
		"Shift+arrows select text. Ctrl+C copies or stops an active job.",
		"Enter sends a line. Ctrl+D ends input. Alt+F5 shows output.",
		"Open accepts paths. Tab browses a folder. Backspace goes up.",
		"Quick Open matches letters in order across the module.",
		"Open Recent lists files and projects. Del removes a row.",
		"Drag a title to move or the lower right corner to size.",
		"Wheel or drag the scroll thumb. Esc cancels a move.",
		"Start tgo --no-mouse for terminal text selection.",
		"Size / Move uses arrows. Tab switches move and resize.",
		"Shift+arrows resize. Enter accepts. Esc cancels.",
		"Select Target chooses a command for every source window.",
		"Previous and Next Error wrap through Messages or Problems.",
		"Open either list to choose it. Failed builds choose Messages.",
		"Messages recalls errors. Enter jumps to the selected line.",
		"Run uses breakpoints in all open files built into the target.",
		"● Breakpoint   ▶ Execution line   ▶● Both",
		"Set a breakpoint on line 7 of the starter, then Run.", "Build and Run save your changes first.", "")
	notes := []string{
		"Bookmarks in editable source",
		fmt.Sprintf("%s jumps, %s sets, %s clears. Add a digit (0–9).",
			commandByID("jumpBookmark").shortcut(), commandByID("setBookmark").shortcut(),
			commandByID("clearBookmark").shortcut()),
		"Enter confirms a move or clear. Esc cancels.",
		"Alt+Left goes back after a jump. Alt+Right goes forward.",
		fmt.Sprintf("%s lists bookmarks by window, file and line.", commandByID("jumpBookmark").shortcut()),
		"Several bookmarks can share a line. Clear each by number.",
		"Marks follow edits and joins. Deleted lines lose marks.",
		"Save and Save As keep marks. Save a Copy leaves them here.",
		"Format keeps matched lines. Reload clears marks if text changes.",
		"Undo/Redo restore marks unless you cleared or reassigned them.",
		"Closing a window drops its marks. Leaving the workspace",
		"or exiting clears all marks.",
	}
	return append(rows, wrapDoc(strings.Join(notes, "\n"), overlayWidth(w)-4)...)
}

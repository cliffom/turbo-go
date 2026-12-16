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
	a.mnemonicAt(x, y, label, strings.IndexRune(strings.ToLower(label), letter), base, accent)
}

func (a *app) mnemonicAt(x, y int, label string, i int, base, accent tcell.Style) {
	a.put(x, y, widthOf(label), label, base)
	if i >= 0 {
		a.put(x+widthOf(label[:i]), y, 1, label[i:i+1], accent.Underline(true).Bold(true))
	}
}

type hint struct {
	key, label string
	binding    command
}

func (h hint) width() int {
	n := uniseg.StringWidth(h.label)
	if h.key != "" {
		n += uniseg.StringWidth(h.key) + 1
	}
	return n
}

const hintGap = 2

func hintWidth(gap int, items ...hint) int {
	n := (len(items) - 1) * gap
	for _, item := range items {
		n += item.width()
	}
	return n
}

func keyHint(key tcell.Key, name, label string) hint {
	return hint{name, label, command{key: key}}
}

func commandHint(id string) hint {
	c := commandByID(id)
	if id == "help" {
		c.label = "Help"
		return hint{"Ctrl+P, ?", c.label, c}
	}
	return hint{c.shortcut(), c.label, c}
}

// Never truncate a recovery sequence to a different command.
func recoveryHint(available int) string {
	route := commandByID("restart").menuKeys()
	for _, hint := range []string{"gopls offline • " + route + " Restart", "gopls offline " + route, "gopls! " + route} {
		if widthOf(hint) <= available {
			return hint
		}
	}
	return ""
}

// Shorten the action before dropping a binding in narrow or tiled windows.
func starterHint(available int) string {
	newProgram := commandByID("new")
	key := newProgram.shortcut()
	menu := keyName(tcell.KeyCtrlP) + " Menu"
	for _, text := range []string{key + " " + newProgram.label + "   " + menu, key + " New   " + menu, menu} {
		if widthOf(text) <= available {
			return text
		}
	}
	return ""
}

func (a *app) hints(available int) []hint {
	back := keyHint(tcell.KeyEsc, "Esc", "Back")
	menuKey := keyHint(tcell.KeyCtrlP, "Ctrl+P", "Menu")
	if a.topic != nil {
		h := []hint{back}
		if a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		if !a.topic.shortcuts {
			all := commandHint("help")
			all.key = "?"
			all.label = "Shortcuts"
			h = append(h, all)
		}
		return append(h, hint{key: "↑↓", label: "Scroll"}, hint{key: "PgUp/Dn", label: "Page"})
	}
	if f, ok := a.activeForm(); ok {
		return f.hints()
	}
	switch {
	case a.switching:
		return []hint{keyHint(tcell.KeyEsc, "Esc", "Cancel workspace change")}
	case a.menu < 0 && a.lang.popup.doc != "":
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
	case a.menu < 0 && len(a.lang.popup.items) > 0:
		return []hint{commandHint("help"), keyHint(tcell.KeyEnter, "Enter", "Accept"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "↑↓", label: "Select"}}
	case a.menu < 0 && a.lang.popup.message != "":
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
	case a.menu >= 0 && a.item == headingOnly:
		h := []hint{{label: menus[a.menu].name}}
		if a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		return append(h, keyHint(tcell.KeyEnter, "Enter", "Open"), commandHint("help"),
			keyHint(tcell.KeyEsc, "Esc", "Back"), hint{key: "←→", label: "Select"})
	case a.menu >= 0:
		w, _ := a.screen.Size()
		h := []hint{{label: a.menuEffect(w < 65)}}
		if a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		h = append(h, commandHint("help"))
		if a.menuReason(a.item) == "" {
			verb := "Choose"
			if a.item >= len(menus[a.menu].commands) {
				verb = "Switch"
			}
			h = append(h, keyHint(tcell.KeyEnter, "Enter", verb))
		}
		return append(h, keyHint(tcell.KeyEsc, "Esc", "Cancel"), hint{key: "↑↓", label: "Select"})
	case a.acceptingInput():
		send := keyHint(tcell.KeyEnter, "Enter", "Send")
		eof := keyHint(tcell.KeyCtrlD, "Ctrl+D", "EOF")
		stop := commandHint("stop")
		editor := keyHint(tcell.KeyEsc, "Esc", "Editor")
		status := hint{label: a.status}
		if a.status != "" && a.status != "Running" {
			if available < hintWidth(1, send, eof, stop, status) {
				return []hint{stop, status, send, eof, editor}
			}
			return []hint{send, eof, stop, status, editor}
		}
		return []hint{send, eof, stop, editor, status}
	case a.view == "User Screen":
		h := []hint{keyHint(tcell.KeyEsc, "Esc", "Editor"), {key: "↑↓", label: "Scroll"}}
		if a.job != nil && a.disabled("stop") == "" {
			h = append(h, commandHint("stop"))
		}
		return append(h, hint{key: "", label: a.status})
	case a.view == "Live Problems":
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
		return []hint{back, {key: "↑↓", label: "Scroll"}, menuKey}
	case a.lang.preview != nil:
		return []hint{back, commandHint("definition"), commandHint("hover"), menuKey}
	case a.paused != nil:
		run := commandHint("run")
		run.label = "Continue"
		step, next, stop := commandHint("stepIn"), commandHint("next"), commandHint("stop")
		if available < hintWidth(1, step, next, run, stop, menuKey) {
			step.label = "In"
			next.label = "Over"
			run.label = "Cont"
			return []hint{step, next, run, stop, menuKey}
		}
		return []hint{step, next, run, stop, menuKey}
	case a.job != nil:
		stop := commandHint("stop")
		if reason := a.disabled("stop"); reason != "" {
			stop = hint{label: reason}
		}
		return []hint{stop, menuKey, commandHint("screen"), {key: "", label: "Source read only"}}
	default:
		h := []hint{menuKey}
		if a.current().currentProblem() >= 0 {
			details := commandHint("problemDetails")
			details.label = "Details" // Keep Build visible at 80 columns.
			h = append(h, details)
		}
		if a.discovery != nil {
			h = append(h, commandHint("stop"))
		}
		h = append(h, commandHint("run"), commandHint("build"))
		if len(a.windows) > 1 {
			h = append(h, commandHint("nextWindow"))
		}
		h = append(h, commandHint("help"), commandHint("save"), commandHint("open"))
		return append(h, commandHint("exit"), commandHint("target"), commandHint("find"), commandHint("break"))
	}
}

func (a *app) footer(w, y int) {
	a.fill(0, y, w, a.palette[menuText])
	if a.localNav && a.topic == nil {
		x := 0
		for _, d := range a.destinations() {
			label := d.label
			if w < 60 {
				label = label[:min(4, len(label))]
			}
			a.mnemonicAt(x, y, label, d.underline, a.palette[menuText], a.palette[mnemonicText])
			a.control(x, y, len(label), func() { a.key(tcell.NewEventKey(tcell.KeyRune, d.key, 0)) })
			x += len(label) + 1
		}
		a.put(x, y, w-x, "? Help Esc", a.palette[menuText])
		return
	}
	if a.prefixFooter(w, y) {
		return
	}
	x, gap := 1, hintGap
	if a.menu >= 0 || a.paused != nil {
		x = 0
	}
	if a.menu >= 0 && w < 65 {
		gap = 1
	}
	limit := w
	// Modal forms own their entire footer. Reserve the target before registering
	// any desktop controls, so hidden hints cannot receive pointer events.
	if w >= 65 && a.prompt == "" && a.topic == nil && !a.lang.popup.visible() {
		space := max(12, min(30, w-61))
		if a.paused != nil && a.menu < 0 {
			space = max(12, w-68)
		}
		label := a.targetStatus(space)
		limit = w - 1 - uniseg.StringWidth(label)
		a.put(limit, y, w-limit, "│"+label, a.palette[menuText])
	}
	items := a.hints(limit - x)
	if a.menu >= 0 {
		for i := range items {
			if items[i].binding.id == "help" {
				items[i].key = "?"
			}
		}
	}
	if a.topic == nil && (a.prompt != "" || a.draft != nil) {
		items = slices.Insert(items, min(4, len(items)), commandHint("help"))
	}
	if w <= 90 && (a.paused == nil || w < 80) {
		gap = 1
	}
	for _, item := range items {
		size := item.width()
		if x+size > limit {
			continue
		}
		a.hintControl(x, y, size, item)
		if n := uniseg.StringWidth(item.key); n > 0 {
			a.put(x, y, n, item.key, a.palette[mnemonicText].Bold(true))
			x += n + 1
		}
		a.put(x, y, limit-x, item.label, a.palette[menuText])
		x += uniseg.StringWidth(item.label) + gap

	}
}

var helpIntro = []string{
	"F10 or Ctrl+P focuses the menu bar.",
	"Use a heading letter, then choose an action.",
	"F1 explains a menu item or dialog. F1 again lists shortcuts.",
	"In dialogs, [■] works like Esc. Release outside a button to cancel the click.",
}

func (a *app) helpRows(w int) []string {
	compact := w < 60
	intro := helpIntro
	if compact {
		// At 40×14 the first page has eight 32-cell rows. Leave two for Run and Stop.
		intro = []string{
			"F10 or Ctrl+P for the menu bar.",
			"Type the two underlined letters.",
			"F, N opens New Program.",
			"F1 explains an item or dialog.",
			"F1 again lists shortcuts.",
			"In dialogs, [■] works like Esc.",
		}
	}
	return slices.Concat(intro, a.shortcutCatalog(w, compact))
}

func (a *app) shortcutCatalog(w int, compact bool) []string {
	var rows []string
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
			if compact {
				key := a.menuShortcut(c)
				if key == "" {
					// A menu-only route must not regain a suppressed shortcut.
					rows = append(rows, fmt.Sprintf("%-18s %s", a.label(c), c.menuKeys()))
					continue
				}
				rows = append(rows, fmt.Sprintf("%-18s %s", a.label(c), key))
				if seq := c.sequence(); seq != "" && seq != key {
					rows = append(rows, "    "+seq)
				}
				if c.id == "findNext" {
					rows = append(rows, "    "+c.sequence())
				}
			} else {
				group := ""
				if i == 0 {
					group = fmt.Sprintf("Alt+%c  %s", m.name[0], m.name)
				}
				label := fmt.Sprintf("%-16s %s", group, a.label(c))
				keys := a.shortcutList(c, "  /  ")
				// Shrink the gap before moving the complete binding list below the label.
				column := min(38, overlayWidth(w)-4-widthOf(keys))
				if widthOf(label) >= column {
					rows = append(rows, label)
					label = ""
				}
				rows = append(rows, fmt.Sprintf("%-*s%s", column, label, keys))
			}
		}
	}
	rows = append(rows, "", "Ctrl+Q and Ctrl+K wait for a second key. F1 lists commands.",
		"Release Ctrl for Q to exit. Repeat the prefix or use Esc to cancel.",
		"Ctrl+K, I or Ctrl+K, Tab indents once.",
		"During program input use File > Exit.", "Edit (Ctrl+P, E): Ctrl+Option+Left/Right move by word.",
		"Add Shift to select. Words contain letters, digits and _.",
		"Tab inserts a tab or indents a selection.",
		"Shift+Tab removes a preceding tab or unindents lines.",
		"A selection ending at column 1 skips that line for block edits.",
		"Duplicate keeps breakpoints on the original. Undo once per edit.",
		"Matching Bracket checks under the cursor, then just before it.",
		"Reopen Closed restores positions, never discarded edits.",
		"Shift+arrows select text. Ctrl+C copies or stops an active job.",
		"Enter sends a line. Ctrl+D ends input. Alt+F5 shows output.",
		"Open: F4 browses a typed folder. Tab moves focus. Bksp goes up.",
		"Quick Open matches letters in order across the module.",
		"Open Recent lists files and projects. Del removes a row.",
		"Drag a title to move or the lower right corner to size.",
		"Wheel or drag the scroll thumb. Esc cancels a move.",
		"Start tgo --no-mouse for terminal text selection.",
		"Size / Move uses arrows. Tab switches move and resize.",
		"Shift+arrows resize. Enter accepts. Esc cancels.",
		"Select Target chooses a command for every source window.",
		"Previous and Next Error wrap through Messages or Live Problems.",
		"Open either list to choose it. Failed builds choose Messages.",
		"Messages recalls errors. Enter jumps to the selected line.",
		commandByID("restart").menuKeys()+" Restart gopls",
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

package ide

import (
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
	if a.indexActive() {
		return []hint{back, keyHint(tcell.KeyEnter, "Enter", "Jump"), {key: "↑↓", label: "Section"}}
	}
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
		if a.topic.shortcuts {
			h = append(h, keyHint(tcell.KeyTab, "Tab", "Index"))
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
		h := []hint{{label: a.activeMenu().name}}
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
		m := a.activeMenu()
		if a.menuParent != nil {
			h = append(h, back)
		}
		if a.menuReason(m, a.item) == "" {
			verb := "Switch"
			if a.item < len(m.commands) {
				c := m.commands[a.item]
				verb = "Choose"
				if c.child != nil {
					verb = "Open"
				}
				if seq := c.sequence(); seq != "" && seq != c.shortcut() && (c.id != "exit" || !a.acceptingInput()) {
					h = append(h, hint{key: seq, binding: c})
				}
			}
			h = append(h, keyHint(tcell.KeyEnter, "Enter", verb))
		}
		if a.menuParent == nil {
			h = append(h, keyHint(tcell.KeyEsc, "Esc", "Cancel"))
		}
		return append(h, hint{key: "↑↓", label: "Select"})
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
		return []hint{back, keyHint(tcell.KeyTab, "Tab", "Index"), {key: "↑↓", label: "Scroll"}, menuKey}
	case a.lang.preview != nil:
		return []hint{back, commandHint("find"), menuKey, commandHint("definition"), commandHint("hover")}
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
		screen := commandHint("screen")
		if available < hintWidth(1, stop, menuKey, screen) {
			screen.label = "Output"
		}
		h := []hint{stop, menuKey, screen}
		if a.disabled("find") == "" {
			h = append(h, commandHint("find"))
		}
		return append(h, hint{label: "Source read only"})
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
		destinations := a.destinations()
		stop := a.disabled("stop") == ""
		// Keep Help, Esc and Stop clickable even in a 40-column Find.
		initials := stop && len(destinations)*5+22 > w
		for _, d := range destinations {
			label := d.label
			if initials {
				label = strings.ToUpper(string(d.key))
				d.underline = 0
			} else if w < 60 {
				label = label[:min(4, len(label))]
			}
			a.mnemonicAt(x, y, label, d.underline, a.palette[menuText], a.palette[mnemonicText])
			a.actionControl(x, y, len(label), "destination:"+d.label, func() { a.key(tcell.NewEventKey(tcell.KeyRune, d.key, 0)) }, nil)
			x += len(label) + 1
		}
		a.put(x, y, w-x, "? Help Esc", a.palette[menuText])
		a.hintControl(x, y, 6, commandHint("help"))
		a.hintControl(x+7, y, 3, keyHint(tcell.KeyEsc, "Esc", "Cancel"))
		if stop {
			a.put(w-11, y, 11, "Ctrl+C Stop", a.palette[menuText])
			a.hintControl(w-11, y, 11, commandHint("stop"))
		}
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
	if a.job != nil && a.disabled("stop") == "" && !slices.ContainsFunc(items, func(h hint) bool { return h.binding.id == "stop" }) {
		items = slices.Insert(items, 0, commandHint("stop"))
	}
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

package ide

import (
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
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
	n := displayCells(h.label)
	if h.key != "" {
		n += displayCells(h.key)
		if h.label != "" {
			n++
		}
	}
	return n
}

const hintGap = 2
const breakpointSet = "Breakpoint set"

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

func menuHint() hint {
	return keyHint(tcell.KeyCtrlP, keyName(tcell.KeyCtrlP), "Menu")
}

func commandHint(id commandID) hint {
	c := commandByID(id)
	if id == cmdHelp {
		c.label = "Help"
		return hint{"Ctrl+P, ?", c.label, c}
	}
	return hint{c.shortcut(), c.label, c}
}

// Never truncate a recovery sequence to a different command.
func recoveryHint(available int) string {
	route := commandByID(cmdRestart).menuKeys()
	for _, hint := range []string{"gopls offline • " + route + " Restart", "gopls offline " + route, "gopls! " + route} {
		if widthOf(hint) <= available {
			return hint
		}
	}
	return ""
}

// Shorten the action before dropping a binding in narrow or tiled windows.
func scratchHint(available int) string {
	newFile := commandByID(cmdNewFile)
	key := newFile.shortcut()
	menu := keyName(tcell.KeyCtrlP) + " Menu"
	open := commandByID(cmdOpen)
	actions := key + " " + newFile.label + "   " + menu
	for _, text := range []string{open.shortcut() + " " + open.label + "   " + actions, actions, key + " New   " + menu, menu} {
		if widthOf(text) <= available {
			return text
		}
	}
	return ""
}

func (a *app) hints(available int) []hint {
	back := keyHint(tcell.KeyEsc, "Esc", "Back")
	menuKey := menuHint()
	lookup := hint{"/", "Search", command{key: tcell.KeyRune, mnemonic: '/'}}
	if a.topic != nil && a.topic.lookup != nil {
		return []hint{back, {key: "↑↓", label: "Match"}, keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear"), {key: "PgUp/Dn", label: "More"}}
	}
	if a.indexActive() {
		return []hint{back, keyHint(tcell.KeyEnter, "Enter", "Jump"), {key: "↑↓", label: "Section"}}
	}
	if a.topic != nil {
		h := []hint{back}
		if a.disabled(cmdStop) == "" {
			h = append(h, commandHint(cmdStop))
		}
		if !a.topic.shortcuts {
			all := commandHint(cmdHelp)
			all.key = "?"
			all.label = "Shortcuts"
			h = append(h, all)
		}
		if a.topic.shortcuts {
			h = append(h, lookup, keyHint(tcell.KeyTab, "Tab", "Index"))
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
		return []hint{commandHint(cmdHelp), keyHint(tcell.KeyEnter, "Enter", "Accept"), keyHint(tcell.KeyEsc, "Esc", "Cancel"), {key: "↑↓", label: "Select"}}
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
	case a.menu >= 0 && a.item == headingOnly && a.liveProgram():
		return []hint{{key: "U", label: "Editor", binding: commandByID(cmdScreen)}, commandHint(cmdStop),
			{label: a.activeMenu().name}, commandHint(cmdHelp), back}
	case a.menu >= 0 && a.item == headingOnly:
		h := []hint{{label: a.activeMenu().name}}
		if a.disabled(cmdStop) == "" {
			h = append(h, commandHint(cmdStop))
		}
		return append(h, keyHint(tcell.KeyEnter, "Enter", "Open"), commandHint(cmdHelp),
			keyHint(tcell.KeyEsc, "Esc", "Back"), hint{key: "←→", label: "Select"})
	case a.menu >= 0:
		w, _ := a.screen.Size()
		h := []hint{{label: a.menuEffect(w < 65)}}
		if a.disabled(cmdStop) == "" {
			h = append(h, commandHint(cmdStop))
		}
		h = append(h, commandHint(cmdHelp))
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
				if seq := c.sequence(); seq != "" && seq != c.shortcut() && (c.id != cmdExit || !a.acceptingInput()) {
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
		stop := commandHint(cmdStop)
		editor := keyHint(tcell.KeyEsc, "Esc", "Editor")
		status := hint{label: a.status}
		if a.status != "" && a.status != "Running" {
			if available < hintWidth(1, send, eof, stop, status) {
				return []hint{stop, status, send, eof, editor}
			}
			return []hint{send, eof, stop, status, editor}
		}
		return []hint{send, eof, stop, editor, status}
	case a.view == viewUserScreen:
		h := []hint{keyHint(tcell.KeyEsc, "Esc", "Editor"), {key: "↑↓", label: "Scroll"}}
		if a.job != nil && a.disabled(cmdStop) == "" {
			h = append(h, commandHint(cmdStop))
		}
		return append(h, hint{key: "", label: a.status})
	case a.diagnosticList():
		if a.view == viewMessages && a.failedPath != "" && a.failedPath == a.current().path && a.job == nil {
			return []hint{back, commandHint(cmdReload), commandHint(cmdCopy), commandHint(cmdSaveAs)}
		}
		return a.diagnosticHints(back)
	case a.view == viewHelp:
		return []hint{back, lookup, keyHint(tcell.KeyTab, "Tab", "Index"), {key: "↑↓", label: "Scroll"}, menuKey}
	case a.lang.preview != nil:
		return []hint{back, commandHint(cmdFind), menuKey, commandHint(cmdDefinition), commandHint(cmdHover)}
	}
	return nil
}

// Normally reserve seven cells each for the workspace and target.
const (
	minSourceName   = 7
	minSourceStatus = minSourceName*2 + 1
)

func (a *app) sourceHints(w int, target string) ([]hint, int) {
	full := func(items ...hint) bool {
		return hintWidth(hintGap, items...)+hintGap+minSourceStatus <= w
	}
	if a.paused != nil {
		step, next := commandHint(cmdStepIn), commandHint(cmdNext)
		run, stop := commandHint(cmdRun), commandHint(cmdStop)
		run.label = "Continue"
		if a.paused.MissingThread {
			return []hint{run, stop}, 1
		}
		watch := commandHint(cmdWatch)
		watch.key = watch.binding.menuKeys()
		if full(step, next, run, stop, watch) && a.disabled(cmdWatch) == "" {
			return []hint{step, next, run, stop, watch}, hintGap
		}
		if full(step, next, run, stop) {
			return []hint{step, next, run, stop}, hintGap
		}
		step.label, next.label, run.label = "In", "Over", "Cont"
		return []hint{step, next, run, stop}, 1
	}
	menu := menuHint()
	if a.job != nil {
		stop := commandHint(cmdStop)
		if reason := a.disabled(cmdStop); reason != "" {
			stop = hint{label: reason}
		}
		// A step can block on a read without producing any output.
		if a.acceptingInputIn(viewUserScreen) {
			screen := commandHint(cmdScreen)
			if full(menu, stop, screen) {
				return []hint{menu, stop, screen}, hintGap
			}
		}
		if full(menu, stop) {
			return []hint{menu, stop}, hintGap
		}
		return []hint{menu, stop}, 1
	}

	palette := commandHint(cmdPalette)
	palette.label = "Commands"
	items := []hint{menu, palette, commandHint(cmdRun)}
	runIndex := len(items) - 1
	debugIndex := len(items)
	for _, d := range a.windows {
		if d.HasBreakpoints() {
			debugHint := commandHint(cmdDebug)
			debugHint.key = debugHint.binding.menuKeys()
			items = append(items, debugHint)
			break
		}
	}
	if a.discovery != nil {
		items = append(items, commandHint(cmdStop))
	}
	if a.current().currentProblem() >= 0 {
		details := commandHint(cmdProblemDetails)
		details.label = "Details"
		items = append(items, details)
	}
	if len(items) > debugIndex && items[debugIndex].binding.id == cmdDebug && hintWidth(1, items[runIndex:]...) > w {
		// Preserve Stop and Details at compact widths.
		items = slices.Delete(items, debugIndex, debugIndex+1)
	}
	// Give the names priority over the optional Menu and Commands labels.
	names := displayCells(a.workspaceName) + 1 + displayCells(target)
	if hintWidth(hintGap, items...)+hintGap+max(minSourceStatus, names) <= w {
		return items, hintGap
	}
	items[0].label, items[1].label = "", ""
	// Keep Run, Stop and Details intact if a scan or diagnostic needs the space.
	if hintWidth(1, items...)+1+minSourceStatus > w {
		items = slices.Delete(items, 1, 2)
		if hintWidth(1, items...) > w {
			items = items[1:]
		}
	}
	return items, 1
}

func (a *app) sourceStatus(space int, label string) string {
	name := a.workspaceName
	nameWidth := displayCells(name)
	available := space - 1 // separator
	if nameWidth+displayCells(label) <= available {
		return name + "│" + label
	}
	if space < minSourceStatus {
		if a.job == nil && (nameWidth <= space || space >= minSourceName) {
			return middleName(name, space)
		}
		return ""
	}
	// Keep the unselected state readable even at 40 columns.
	if a.target.Dir == "" && label == noTarget {
		return middleName(name, available-displayCells(label)) + "│" + label
	}
	// Split the available cells, giving either side any unused room.
	target := a.fitTarget(label, available-min(available/2, nameWidth))
	// Keep the workspace stable when switching between compact targets.
	room := available - max(minSourceName, displayCells(target))
	return middleName(name, room) + "│" + target
}

func (a *app) footer(w, y int) {
	a.fill(0, y, w, a.palette[menuText])
	if a.localNav && a.topic == nil {
		x := 0
		destinations := a.destinations()
		stop := a.disabled(cmdStop) == ""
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
		a.hintControl(x, y, 6, commandHint(cmdHelp))
		a.hintControl(x+7, y, 3, keyHint(tcell.KeyEsc, "Esc", "Cancel"))
		if stop {
			a.put(w-11, y, 11, "Ctrl+C Stop", a.palette[menuText])
			a.hintControl(w-11, y, 11, commandHint(cmdStop))
		}
		return
	}
	if a.prefixFooter(w, y) {
		return
	}
	if a.sourceFocused() && a.draft == nil && !a.lang.popup.visible() && a.lang.preview == nil {
		label := a.targetText()
		items, gap := a.sourceHints(w, label)
		x := gap - 1
		status := a.sourceStatus(w-x-hintWidth(gap, items...)-1, label)
		a.drawFooterRow(w, y, x, gap, items, status)
		return
	}
	x, gap := 1, hintGap
	if a.menu >= 0 || a.paused != nil {
		x = 0
	}
	if a.menu >= 0 && w < 65 {
		gap = 1
	}
	status := ""
	// Modal forms own their entire footer. Reserve the target before registering
	// any desktop controls, so hidden hints cannot receive pointer events.
	if w >= 65 && a.prompt == "" && a.topic == nil && !a.lang.popup.visible() {
		space := max(12, min(30, w-61))
		status = "│" + a.targetStatus(space)
	}
	items := a.hints(w - displayCells(status) - x)
	if a.job != nil && a.disabled(cmdStop) == "" && !slices.ContainsFunc(items, func(h hint) bool { return h.binding.id == cmdStop }) {
		items = slices.Insert(items, 0, commandHint(cmdStop))
	}
	if a.menu >= 0 {
		for i := range items {
			if items[i].binding.id == cmdHelp {
				items[i].key = "?"
			}
		}
	}
	if a.topic == nil && (a.prompt != "" || a.draft != nil) {
		items = slices.Insert(items, min(4, len(items)), commandHint(cmdHelp))
	}
	if w <= 90 && (a.paused == nil || w < 80) {
		gap = 1
	}
	a.drawFooterRow(w, y, x, gap, items, status)
}

func (a *app) drawFooterRow(w, y, inset, gap int, items []hint, status string) {
	limit := w - displayCells(status)
	x, end := inset, 0
	for _, item := range items {
		size := item.width()
		if x+size > limit {
			continue
		}
		a.hintControl(x, y, size, item)
		left := x
		if n := displayCells(item.key); n > 0 {
			a.put(x, y, n, item.key, a.palette[mnemonicText].Bold(true))
			left += n + 1
		}
		if item.label != "" {
			a.put(left, y, x+size-left, item.label, a.palette[menuText])
		}
		end = x + size
		x = end + gap
	}
	// Match the left inset only when a space still separates the last hint
	// from the status. Never shorten a name or displace a shortcut for padding.
	if status != "" {
		if end+inset < limit {
			limit -= inset
		}
		a.put(limit, y, w-limit, status, a.palette[menuText])
	}
}

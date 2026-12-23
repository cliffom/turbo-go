package ide

import (
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

// A focused heading has no selected row until its dropdown opens.
const headingOnly = -1

func (a *app) focusMenu(index, item int) {
	a.menuOrigin = false
	a.menu, a.menuOwner = index, a.inputOwner()
	a.menuParent = nil
	a.menuPosition = menuPosition{item: item}
	a.mouse.cancelAction()
}

func (a *app) closeMenus() {
	a.menu = -1
	a.menuParent = nil
	a.menuOwner = inputOwner{}
}

func (a *app) activeMenu() *menu {
	m := &menus[a.menu]
	if a.menuParent != nil {
		return m.commands[a.menuParent.item].child
	}
	return m
}

func (a *app) openChild() bool {
	if a.item == headingOnly || a.menuParent != nil {
		return false
	}
	rows := menus[a.menu].commands
	if a.item >= len(rows) || rows[a.item].child == nil {
		return false
	}
	parent := a.menuPosition
	a.menuParent = &parent
	a.menuPosition = menuPosition{}
	return true
}

func (a *app) activateMenuItem(when time.Time) {
	rows := a.activeMenu().commands
	if a.item >= len(rows) {
		a.chooseWindow(a.item - len(rows))
	} else if rows[a.item].id == cmdClipCopy && !when.After(a.discoveryEnded) {
		return // Copy was unavailable when the gesture began.
	} else if !a.openChild() {
		a.execute(rows[a.item].id)
	}
}

func (a *app) openHeading(letter rune) bool {
	for i, m := range menus {
		if m.mnemonic() == letter {
			a.focusMenu(i, 0)
			return true
		}
	}
	return false
}

func (a *app) menuKey(k *tcell.EventKey) {
	if id := a.shortcut(k); id != "" {
		a.execute(id)
		return
	}
	if k.Modifiers()&^tcell.ModShift != 0 {
		return
	}
	if a.menuParent != nil && (k.Key() == tcell.KeyEsc || k.Key() == tcell.KeyLeft) {
		a.menuPosition, a.menuParent = *a.menuParent, nil
		return
	}
	bar := a.item == headingOnly
	switch k.Key() {
	case tcell.KeyEsc:
		if bar {
			a.closeMenus()
		} else {
			a.focusMenu(a.menu, headingOnly)
		}
	case tcell.KeyRight, tcell.KeyLeft:
		if a.menuParent != nil || k.Key() == tcell.KeyRight && a.openChild() {
			return
		}
		dir := 1
		if k.Key() == tcell.KeyLeft {
			dir = -1
		}
		item := 0
		if bar {
			item = headingOnly
		}
		a.focusMenu((a.menu+dir+len(menus))%len(menus), item)
	case tcell.KeyHome:
		if bar {
			a.focusMenu(0, headingOnly)
		} else {
			a.selectMenuItem(0)
		}
	case tcell.KeyEnd:
		if bar {
			a.focusMenu(len(menus)-1, headingOnly)
		} else {
			a.selectMenuItem(a.menuSize() - 1)
		}
	case tcell.KeyDown:
		a.selectMenuItem((a.item + 1) % a.menuSize())
	case tcell.KeyUp:
		a.selectMenuItem((max(0, a.item) + a.menuSize() - 1) % a.menuSize())
	case tcell.KeyEnter:
		if bar {
			a.selectMenuItem(0)
		} else {
			a.activateMenuItem(k.When())
		}
	case tcell.KeyRune:
		r := unicode.ToLower(k.Rune())
		if bar {
			if a.liveProgram() && r == commandByID(cmdScreen).mnemonic {
				a.execute(cmdScreen)
				return
			}
			a.openHeading(r)
			return
		}
		m := a.activeMenu()
		if a.menuParent == nil && m.name == "Window" && r >= '1' && r <= '9' {
			a.chooseWindow(int(r - '1'))
			return
		}
		for i, c := range m.commands {
			if c.mnemonic == r {
				a.selectMenuItem(i)
				a.activateMenuItem(k.When())
				return
			}
		}
	}
}

func (a *app) hiddenModal() bool {
	if a.prompt == "" && a.topic == nil && a.menu < 0 && !a.diagnosticList() {
		return false
	}
	w, h := a.screen.Size()
	return w < 40 || h < 14
}

// Input goes to exactly one owner, from the top modal layer down. Paste
// contents never reach mnemonic or shortcut dispatch.
func (a *app) key(k *tcell.EventKey) {
	a.validateInput()
	key := k.Key()
	stop := key == tcell.KeyCtrlC && (a.job != nil || a.discovery != nil)
	// A queued Stop must never become Copy, even on the same clock tick.
	if (!stop || a.job != nil && a.job.program != nil) && (!k.When().After(a.inputInvalidated) || key == tcell.KeyCtrlC && !k.When().After(a.discoveryEnded)) {
		return
	}
	a.lang.restarted = false
	if a.prefix.notice != "" {
		a.prefix = pendingPrefix{}
	}
	a.mouse.cancelAction()
	a.mouse.thumbOffset = 0
	if a.clip.reading != nil {
		if a.queueAfterPaste(k) {
			a.clip.follow = append(a.clip.follow, k)
			return
		}
		a.interruptPaste()
	}
	if a.switching {
		if key == tcell.KeyCtrlC || key == tcell.KeyEsc {
			a.switchCanceled = true
			a.cancelStartup()
		}
		return
	}
	if a.mouse.drag != nil {
		a.cancelDrag()
		if key == tcell.KeyEsc {
			return
		}
	}
	if a.pasting {
		if a.limit > 0 && a.paste.Len() > a.limit {
			return
		}
		if a.liveProgram() && a.prompt == "" && a.menu < 0 {
			a.pasteProgramKey(k)
			return
		}
		switch key {
		case tcell.KeyRune:
			a.paste.WriteRune(k.Rune())
		case tcell.KeyEnter, tcell.KeyCtrlJ, tcell.KeyTab:
			switch {
			case a.prompt == promptGoToLine || a.prompt == promptArguments:
				// Keep numbers and arguments separate when the field strips control characters.
				a.paste.WriteByte(' ')
			case key == tcell.KeyTab:
				a.paste.WriteByte('\t')
			default:
				a.paste.WriteByte('\n')
			}
		}
		return
	}
	// Never activate a hidden control while the resize warning owns the screen.
	if a.hiddenModal() && !stop && key != tcell.KeyEsc {
		if key == tcell.KeyCtrlP && a.menu >= 0 && a.prompt == "" && a.topic == nil {
			a.closeMenus()
		}
		return
	}
	if a.terminalKey(k) {
		return
	}
	if a.repeatKey(k) {
		return
	}
	if k.Modifiers()&(tcell.ModAlt|tcell.ModMeta) != 0 || key >= tcell.KeyF1 && key <= tcell.KeyF64 {
		if a.topic != nil {
			return // Help owns this key. Leave the suspended second stroke alone.
		}
		if a.prefix.first != 0 {
			a.showPrefixNotice("Unknown command")
		}
		a.localNav = false
		return
	}
	if stop {
		a.topic = nil
		a.localNav = false
		a.execute(cmdStop)
		return
	}
	if a.browse != nil && a.interruptNavigation() && key == tcell.KeyEsc {
		return // Keep the browser selection when cancelling a pending file load.
	}
	if a.contextKey(k) {
		return
	}
	if a.interruptNavigation() && key == tcell.KeyEsc && a.sourceFocused() {
		// Cancel only the file load. A second Esc may leave the preview.
		return
	}
	if a.draft != nil {
		a.adjustKey(k)
		return
	}
	if a.prompt != "" {
		a.dialogKey(k)
		return
	}
	if a.menu < 0 && a.prefixKey(k) {
		return
	}
	if a.recalling() && a.menu < 0 && key == tcell.KeyTab && a.recall.Other != nil {
		a.recall.Final, a.recall.Other = a.recall.Other, a.recall.Final
		a.scroll = 0
		return
	}
	if key == tcell.KeyCtrlP {
		if a.menu >= 0 {
			a.closeMenus()
		} else {
			if a.identifiers.doc != nil && !a.lang.popup.visible() {
				a.dismissLanguage()
			}
			a.focusMenu(0, headingOnly)
			a.menuOrigin = true
			// Keep completed suggestions and documentation for ?, but never
			// leave a refresh indicator waiting for a cancelled reply.
			if a.lang.query.ID != 0 {
				a.lang.query = lsp.Request{}
				a.lang.popup.message = ""
			}
		}
		return
	}
	if a.menu >= 0 {
		a.menuOrigin = false
		a.dismissLanguage()
		a.menuKey(k)
		return
	}
	popup := a.lang.popup.visible()
	if a.languageKey(k) || popup && a.paused != nil && key == tcell.KeyRune {
		return
	}
	if a.view == viewHelp {
		if !a.index.open && lookupKey(k) {
			a.topic = &contextHelp{lookup: &commandLookup{}}
			return
		}
		w, _ := a.screen.Size()
		if a.index.handle(key, &a.scroll, a.helpRows(max(w, 40))) {
			return
		}
	}
	if id := a.shortcut(k); id != "" {
		if (id == cmdIndent || id == cmdUnindent) && !a.editable() {
			return
		}
		a.execute(id)
		return
	}
	if a.acceptingInput() && a.programKey(k) {
		return
	}
	if a.view != "" {
		if a.diagnosticKey(k) {
			return
		}
		a.viewKey(key)
		return
	}
	if a.autoIdentifiers && a.editable() && a.lang.inbox != nil && goSource(a.current()) && completionEdit(a.current(), k) {
		a.editIdentifier(k)
		return
	}
	a.editorKey(k)
}

func (a *app) closeView() {
	if a.view == viewHelp {
		a.view, a.scroll = a.priorView, a.priorScroll
		return
	}
	a.view = ""
}

func (a *app) viewKey(key tcell.Key) {
	if a.view == viewProblems {
		a.problemKey(key)
		return
	}
	switch key {
	case tcell.KeyEsc:
		a.closeView()
	case tcell.KeyEnter:
		if a.view == viewMessages {
			a.gotoMessage()
		} else {
			a.closeView()
		}
	case tcell.KeyLeft, tcell.KeyRight:
		if a.view == viewMessages {
			if key == tcell.KeyLeft {
				a.messageOffset = max(0, a.messageOffset-8)
			} else {
				a.messageOffset = min(max(0, len([]rune(a.items[a.selected]))-8), a.messageOffset+8)
			}
		}
	case tcell.KeyDown, tcell.KeyUp, tcell.KeyPgDn, tcell.KeyPgUp:
		a.messageOffset = 0
		delta := 1
		if key == tcell.KeyPgDn || key == tcell.KeyPgUp {
			delta = 8
		}
		if key == tcell.KeyUp || key == tcell.KeyPgUp {
			delta = -delta
		}
		if a.view == viewMessages {
			a.selected = max(0, min(a.selected+delta, len(a.items)-1))
		} else {
			if a.view == viewUserScreen {
				delta = -delta
			}
			a.scroll = max(0, a.scroll+delta)
		}
	}
}

func (a *app) editorKey(k *tcell.EventKey) {
	key := k.Key()
	if key == tcell.KeyEsc && a.inspectingCaller() {
		a.chooseFrame(0)
		return
	}
	// Don't scroll the launch window underneath an unavailable frame.
	if a.paused != nil && a.source == nil {
		return
	}
	b := a.active()
	if a.job == nil {
		a.status = ""
	}
	anchor := b.Anchor()
	switch key {
	case tcell.KeyEsc:
		if a.lang.preview != nil {
			a.retrace(false)
			return
		}
		b.Move(b.Row(), b.Col())
		return
	case tcell.KeyUp:
		b.Move(b.Row()-1, b.Col())
	case tcell.KeyDown:
		b.Move(b.Row()+1, b.Col())
	case tcell.KeyPgUp:
		b.Move(b.Row()-a.pageSize(), b.Col())
	case tcell.KeyPgDn:
		b.Move(b.Row()+a.pageSize(), b.Col())
	case tcell.KeyRight:
		b.Horizontal(1)
	case tcell.KeyLeft:
		b.Horizontal(-1)
	case tcell.KeyHome:
		b.Move(b.Row(), 0)
	case tcell.KeyEnd:
		b.Move(b.Row(), b.Length())
	default:
		if !a.editable() {
			return
		}
		switch key {
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			b.Erase(true)
		case tcell.KeyDelete:
			b.Erase(false)
		case tcell.KeyEnter:
			if goSource(b) {
				b.Newline()
			} else {
				b.PlainNewline()
			}
		case tcell.KeyTab, tcell.KeyBacktab:
			// Queued clipboard edits replay here without dispatching commands.
			b.Indent(key == tcell.KeyBacktab)
		case tcell.KeyRune:
			if k.Modifiers()&(tcell.ModCtrl|tcell.ModAlt) == 0 {
				if goSource(b) {
					b.TypeRune(k.Rune())
				} else {
					b.Insert(string(k.Rune()))
				}
				if k.Rune() == '.' {
					a.askLanguage(lsp.Completion, true)
				}
			}
		}
		return
	}
	if a.editable() && k.Modifiers()&tcell.ModShift != 0 {
		b.SelectFrom(anchor)
	}
}

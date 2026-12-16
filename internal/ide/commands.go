package ide

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
)

// The menus are the command catalog. Keys, help text and status hints all
// resolve through these bindings. A mnemonic is an ASCII letter in the label.
type command struct {
	id, label string
	mnemonic  rune
	key       tcell.Key
	mod       tcell.ModMask
	alternate tcell.Key
}

type menu struct {
	name     string
	commands []command
}

var menus = []menu{
	{"File", []command{
		{"new", "New Program", 'n', tcell.KeyCtrlN, 0, 0},
		{"newFile", "New File", 'f', tcell.KeyF1, tcell.ModCtrl, 0},
		{"open", "Open", 'o', tcell.KeyF3, 0, tcell.KeyCtrlO},
		{"quick", "Quick Open", 'q', tcell.KeyCtrlT, 0, 0},
		{"recent", "Open Recent", 'r', tcell.KeyCtrlE, 0, 0},
		{"reopen", "Reopen Closed", 'e', tcell.KeyF12, tcell.ModShift, 0},
		{"save", "Save", 's', tcell.KeyF2, 0, tcell.KeyCtrlS},
		{"saveAs", "Save As", 'v', tcell.KeyF2, tcell.ModCtrl, 0},
		{"copy", "Save a Copy", 'y', tcell.KeyF5, tcell.ModShift, 0},
		{"saveAll", "Save All", 'a', tcell.KeyF2, tcell.ModShift, 0},
		{"reload", "Reload from Disk", 'l', tcell.KeyF4, tcell.ModCtrl, 0},
		{"openWorkspace", "Open Workspace", 'w', tcell.KeyF3, tcell.ModCtrl, 0},
		{"closeWorkspace", "Close Workspace", 'p', tcell.KeyF4, tcell.ModShift, 0},
		{"exit", "Exit", 'x', tcell.KeyRune, tcell.ModAlt, 0},
	}},
	{"Edit", []command{
		{"undo", "Undo", 'u', tcell.KeyCtrlZ, 0, 0},
		{"redo", "Redo", 'r', tcell.KeyCtrlY, 0, 0},
		{"cut", "Cut", 't', tcell.KeyCtrlX, 0, 0},
		{"clipCopy", "Copy", 'c', tcell.KeyCtrlC, 0, 0},
		{"paste", "Paste", 'p', tcell.KeyCtrlV, 0, 0},
		{"selectAll", "Select All", 'a', tcell.KeyCtrlA, 0, 0},
		{"completion", "Complete", 'm', tcell.KeyCtrlSpace, 0, 0},
		{"format", "Format Go", 'f', tcell.KeyCtrlG, 0, 0},
		{"wordLeft", "Previous Word", 'v', tcell.KeyLeft, tcell.ModCtrl | tcell.ModAlt, 0},
		{"wordRight", "Next Word", 'n', tcell.KeyRight, tcell.ModCtrl | tcell.ModAlt, 0},
		{"selectWordLeft", "Select Prev Word", 's', tcell.KeyLeft, tcell.ModCtrl | tcell.ModAlt | tcell.ModShift, 0},
		{"selectWordRight", "Select Next Word", 'x', tcell.KeyRight, tcell.ModCtrl | tcell.ModAlt | tcell.ModShift, 0},
		{"deleteLeft", "Delete Word Left", 'l', tcell.KeyF11, tcell.ModCtrl, 0},
		{"deleteRight", "Delete Word Right", 'g', tcell.KeyF12, tcell.ModCtrl, 0},
		{"deleteLine", "Delete Line", 'e', tcell.KeyF10, tcell.ModCtrl, 0},
		{"duplicate", "Duplicate (O)", 'o', tcell.KeyF10, tcell.ModShift, 0},
		{"indent", "Indent", 'i', tcell.KeyTab, 0, 0},
		{"unindent", "Unindent", 'd', tcell.KeyBacktab, 0, 0},
	}},
	{"Search", []command{
		{"find", "Find", 'f', tcell.KeyCtrlF, 0, 0},
		{"findNext", "Find Next", 'n', tcell.KeyF7, tcell.ModCtrl, 0},
		{"findPrevious", "Find Previous", 'p', tcell.KeyF11, tcell.ModShift, 0},
		{"replace", "Replace", 'r', tcell.KeyF6, tcell.ModCtrl, 0},
		{"findFiles", "Find in Files", 'i', tcell.KeyF11, 0, 0},
		{"goToLine", "Go to Line", 'l', tcell.KeyCtrlJ, 0, 0},
		{"matchBracket", "Matching Bracket", 'm', tcell.KeyCtrlRightSq, 0, 0},
		{"definition", "Go to Definition", 'd', tcell.KeyF12, 0, 0},
		{"back", "Back", 'b', tcell.KeyLeft, tcell.ModAlt, 0},
		{"forward", "Forward", 'o', tcell.KeyRight, tcell.ModAlt, 0},
		{"jumpBookmark", "Jump to Bookmark", 'j', tcell.KeyCtrlD, 0, 0},
		{"setBookmark", "Set Bookmark", 's', tcell.KeyRune, 0, 0},
		{"clearBookmark", "Clear Bookmark", 'c', tcell.KeyRune, 0, 0},
	}},
	{"Run", []command{
		{"run", "Run", 'r', tcell.KeyF9, tcell.ModCtrl, tcell.KeyCtrlR},
		{"stop", "Stop", 's', tcell.KeyCtrlC, 0, 0},
	}},
	{"Compile", []command{
		{"build", "Build", 'b', tcell.KeyF9, 0, tcell.KeyCtrlB},
		{"target", "Select Target", 't', tcell.KeyF9, tcell.ModShift, 0},
		{"messages", "Messages", 'm', tcell.KeyCtrlL, 0, 0},
		{"problems", "Live Problems", 'p', 0, 0, 0},
		{"problemDetails", "Problem Details", 'd', tcell.KeyCtrlU, 0, 0},
		{"prevError", "Previous Error", 'v', tcell.KeyF7, tcell.ModAlt, 0},
		{"nextError", "Next Error", 'n', tcell.KeyF8, tcell.ModAlt, 0},
	}},
	{"Debug", []command{
		{"break", "Toggle Breakpoint", 'b', tcell.KeyF8, tcell.ModCtrl, 0},
		{"stepIn", "Step Into", 'i', tcell.KeyF7, 0, 0},
		{"next", "Step Over", 'o', tcell.KeyF8, 0, 0},
	}},
	{"Options", []command{
		{"colors", "Syntax Colors", 's', tcell.KeyF4, 0, 0},
		{"numbers", "Line Numbers", 'l', tcell.KeyRune, 0, 0},
		{"restart", "Restart gopls", 'g', tcell.KeyRune, tcell.ModAlt, 0},
	}},
	{"Window", []command{
		{"nextWindow", "Next Window", 'n', tcell.KeyF6, 0, 0},
		{"prevWindow", "Previous Window", 'p', tcell.KeyF6, tcell.ModShift, 0},
		{"tile", "Tile", 't', tcell.KeyF7, tcell.ModShift, 0},
		{"cascade", "Cascade", 'a', tcell.KeyF8, tcell.ModShift, 0},
		{"zoom", "Maximize / Restore", 'm', tcell.KeyF5, 0, 0},
		{"adjust", "Size / Move", 's', tcell.KeyF5, tcell.ModCtrl, 0},
		{"close", "Close Window", 'c', tcell.KeyF3, tcell.ModAlt, tcell.KeyCtrlW},
		{"closeAll", "Close All", 'l', tcell.KeyF3, tcell.ModShift, 0},
		{"screen", "User Screen", 'u', tcell.KeyF5, tcell.ModAlt, 0},
	}},
	{"Help", []command{
		{"help", "Keyboard Help", 'h', tcell.KeyF1, 0, 0},
		{"hover", "Go Documentation", 'g', tcell.KeyF1, tcell.ModShift, 0},
	}},
}

func (m menu) mnemonic() rune { return unicode.ToLower(rune(m.name[0])) }

// Plain letters are scoped to the bookmark list opened by Ctrl+D.
func (c command) bookmarkChoice() bool {
	return c.id == "setBookmark" || c.id == "clearBookmark"
}

func (c command) shortcut() string {
	if c.id == "exit" || c.key == 0 {
		return c.sequence()
	}
	if c.id == "numbers" {
		return "Alt+O, L"
	}
	if c.key == tcell.KeyBacktab {
		return "Shift+Tab"
	}
	if c.bookmarkChoice() {
		return commandByID("jumpBookmark").shortcut() + ", " + string(unicode.ToUpper(c.mnemonic))
	}
	if c.key == tcell.KeyRune {
		return "Alt+" + string(unicode.ToUpper(c.mnemonic))
	}
	// Use arrow glyphs so the full chord fits the compact Edit menu.
	if c.mod&(tcell.ModCtrl|tcell.ModAlt) == tcell.ModCtrl|tcell.ModAlt {
		prefix := "Ctrl+Opt+"
		if c.mod&tcell.ModShift != 0 {
			prefix += "Shift+"
		}
		switch c.key {
		case tcell.KeyLeft:
			return prefix + "←"
		case tcell.KeyRight:
			return prefix + "→"
		}
	}
	prefix := ""
	switch c.mod {
	case tcell.ModShift:
		prefix = "Shift+"
	case tcell.ModCtrl:
		prefix = "Ctrl+"
	case tcell.ModAlt:
		prefix = "Alt+"
	}
	return prefix + keyName(c.key)
}

func (c command) shortcutList(separator string) string {
	key := c.shortcut()
	switch {
	case c.id == "exit":
		return key + separator + "Alt+" + string(unicode.ToUpper(c.mnemonic))
	case c.alternate != 0:
		return key + separator + keyName(c.alternate)
	case c.key != 0 && c.sequence() != "":
		return key + separator + c.sequence()
	}
	return key
}

func keyName(k tcell.Key) string { return strings.ReplaceAll(tcell.KeyNames[k], "-", "+") }

func commandByID(id string) command {
	for _, m := range menus {
		for _, c := range m.commands {
			if c.id == id {
				return c
			}
		}
	}
	panic("unknown command: " + id)
}

func (a *app) shortcut(k *tcell.EventKey) string {
	key, mod := k.Key(), k.Modifiers()
	// Some terminals encode modified function keys as higher function numbers.
	switch key {
	case tcell.KeyLeft, tcell.KeyRight:
		// Accept the original Ctrl arrows where the terminal forwards them.
		if mod == tcell.ModCtrl || mod == tcell.ModCtrl|tcell.ModShift {
			mod |= tcell.ModAlt
		}
		// Like plain arrows, shifted word shortcuts still move in read-only source.
		if mod == tcell.ModCtrl|tcell.ModAlt|tcell.ModShift && a.sourceReadOnly() {
			mod &^= tcell.ModShift
		}
	case tcell.KeyGS, tcell.KeyCtrlRightSq:
		key, mod = tcell.KeyCtrlRightSq, mod&^tcell.ModCtrl
	case tcell.KeyNUL:
		key = tcell.KeyCtrlSpace
	case tcell.KeyRune:
		if a.prompt == "bookmarks" {
			mod &^= tcell.ModShift
		}
		if k.Rune() == ']' && mod == tcell.ModCtrl {
			key, mod = tcell.KeyCtrlRightSq, 0
		}
		// CSI-u and modifyOtherKeys can report Ctrl+Space as a modified rune.
		if k.Rune() == ' ' && mod == tcell.ModCtrl {
			key = tcell.KeyCtrlSpace
		}
	case tcell.KeyF13, tcell.KeyF14, tcell.KeyF15, tcell.KeyF16, tcell.KeyF17, tcell.KeyF18, tcell.KeyF19, tcell.KeyF20, tcell.KeyF21, tcell.KeyF22, tcell.KeyF23, tcell.KeyF24:
		key, mod = key-12, tcell.ModShift
	case tcell.KeyF25, tcell.KeyF26, tcell.KeyF27, tcell.KeyF28, tcell.KeyF29, tcell.KeyF30, tcell.KeyF31, tcell.KeyF32, tcell.KeyF33, tcell.KeyF34, tcell.KeyF35, tcell.KeyF36:
		key, mod = key-24, tcell.ModCtrl
	case tcell.KeyF51, tcell.KeyF53, tcell.KeyF55, tcell.KeyF56:
		key, mod = key-48, tcell.ModAlt
	}
	if key <= tcell.KeyCtrlZ {
		mod &^= tcell.ModCtrl
	}
	for _, m := range menus {
		for _, c := range m.commands {
			if c.id == "numbers" || c.key == 0 {
				continue
			}
			if c.bookmarkChoice() && a.prompt != "bookmarks" {
				continue
			}
			if key == c.alternate && key != 0 && mod == 0 {
				return c.id
			}
			if key == c.key && mod == c.mod && (key != tcell.KeyRune || unicode.ToLower(k.Rune()) == c.mnemonic) {
				if (c.id == "jumpBookmark" || c.id == "problemDetails") && a.acceptingInput() {
					return "" // Ctrl+D and Ctrl+U belong to the program input draft.
				}
				if c.id == "clipCopy" && (a.job != nil || a.discovery != nil) {
					continue
				}
				return c.id
			}
		}
	}
	return ""
}

// wordMotion returns zero direction for commands unrelated to word movement.
func wordMotion(id string) (direction int, extend bool) {
	switch id {
	case "wordLeft":
		return -1, false
	case "wordRight":
		return 1, false
	case "selectWordLeft":
		return -1, true
	case "selectWordRight":
		return 1, true
	}
	return 0, false
}

// disabled returns the same explanation for menu and shortcut invocation.
func (a *app) disabled(id string) string {
	if dir, extend := wordMotion(id); dir != 0 {
		if a.view != "" || (a.paused != nil && a.source == nil) {
			return "Focus a source window first"
		}
		if extend && a.sourceReadOnly() {
			return "Read only • cannot select text"
		}
		return ""
	}
	if a.lang.preview != nil {
		switch id {
		case "back", "forward", "definition", "hover", "help", "restart", "exit", "colors", "numbers", "run", "build", "stop", "problems", "messages", "nextWindow", "prevWindow":
		default:
			return "Read only • return with Esc"
		}
	}
	switch id {
	case "reopen":
		if len(a.closed) == 0 {
			return "No closed files in this workspace"
		}
	case "restart":
		return ""
	case "back":
		if len(a.lang.back) == 0 {
			return "No previous location"
		}
	case "forward":
		if len(a.lang.forward) == 0 {
			return "No next location"
		}
	case "cut", "clipCopy":
		if a.job != nil {
			return "Stop the current job first"
		}
		if id == "clipCopy" && a.discovery != nil {
			return "Copy unavailable during target discovery"
		}
		if a.view != "" || !a.current().Selected() {
			return "Select source text first"
		}
	case "indent", "unindent", "deleteLeft", "deleteRight", "deleteLine", "duplicate", "prevError", "nextError", "matchBracket":
		if a.view != "" {
			return "Focus a source window first"
		}
	case "paste":
		if a.acceptingInput() {
			return ""
		}
		if a.view != "" {
			return "Return to the editor to paste"
		}
	case "jumpBookmark", "setBookmark", "clearBookmark":
		if a.view != "" {
			return "Return to the editor to use bookmarks"
		}
	case "problemDetails":
		if a.view != "" {
			return "Return to the editor for problem details"
		}
		if a.active().currentProblem() < 0 {
			return "No problems on this line"
		}
	case "goToLine":
		if a.view != "" {
			return "Return to the editor to go to a line"
		}
	case "findNext", "findPrevious":
		if a.lastFind.query == "" {
			return "Use Find first"
		}
	case "help", "numbers", "colors", "screen", "exit":
		return ""
	case "stop":
		if a.job != nil && a.job.stopping {
			return "Stopping..."
		}
		if a.job == nil && a.discovery == nil {
			return "No program is running"
		}
		return ""
	case "stepIn", "next":
		if a.paused == nil {
			return "Pause at a breakpoint to step"
		}
		return ""
	case "run":
		if a.paused != nil {
			return ""
		}
	}
	if a.job != nil {
		return "Stop the current job first"
	}
	if id == "messages" && len(a.items) == 0 {
		return "No messages yet"
	}
	if id == "reload" && a.current().path == "" {
		return "Save the file first"
	}
	if id == "target" && a.current().path == "" {
		return "Open a project file first"
	}
	if (id == "nextWindow" || id == "prevWindow") && len(a.windows) < 2 {
		return "Open a second file to switch windows"
	}
	if id == "undo" && !a.current().CanUndo() {
		return "Nothing to undo"
	}
	if id == "redo" && !a.current().CanRedo() {
		return "Nothing to redo"
	}
	return ""
}

func (a *app) label(c command) string {
	if c.id == "run" && a.paused != nil {
		return "Run / Continue"
	}
	if c.id == "numbers" && a.lineNumbers || c.id == "colors" && a.highlight {
		return c.label + " ✓"
	}
	if c.id == "break" && a.current().Marked(a.current().Row()+1) {
		return "Clear Breakpoint"
	}
	switch c.id {
	case "new", "newFile", "open", "quick", "recent", "saveAs", "copy", "openWorkspace", "find", "replace", "findFiles", "goToLine", "jumpBookmark", "setBookmark", "clearBookmark", "target":
		return c.label + "…"
	}
	return c.label
}

func (a *app) execute(id string) {
	a.prefix = pendingPrefix{}
	if reason := a.disabled(id); reason != "" {
		a.status = reason
		return
	}
	a.menu = -1
	a.dismissLanguage()
	if dir, extend := wordMotion(id); dir != 0 {
		if a.job == nil {
			a.status = ""
		}
		a.active().MoveWord(dir, extend)
		return
	}
	switch id {
	case "numbers":
		a.lineNumbers = !a.lineNumbers
		return
	case "restart":
		a.startLanguage(a.lang.exe)
		a.lang.status = "Restarting gopls…"
		return
	case "problemDetails":
		d := a.active()
		a.status = ""
		a.lang.version = d.snapshot.Version
		a.lang.popup = popup{details: true, docPage: docPage{doc: d.problemDetails()}}
		return
	case "hover", "completion", "definition":
		a.view = ""
		a.askLanguage(id, false)
		return
	case "back", "forward":
		a.retrace(id == "forward")
		return
	case "help", "colors", "stop":
	default:
		a.lang.preview = nil
	}
	if id == "help" {
		if a.view == "Help" {
			a.closeView()
			return
		}
		a.priorView, a.priorScroll = a.view, a.scroll
		a.view, a.scroll = "Help", 0
		return
	}
	// Keep the underlying view visible until a dialog succeeds. Escape
	// should return to the exact help page, output or diagnostic selection.
	switch id {
	case "build", "run":
		if a.paused == nil {
			if a.current().path == "" && a.target.Dir == "" && a.targetOrigin == "" {
				a.pending = id
				a.prompt = "project"
			} else {
				a.start(id)
			}
			return
		}
		a.view = ""
	case "prevError", "nextError":
		step := 1
		if id == "prevError" {
			step = -1
		}
		a.stepDiagnostic(step)
		return
	case "problems":
		a.useProblems = true
		a.view = "Live Problems"
		return
	case "messages":
		a.useProblems = false
		a.view = "Messages"
		return
	case "target":
		a.selectTarget()
		return
	case "reopen":
		last := a.closed[len(a.closed)-1]
		a.navigate(location{path: last.path, line: last.row + 1, reopen: &last})
		return
	case "open", "quick", "recent":
		a.startPicker(id)
		return
	case "reload":
		if a.current().dirty() {
			a.prompt = "reload"
		} else {
			a.reload()
		}
		return
	case "jumpBookmark", "setBookmark", "clearBookmark":
		a.prompt = "bookmarks"
		a.bookmarkAction = id
		return
	case "saveAs":
		a.prompt = "save"
		return
	case "findFiles":
		a.startFileSearch()
		return
	case "find", "replace":
		a.dialogState = dialogState{prompt: id, searchOptions: a.defaults}
		return
	case "new", "goToLine", "newFile", "copy", "openWorkspace":
		a.prompt = id
		return
	case "exit", "saveAll", "closeAll", "close", "closeWorkspace":
		if id == "exit" && a.job != nil && a.job.preparing {
			a.job.exitAfterStop = true
			a.job.cancel()
			return
		}
		a.beginBatch(id, "")
		return
	case "save":
		if a.save(a.current()) {
			a.view = ""
		}
		return
	case "paste":
		a.pasteClipboard()
		return
	case "adjust":
		a.beginAdjustment()
		return
	case "screen":
		if a.view == "User Screen" {
			a.closeView()
		} else {
			a.view = "User Screen"
			a.scroll = 0
		}
		return
	default:
		a.view = ""
	}
	if id == "stop" {
		if a.job == nil {
			a.stopDiscovery()
			a.targetHint = "Scan stopped"
			return
		}
		a.stopNavigation()
		a.source, a.paused = nil, nil
		a.job.stopping = true
		a.job.cancel()
		a.status = "Stopping..."
		return
	}
	if a.paused != nil && (id == "run" || id == "stepIn" || id == "next") {
		command := debug.Continue
		switch id {
		case "next":
			command = debug.StepOver
		case "stepIn":
			command = debug.StepInto
		}
		a.stopNavigation()
		a.job.running = command != debug.Continue
		a.job.commands <- command
		a.paused = nil
		a.source = nil
		a.status = "Running"
		return
	}
	switch id {
	case "indent", "unindent":
		a.status = ""
		a.current().Indent(id == "unindent")
	case "deleteLeft":
		a.status = ""
		a.current().DeleteWord(-1)
	case "deleteRight":
		a.status = ""
		a.current().DeleteWord(1)
	case "deleteLine":
		a.status = ""
		a.current().DeleteLines()
	case "duplicate":
		a.status = ""
		a.current().Duplicate()
	case "selectAll":
		d := a.current()
		d.Move(d.Len()-1, len(d.Line(d.Len()-1)))
		d.SelectFrom(editor.Position{})
	case "cut", "clipCopy":
		a.copySelection(id == "cut")
	case "matchBracket":
		d := a.current()
		origin := a.bookmark()
		if d.MatchBracket() {
			a.lang.recordJump(origin)
			a.status = ""
		} else {
			a.status = "No matching Go bracket"
		}
	case "findNext", "findPrevious":
		s := a.lastFind
		s.entire = false
		s.backward = id == "findPrevious"
		if err := a.findText(s, false); err != nil {
			a.status = err.Error()
		}
	case "tile", "cascade":
		a.layout = layout{tiled: id == "tile"}
		a.status = ""
	case "zoom":
		a.maximized = !a.maximized
		a.status = ""
	case "nextWindow":
		a.cycle(1)
		a.status = ""
	case "prevWindow":
		a.cycle(-1)
		a.status = ""
	case "undo":
		a.current().Undo()
	case "redo":
		a.current().Redo()
	case "format":
		d := a.current()
		digits, points := a.bookmarkDigits(d), len(d.Breakpoints()) > 0
		if err := d.Format(); err != nil {
			a.messages(err.Error())
		} else {
			a.status = "Formatted"
			a.replacementStatus("Formatted", d, digits, points)
		}
	case "break":
		a.current().ToggleBreakpoint()
		if a.current().Marked(a.current().Row() + 1) {
			a.status = "Breakpoint set • " + commandByID("run").shortcut() + " to debug"
		} else {
			a.status = "Breakpoint cleared"
		}
	case "colors":
		a.highlight = !a.highlight
	}
}

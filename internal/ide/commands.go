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
	underline int
	key       tcell.Key
	ctrlRune  rune
	child     *menu
}

type accessLabel struct {
	label     string
	key       rune
	underline int
}

// The ampersand marks the exact ASCII letter used by drawing and dispatch.
func markedLabel(marked string) accessLabel {
	before, after, ok := strings.Cut(marked, "&")
	if !ok || after == "" {
		panic("missing mnemonic for " + marked)
	}
	return accessLabel{before + after, unicode.ToLower(rune(after[0])), len(before)}
}

func bind(id, marked string, key tcell.Key) command {
	m := markedLabel(marked)
	return command{id: id, label: m.label, mnemonic: m.key,
		underline: m.underline, key: key}
}

// Some Ctrl combinations have no distinct ASCII control code.
func bindCtrlRune(id, marked string, r rune) command {
	c := bind(id, marked, tcell.KeyRune)
	c.ctrlRune = r
	return c
}

type menu struct {
	name     string
	commands []command
}

func submenu(marked string, children ...command) command {
	c := bind("", marked, 0)
	c.child = &menu{c.label, children}
	return c
}

// entries visits each row with its opener (zero for top-level rows).
func (m menu) entries(yield func(opener, row command) bool) {
	for _, row := range m.commands {
		if !yield(command{}, row) {
			return
		}
		if row.child != nil {
			for _, child := range row.child.commands {
				if !yield(row, child) {
					return
				}
			}
		}
	}
}

var menus = []menu{
	{"File", []command{
		bind("new", "&New Project", 0),
		bind("newFile", "New &File", tcell.KeyCtrlN),
		bind("open", "&Open", tcell.KeyCtrlO),
		bind("quick", "&Quick Open", tcell.KeyCtrlT),
		bind("recent", "Open &Recent", tcell.KeyCtrlE),
		bind("reopen", "R&eopen Closed", 0),
		bind("save", "&Save", tcell.KeyCtrlS),
		bind("saveAs", "Save &As", 0),
		bind("copy", "Save a &Copy", 0),
		bind("saveAll", "Save A&ll", 0),
		bind("reload", "Reload from &Disk", 0),
		bind("openWorkspace", "Open &Workspace", 0),
		bind("closeWorkspace", "Close Works&pace", 0),
		bind("exit", "E&xit", 0),
	}},
	{"Edit", []command{
		bind("undo", "&Undo", tcell.KeyCtrlZ),
		bind("redo", "&Redo", tcell.KeyCtrlY),
		bind("cut", "Cu&t", tcell.KeyCtrlX),
		bind("clipCopy", "&Copy", tcell.KeyCtrlC),
		bind("paste", "&Paste", tcell.KeyCtrlV),
		bind("selectAll", "Select &All", tcell.KeyCtrlA),
		bind("completion", "Co&mplete", tcell.KeyCtrlSpace),
		bind("format", "&Format Go", tcell.KeyCtrlG),
		bind("organizeImports", "Organi&ze Imports", 0),
		bind("wordLeft", "Pre&vious Word", 0),
		bind("wordRight", "Next &Word", 0),
		bind("selectWordLeft", "&Select Prev Word", 0),
		bind("selectWordRight", "Select Ne&xt Word", 0),
		bind("deleteLeft", "Delete Word &Left", 0),
		bind("deleteRight", "Delete Word Ri&ght", 0),
		bind("deleteLine", "D&elete Line", 0),
		bind("duplicate", "&Duplicate", 0),
		bind("indent", "&Indent", tcell.KeyTab),
		bind("unindent", "U&nindent", tcell.KeyBacktab),
		bind("toggleComment", "T&oggle Comment", 0),
	}},
	{"Search", []command{
		bind("find", "&Find", tcell.KeyCtrlF),
		bind("findNext", "Find &Next", tcell.KeyCtrlL),
		bind("findPrevious", "Find &Previous", 0),
		bind("replace", "&Replace", 0),
		bind("findFiles", "Find &in Files", 0),
		bind("palette", "Command Palette (&K)", tcell.KeyCtrlUnderscore),
		bind("goToLine", "Go to &Line", tcell.KeyCtrlJ),
		bind("matchBracket", "&Matching Bracket", tcell.KeyCtrlRightSq),
		bind("definition", "Go to &Definition", 0),
		bind("back", "&Back", 0),
		bind("forward", "F&orward", 0),
		bind("jumpBookmark", "&Jump to Bookmark", tcell.KeyCtrlD),
		bind("setBookmark", "&Set Bookmark", tcell.KeyRune),
		bind("clearBookmark", "&Clear Bookmark", tcell.KeyRune),
		bind("lineStart", "Line Star&t", 0),
		bind("lineEnd", "Line &End", 0),
		bind("fileStart", "File St&art", 0),
		bind("fileEnd", "End of Te&xt", 0),
		bind("viewTop", "&Viewport Top", 0),
		bind("viewBottom", "Lo&west Visible Line", 0),
	}},
	{"Browse", []command{
		bind("packageSymbols", "&Package Symbols", 0),
		bind("workspaceSymbols", "&Workspace Symbols", 0),
		bind("references", "Find &References", 0),
		bind("referenceResults", "Reference Resu&lts", 0),
	}},
	{"Run", []command{
		bind("run", "&Run", tcell.KeyCtrlR),
		bind("stop", "&Stop", tcell.KeyCtrlC),
		bind("arguments", "&Arguments", 0),
	}},
	{"Compile", []command{
		bind("build", "&Build", tcell.KeyCtrlB),
		bind("target", "Select &Target", 0),
		bind("messages", "&Messages", 0),
		bind("problems", "Live &Problems", 0),
		bind("problemDetails", "Problem &Details", tcell.KeyCtrlU),
		bind("prevError", "Pre&vious Error", 0),
		bind("nextError", "&Next Error", 0),
		bind("buildAs", "Build &As", 0),
		bind("diagnostics", "Diagnostic Pane&l", 0),
	}},
	{"Debug", []command{
		bind("break", "Toggle &Breakpoint", 0),
		bind("stepIn", "Step &Into", tcell.KeyRune),
		bind("next", "Step &Over", tcell.KeyRune),
		bind("locals", "&Locals", 0),
	}},
	{"Options", []command{
		bind("colors", "&Syntax Colors", 0),
		bind("numbers", "&Line Numbers", 0),
		bind("tabWidth", "&Tab Width", 0),
		bind("restart", "Restart &gopls", 0),
	}},
	{"Window", []command{
		bind("nextWindow", "&Next Window", 0),
		bind("prevWindow", "&Previous Window", 0),
		bindCtrlRune("windowSelector", "&Window Selector", '.'),
		bind("tile", "&Tile", 0),
		bind("cascade", "C&ascade", 0),
		bind("zoom", "&Maximize / Restore", 0),
		bind("adjust", "&Size / Move", 0),
		bind("close", "&Close Window", tcell.KeyCtrlW),
		bind("closeAll", "Cl&ose All", 0),
		bind("screen", "&User Screen", 0),
	}},
	{"Help", []command{
		bind("help", "Keyboard &Help", 0),
		bind("hover", "&Go Documentation", 0),
	}},
}

func (m menu) mnemonic() rune { return unicode.ToLower(rune(m.name[0])) }

// Plain letters are scoped to the bookmark list opened by Ctrl+D.
func (c command) bookmarkChoice() bool {
	return c.id == "setBookmark" || c.id == "clearBookmark"
}

func (c command) keyEvent() *tcell.EventKey {
	if c.ctrlRune != 0 {
		return tcell.NewEventKey(tcell.KeyRune, c.ctrlRune, tcell.ModCtrl)
	}
	return tcell.NewEventKey(c.key, c.mnemonic, 0)
}

func (c command) shortcut() string {
	if c.key == 0 {
		return c.sequence()
	}
	if c.key == tcell.KeyBacktab {
		return "Shift+Tab"
	}
	if c.bookmarkChoice() {
		return commandByID("jumpBookmark").shortcut() + ", " + strings.ToUpper(string(c.mnemonic))
	}
	if c.ctrlRune != 0 {
		return "Ctrl+" + string(c.ctrlRune)
	}
	if c.key == tcell.KeyRune {
		return strings.ToUpper(string(c.mnemonic))
	}
	return keyName(c.key)
}

// Menu paths follow the active catalog, including menu-only commands.
func (c command) menuKeys() string {
	for _, m := range menus {
		for opener, row := range m.entries {
			if row == c {
				path := string(m.mnemonic())
				if opener.child != nil {
					path += ", " + string(opener.mnemonic)
				}
				return "Ctrl+P, " + strings.ToUpper(path+", "+string(c.mnemonic))
			}
		}
	}
	panic("missing menu route for " + c.label)
}

func (a *app) menuShortcut(c command) string {
	if c.id == "exit" && a.acceptingInput() {
		return ""
	}
	return c.shortcut()
}

// Help includes a keyboard route for commands without a direct binding.
func (a *app) shortcutList(c command, separator string) string {
	return a.commandKeys(c, separator, false)
}

func (a *app) commandKeys(c command, separator string, lookup bool) string {
	view := a.helpView()
	var keys []string
	if c.key != 0 && (!lookup || a.ownsShortcut(c, view)) {
		keys = append(keys, c.shortcut())
	}
	for _, s := range sequences {
		if s.id != c.id {
			continue
		}
		if lookup {
			if bound, reason := a.sequenceBinding(s, view); reason != "" || bound.id != c.id {
				continue
			}
		} else if c.id == "exit" && a.acceptingInputIn(view) {
			continue
		}
		keys = append(keys, s.name())
		if dir, _ := wordMotion(s.id); dir != 0 {
			keys = append(keys, "Ctrl+"+s.second)
		}
	}
	if len(keys) == 0 {
		return c.menuKeys()
	}
	return strings.Join(keys, separator)
}

func keyName(k tcell.Key) string {
	if k == tcell.KeyCtrlUnderscore || k == tcell.KeyUS {
		return "Ctrl+/"
	}
	return strings.ReplaceAll(tcell.KeyNames[k], "-", "+")
}

func commandByID(id string) command {
	for _, m := range menus {
		for _, c := range m.entries {
			if c.id == id {
				return c
			}
		}
	}
	panic("unknown command: " + id)
}

// Input owns Ctrl+D and Ctrl+U, jobs own Ctrl+C and only paused
// source owns the plain letters for stepping.
func (a *app) ownsShortcut(c command, view string) bool {
	switch {
	case c.id == "jumpBookmark" || c.id == "problemDetails" || c.bookmarkChoice():
		return !a.acceptingInputIn(view)
	case c.id == "clipCopy":
		return a.job == nil && a.discovery == nil
	case c.key == tcell.KeyRune && c.ctrlRune == 0:
		return a.paused != nil && view == ""
	}
	return true
}

func (a *app) shortcut(k *tcell.EventKey) string {
	key, mod := k.Key(), k.Modifiers()
	switch key {
	case tcell.KeyLeft, tcell.KeyRight:
		// Direct Ctrl arrows use the same word actions as Ctrl+Q, but
		// ordinary dispatch runs them once without arming repetition.
		if !a.sourceFocused() || mod&tcell.ModCtrl == 0 {
			return ""
		}
		if s, ok := lookupSequence(tcell.KeyCtrlQ, arrowStroke(key, mod&^tcell.ModCtrl)); ok {
			if c, reason := a.resolveSequence(s); reason == "" {
				return c.id
			}
		}
		return ""
	// Legacy terminals send US for Ctrl+/. Extended input can deliver the modified rune.
	case tcell.KeyUS, tcell.KeyCtrlUnderscore:
		key, mod = tcell.KeyCtrlUnderscore, mod&^tcell.ModCtrl
	case tcell.KeyGS, tcell.KeyCtrlRightSq:
		key, mod = tcell.KeyCtrlRightSq, mod&^tcell.ModCtrl
	case tcell.KeyNUL:
		key = tcell.KeyCtrlSpace
	case tcell.KeyRune:
		if a.prompt == "bookmarks" {
			mod &^= tcell.ModShift
		}
		if k.Rune() == '/' && mod == tcell.ModCtrl {
			key, mod = tcell.KeyCtrlUnderscore, 0
		}
		if k.Rune() == ']' && mod == tcell.ModCtrl {
			key, mod = tcell.KeyCtrlRightSq, 0
		}
		// CSI-u and modifyOtherKeys can report Ctrl+Space as a modified rune.
		if k.Rune() == ' ' && mod == tcell.ModCtrl {
			key = tcell.KeyCtrlSpace
		}
	}
	if key <= tcell.KeyCtrlZ {
		mod &^= tcell.ModCtrl
	}
	for _, m := range menus {
		for _, c := range m.entries {
			if c.key == 0 || !a.ownsShortcut(c, a.view) {
				continue
			}
			if c.ctrlRune != 0 {
				if key == tcell.KeyRune && mod == tcell.ModCtrl && k.Rune() == c.ctrlRune {
					return c.id
				}
				continue
			}
			if c.bookmarkChoice() && a.prompt != "bookmarks" {
				continue
			}
			if c.key == tcell.KeyRune && !c.bookmarkChoice() {
				if !a.sourceFocused() || a.draft != nil || a.lang.popup.visible() {
					continue
				}
				mod &^= tcell.ModShift
			}
			if key == c.key && mod == 0 && (key != tcell.KeyRune || unicode.ToLower(k.Rune()) == c.mnemonic) {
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

func boundary(id string) bool {
	switch id {
	case "lineStart", "lineEnd", "fileStart", "fileEnd", "viewTop", "viewBottom":
		return true
	}
	return false
}

func (d *document) firstVisible(rows int) int {
	return max(0, min(d.Row(), d.Len()-rows, max(d.top, d.Row()-rows+1)))
}

func (a *app) moveBoundary(id string) {
	d := a.active()
	switch id {
	case "lineStart":
		d.Move(d.Row(), 0)
	case "lineEnd":
		d.Move(d.Row(), d.Length())
	case "fileStart":
		d.Move(0, 0)
	case "fileEnd":
		d.Move(d.Len()-1, len(d.Line(d.Len()-1)))
	case "viewTop", "viewBottom":
		rows := a.pageSize() + 1
		row := d.firstVisible(rows)
		if id == "viewBottom" {
			row += rows - 1
		}
		d.Move(row, d.Col())
	}
}

func searchNavigation(id string) bool {
	switch id {
	case "find", "findNext", "findPrevious", "goToLine", "matchBracket":
		return true
	}
	return false
}

// disabled returns the same explanation for menu and shortcut invocation.
func (a *app) disabled(id string) string {
	return a.disabledIn(id, a.view)
}

func (a *app) disabledIn(id, view string) string {
	dir, extend := wordMotion(id)
	movement := dir != 0 || boundary(id)
	if id == "windowSelector" && view != "" {
		return "Return to source first"
	}
	if searchNavigation(id) || movement || id == "palette" {
		if view != "" {
			return "Return to source first"
		}
		if a.navigationSource() == nil {
			return "No source for this frame"
		}
		if a.job != nil && a.job.stopping && !movement {
			return "Stopping..."
		}
		if (id == "findNext" || id == "findPrevious") && a.repeatSearch().query == "" {
			return "Use Find first"
		}
		if extend && a.sourceReadOnly() {
			return "Read only • cannot select text"
		}
		return ""
	}
	switch id {
	case "packageSymbols", "workspaceSymbols", "references", "referenceResults":
		return a.browseDisabled(id, view)
	}
	if a.lang.preview != nil {
		switch id {
		case "back", "forward", "definition", "hover", "help", "restart", "exit", "colors", "numbers", "tabWidth", "run", "build", "stop", "problems", "messages", "nextWindow", "prevWindow", "windowSelector":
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
		if view != "" || !a.current().Selected() {
			return "Select source text first"
		}
	case "indent", "unindent", "deleteLeft", "deleteRight", "deleteLine", "duplicate", "toggleComment", "prevError", "nextError":
		if view != "" {
			return "Focus a source window first"
		}
	case "paste":
		if a.acceptingInputIn(view) {
			return ""
		}
		if view != "" {
			return "Return to the editor to paste"
		}
	case "jumpBookmark", "setBookmark", "clearBookmark":
		if view != "" {
			return "Return to the editor to use bookmarks"
		}
	case "organizeImports", "completion", "definition", "hover":
		if (id == "organizeImports" && view != "") || !goSource(a.active()) {
			return "Focus Go source"
		}
		if a.lang.inbox == nil {
			return "gopls unavailable"
		}
	case "problemDetails":
		if view != "" {
			return "Return to the editor for problem details"
		}
		if a.active().currentProblem() < 0 {
			return "No problems on this line"
		}
	case "help", "numbers", "colors", "tabWidth", "screen", "exit":
		return ""
	case "stop":
		if a.job != nil && a.job.stopping {
			return "Stopping..."
		}
		if a.job == nil && a.discovery == nil {
			return "No program is running"
		}
		return ""
	case "locals":
		if a.paused == nil {
			return "Pause to inspect"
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
	if (id == "target" || (id == "arguments" || id == "buildAs") && a.target.Dir == "") && a.current().path == "" && a.workspacePath == "" {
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
	case "new", "open", "quick", "recent", "saveAs", "copy", "openWorkspace", "find", "replace", "findFiles", "packageSymbols", "workspaceSymbols", "references", "referenceResults", "goToLine", "jumpBookmark", "setBookmark", "clearBookmark", "target", "arguments", "buildAs":
		return c.label + "…"
	}
	return c.label
}

// A job owns its status across views, including any frame load error.
func (a *app) navigationFeedback(message string) {
	if a.job != nil {
		a.showPrefixNotice(message)
	} else {
		a.status = message
	}
}

func (a *app) execute(id string) {
	// A footer command can arrive without a preceding keyboard event.
	a.interruptNavigation()
	a.prefix = pendingPrefix{}
	if reason := a.disabled(id); reason != "" {
		if searchNavigation(id) || id == "palette" || id == "windowSelector" {
			a.navigationFeedback(reason)
		} else {
			a.status = reason
		}
		return
	}
	a.closeMenus()
	if id != "numbers" && id != "colors" && id != "tabWidth" {
		a.stopPreview()
	}
	a.dismissLanguage()
	if boundary(id) {
		a.moveBoundary(id)
		return
	}
	if dir, extend := wordMotion(id); dir != 0 {
		if a.job == nil {
			a.status = ""
		}
		a.active().MoveWord(dir, extend)
		return
	}
	switch id {
	case "windowSelector":
		a.dialogState = dialogState{prompt: id, navigationOwner: a.inputOwner()}
		a.filterWindows()
		return
	case "locals", "palette":
		a.dialogState = dialogState{prompt: id, navigationOwner: a.inputOwner()}
		return
	case "find", "goToLine":
		a.dialogState = dialogState{prompt: id, navigationOwner: a.inputOwner(), searchOptions: a.defaults}
		return
	case "matchBracket":
		origin := a.bookmark()
		if a.navigationSource().MatchBracket() {
			a.finishJump(origin)
		} else {
			a.navigationFeedback("No matching Go bracket")
		}
		return
	case "findNext", "findPrevious":
		s := a.repeatSearch()
		s.entire = false
		s.backward = id == "findPrevious"
		if err := a.findText(s, false); err != nil {
			a.showPrefixNotice(err.Error())
			if a.job == nil {
				a.status = err.Error()
			}
		}
		return
	case "tabWidth":
		a.dialogState = dialogState{prompt: id, tabDraft: a.tabWidth, navigationOwner: a.inputOwner()}
		return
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
	case "packageSymbols", "workspaceSymbols", "references", "referenceResults":
		a.openBrowse(id)
	case "hover", "completion", "definition", "organizeImports":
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
		a.index = helpIndex{}
		a.view, a.scroll = "Help", 0
		return
	}
	// Keep the underlying view visible until a dialog succeeds. Escape
	// should return to the exact help page, output or diagnostic selection.
	switch id {
	case "arguments", "buildAs":
		a.configureCommand(id)
		return
	case "build", "run":
		if a.paused == nil {
			if a.current().path == "" && a.target.Dir == "" && a.targetOrigin == "" {
				a.pending = id
				a.prompt = "project"
			} else {
				a.start(id, nil)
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
	case "diagnostics":
		a.focusPanel()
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
	case "replace":
		a.dialogState = dialogState{prompt: id, searchOptions: a.defaults}
		return
	case "newFile":
		d := newDocument("", "")
		d.draftDir = a.fileDir(a.current())
		a.addOpened(d)
		a.pruneHistory()
		a.view, a.status = "", ""
		return
	case "new", "copy", "openWorkspace":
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
		a.validateInput()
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
		a.validateInput()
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
	case "toggleComment":
		a.status = ""
		a.current().ToggleComment()
	case "duplicate":
		a.status = ""
		a.current().Duplicate()
	case "selectAll":
		d := a.current()
		d.Move(d.Len()-1, len(d.Line(d.Len()-1)))
		d.SelectFrom(editor.Position{})
	case "cut", "clipCopy":
		a.copySelection(id == "cut")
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
		if !a.highlight && a.parsing.cancel != nil {
			a.parsing.cancel()
		}
	}
}

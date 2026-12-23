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
	id        commandID
	label     string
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

func bind(id commandID, marked string, key tcell.Key) command {
	m := markedLabel(marked)
	return command{id: id, label: m.label, mnemonic: m.key,
		underline: m.underline, key: key}
}

// Some Ctrl combinations have no distinct ASCII control code.
func bindCtrlRune(id commandID, marked string, r rune) command {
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
		bind(cmdNew, "&New Project", 0),
		bind(cmdNewFile, "New &File", tcell.KeyCtrlN),
		bind(cmdNewGraphics, "New &Graphics Project", 0),
		submenu("Exa&mples", bind(cmdDrawExamples, "&Graphics", 0)),
		bind(cmdOpen, "&Open", tcell.KeyCtrlO),
		bind(cmdQuick, "&Quick Open", tcell.KeyCtrlT),
		bind(cmdRecent, "Open &Recent", tcell.KeyCtrlE),
		bind(cmdReopen, "R&eopen Closed", 0),
		bind(cmdSave, "&Save", tcell.KeyCtrlS),
		bind(cmdSaveAs, "Save &As", 0),
		bind(cmdCopy, "Save a &Copy", 0),
		bind(cmdSaveAll, "Save A&ll", 0),
		bind(cmdReload, "Reload from &Disk", 0),
		bind(cmdOpenWorkspace, "Open &Workspace", 0),
		bind(cmdCloseWorkspace, "Close Works&pace", 0),
		bind(cmdExit, "E&xit", 0),
	}},
	{"Edit", []command{
		bind(cmdUndo, "&Undo", tcell.KeyCtrlZ),
		bind(cmdRedo, "&Redo", tcell.KeyCtrlY),
		bind(cmdCut, "Cu&t", tcell.KeyCtrlX),
		bind(cmdClipCopy, "&Copy", tcell.KeyCtrlC),
		bind(cmdPaste, "&Paste", tcell.KeyCtrlV),
		bind(cmdSelectAll, "Select &All", tcell.KeyCtrlA),
		bind(cmdCompletion, "Co&mplete", tcell.KeyCtrlSpace),
		bind(cmdFormat, "&Format Go", tcell.KeyCtrlG),
		bind(cmdOrganizeImports, "Organi&ze Imports", 0),
		bind(cmdWordLeft, "Pre&vious Word", 0),
		bind(cmdWordRight, "Next &Word", 0),
		bind(cmdSelectWordLeft, "&Select Prev Word", 0),
		bind(cmdSelectWordRight, "Select Ne&xt Word", 0),
		bind(cmdDeleteLeft, "Delete Word &Left", 0),
		bind(cmdDeleteRight, "Delete Word Ri&ght", 0),
		bind(cmdDeleteLine, "D&elete Line", 0),
		bind(cmdDuplicate, "&Duplicate", 0),
		bind(cmdIndent, "&Indent", tcell.KeyTab),
		bind(cmdUnindent, "U&nindent", tcell.KeyBacktab),
		bind(cmdToggleComment, "T&oggle Comment", 0),
	}},
	{"Search", []command{
		bind(cmdFind, "&Find", tcell.KeyCtrlF),
		bind(cmdFindNext, "Find &Next", tcell.KeyCtrlL),
		bind(cmdFindPrevious, "Find &Previous", 0),
		bind(cmdReplace, "&Replace", 0),
		bind(cmdFindFiles, "Find &in Files", 0),
		bind(cmdPalette, "Command Palette (&K)", tcell.KeyCtrlUnderscore),
		bind(cmdGoToLine, "Go to &Line", tcell.KeyCtrlJ),
		bind(cmdMatchBracket, "&Matching Bracket", tcell.KeyCtrlRightSq),
		bind(cmdDefinition, "Go to &Definition", 0),
		bind(cmdBack, "&Back", 0),
		bind(cmdForward, "F&orward", 0),
		bind(cmdJumpBookmark, "&Jump to Bookmark", tcell.KeyCtrlD),
		bind(cmdSetBookmark, "&Set Bookmark", tcell.KeyRune),
		bind(cmdClearBookmark, "&Clear Bookmark", tcell.KeyRune),
		bind(cmdLineStart, "Line Star&t", 0),
		bind(cmdLineEnd, "Line &End", 0),
		bind(cmdFileStart, "File St&art", 0),
		bind(cmdFileEnd, "End of Te&xt", 0),
		bind(cmdViewTop, "&Viewport Top", 0),
		bind(cmdViewBottom, "Lo&west Visible Line", 0),
	}},
	{"Browse", []command{
		bind(cmdPackageSymbols, "&Package Symbols", 0),
		bind(cmdWorkspaceSymbols, "&Workspace Symbols", 0),
		bind(cmdReferences, "Find &References", 0),
		bind(cmdReferenceResults, "Reference Resu&lts", 0),
	}},
	{"Run", []command{
		bind(cmdRun, "&Run", tcell.KeyCtrlR),
		bind(cmdDebug, "&Debug", 0),
		bind(cmdRunTerminal, "Run in &Terminal", 0),
		bind(cmdDebugTerminal, "De&bug in Terminal", 0),
		bind(cmdStop, "&Stop", tcell.KeyCtrlC),
		bind(cmdSendCtrlP, "Send Ctrl+&P", 0),
		bind(cmdArguments, "&Arguments", 0),
	}},
	{"Compile", []command{
		bind(cmdBuild, "&Build", tcell.KeyCtrlB),
		bind(cmdTarget, "Select &Target", 0),
		bind(cmdMessages, "&Messages", 0),
		bind(cmdProblems, "Live &Problems", 0),
		bind(cmdProblemDetails, "Problem &Details", tcell.KeyCtrlU),
		bind(cmdPrevError, "Pre&vious Error", 0),
		bind(cmdNextError, "&Next Error", 0),
		bind(cmdBuildAs, "Build &As", 0),
		bind(cmdDiagnostics, "Diagnostic Pane&l", 0),
	}},
	{"Debug", []command{
		bind(cmdBreak, "Toggle &Breakpoint", 0),
		bind(cmdStepIn, "Step &Into", tcell.KeyRune),
		bind(cmdNext, "Step &Over", tcell.KeyRune),
		bind(cmdStepOut, "Step O&ut", 0),
		bind(cmdStack, "&Call Stack", 0),
		bind(cmdWatch, "Add &Watch", 0),
		bind(cmdEvaluate, "&Evaluate", 0),
		bind(cmdLocals, "&Locals", 0),
	}},
	{"Options", []command{
		bind(cmdColors, "&Syntax Colors", 0),
		bind(cmdNumbers, "&Line Numbers", 0),
		bind(cmdAutoIdentifiers, "&Automatic Identifier Completion", 0),
		bind(cmdTabWidth, "&Tab Width", 0),
		bind(cmdRestart, "Restart &gopls", 0),
	}},
	{"Window", []command{
		bind(cmdNextWindow, "&Next Window", 0),
		bind(cmdPrevWindow, "&Previous Window", 0),
		bindCtrlRune(cmdWindowSelector, "&Window Selector", '.'),
		bind(cmdTile, "&Tile", 0),
		bind(cmdCascade, "C&ascade", 0),
		bind(cmdZoom, "&Maximize / Restore", 0),
		bind(cmdAdjust, "&Size / Move", 0),
		bind(cmdClose, "&Close Window", tcell.KeyCtrlW),
		bind(cmdCloseAll, "Cl&ose All", 0),
		bind(cmdScreen, "&User Screen", 0),
	}},
	{"Help", []command{
		bind(cmdHelp, "Keyboard &Help", 0),
		bind(cmdHover, "&Go Documentation", 0),
		bind(cmdAbout, "&About", 0),
	}},
}

func (m menu) mnemonic() rune { return unicode.ToLower(rune(m.name[0])) }

// Plain letters are scoped to the bookmark list opened by Ctrl+D.
func (c command) bookmarkChoice() bool {
	return c.id == cmdSetBookmark || c.id == cmdClearBookmark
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
		return commandByID(cmdJumpBookmark).shortcut() + ", " + strings.ToUpper(string(c.mnemonic))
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
	if c.id == cmdExit && a.acceptingInput() {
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
		} else if c.id == cmdExit && a.acceptingInputIn(view) {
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

func commandByID(id commandID) command {
	for _, m := range menus {
		for _, c := range m.entries {
			if c.id == id {
				return c
			}
		}
	}
	panic("unknown command: " + string(id))
}

// Input owns Ctrl+D and Ctrl+U, jobs own Ctrl+C and only paused
// source owns the plain letters for stepping.
func (a *app) ownsShortcut(c command, view string) bool {
	switch {
	case c.id == cmdJumpBookmark || c.id == cmdProblemDetails || c.bookmarkChoice():
		return !a.acceptingInputIn(view)
	case c.id == cmdClipCopy:
		return a.job == nil && a.discovery == nil
	case c.key == tcell.KeyRune && c.ctrlRune == 0:
		return a.paused != nil && view == ""
	}
	return true
}

func (a *app) shortcut(k *tcell.EventKey) commandID {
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
		if a.prompt == promptBookmarks {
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
			if c.bookmarkChoice() && a.prompt != promptBookmarks {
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
func wordMotion(id commandID) (direction int, extend bool) {
	switch id {
	case cmdWordLeft:
		return -1, false
	case cmdWordRight:
		return 1, false
	case cmdSelectWordLeft:
		return -1, true
	case cmdSelectWordRight:
		return 1, true
	}
	return 0, false
}

func boundary(id commandID) bool {
	switch id {
	case cmdLineStart, cmdLineEnd, cmdFileStart, cmdFileEnd, cmdViewTop, cmdViewBottom:
		return true
	}
	return false
}

func (d *document) firstVisible(rows int) int {
	return max(0, min(d.Row(), d.Len()-rows, max(d.top, d.Row()-rows+1)))
}

func (a *app) moveBoundary(id commandID) {
	d := a.active()
	switch id {
	case cmdLineStart:
		d.Move(d.Row(), 0)
	case cmdLineEnd:
		d.Move(d.Row(), d.Length())
	case cmdFileStart:
		d.Move(0, 0)
	case cmdFileEnd:
		d.Move(d.Len()-1, len(d.Line(d.Len()-1)))
	case cmdViewTop, cmdViewBottom:
		rows := a.pageSize() + 1
		row := d.firstVisible(rows)
		if id == cmdViewBottom {
			row += rows - 1
		}
		d.Move(row, d.Col())
	}
}

func searchNavigation(id commandID) bool {
	switch id {
	case cmdFind, cmdFindNext, cmdFindPrevious, cmdGoToLine, cmdMatchBracket:
		return true
	}
	return false
}

func (id commandID) terminalLaunch() bool { return id == cmdRunTerminal || id == cmdDebugTerminal }

// disabled returns the same explanation for menu and shortcut invocation.
func (a *app) disabled(id commandID) string {
	return a.disabledIn(id, a.view)
}

func (a *app) disabledIn(id commandID, view string) string {
	dir, extend := wordMotion(id)
	movement := dir != 0 || boundary(id)
	if id == cmdWindowSelector && view != "" {
		return "Return to source first"
	}
	if searchNavigation(id) || movement || id == cmdPalette {
		if view != "" {
			return "Return to source first"
		}
		if a.navigationSource() == nil {
			return "No source for this frame"
		}
		if a.job != nil && a.job.stopping && !movement {
			return "Stopping..."
		}
		if (id == cmdFindNext || id == cmdFindPrevious) && a.repeatSearch().query == "" {
			return "Use Find first"
		}
		if extend && a.sourceReadOnly() {
			return "Read only • cannot select text"
		}
		return ""
	}
	switch id {
	case cmdPackageSymbols, cmdWorkspaceSymbols, cmdReferences, cmdReferenceResults:
		return a.browseDisabled(id, view)
	}
	if a.lang.preview != nil {
		switch id {
		case cmdBack, cmdForward, cmdDefinition, cmdHover, cmdHelp, cmdAbout, cmdRestart, cmdExit, cmdColors, cmdNumbers, cmdAutoIdentifiers, cmdTabWidth, cmdRun, cmdDebug, cmdRunTerminal, cmdDebugTerminal, cmdBuild, cmdStop, cmdProblems, cmdMessages, cmdNextWindow, cmdPrevWindow, cmdWindowSelector:
		default:
			return "Read only • return with Esc"
		}
	}
	switch id {
	case cmdReopen:
		if len(a.closed) == 0 {
			return "No closed files in this workspace"
		}
	case cmdRestart:
		return ""
	case cmdBack:
		if len(a.lang.back) == 0 {
			return "No previous location"
		}
	case cmdForward:
		if len(a.lang.forward) == 0 {
			return "No next location"
		}
	case cmdCut, cmdClipCopy:
		if a.job != nil {
			return "Stop the current job first"
		}
		if id == cmdClipCopy && a.discovery != nil {
			return "Copy unavailable during target discovery"
		}
		if view != "" || !a.current().Selected() {
			return "Select source text first"
		}
	case cmdIndent, cmdUnindent, cmdDeleteLeft, cmdDeleteRight, cmdDeleteLine, cmdDuplicate, cmdToggleComment, cmdPrevError, cmdNextError:
		if view != "" {
			return "Focus a source window first"
		}
	case cmdPaste:
		if a.acceptingInputIn(view) {
			return ""
		}
		if view != "" {
			return "Return to the editor to paste"
		}
	case cmdJumpBookmark, cmdSetBookmark, cmdClearBookmark:
		if view != "" {
			return "Return to the editor to use bookmarks"
		}
	case cmdOrganizeImports, cmdCompletion, cmdDefinition, cmdHover:
		if (id == cmdOrganizeImports && view != "") || !goSource(a.active()) {
			return "Focus Go source"
		}
		if a.lang.inbox == nil {
			return "gopls unavailable"
		}
	case cmdProblemDetails:
		if view != "" {
			return "Return to the editor for problem details"
		}
		if a.active().currentProblem() < 0 {
			return "No problems on this line"
		}
	case cmdHelp, cmdAbout, cmdNumbers, cmdAutoIdentifiers, cmdColors, cmdTabWidth, cmdScreen, cmdExit:
		return ""
	case cmdSendCtrlP:
		if view == viewUserScreen && a.liveProgram() && a.menu >= 0 && a.menuOwner == a.inputOwner() && a.prompt == "" {
			return ""
		}
		return "Open the menu from a live terminal"
	case cmdStop:
		if a.job != nil && a.job.stopping {
			return "Stopping..."
		}
		if a.job == nil && a.discovery == nil {
			return "No program is running"
		}
		return ""
	case cmdWatch, cmdEvaluate:
		if a.paused == nil {
			return "Pause to inspect"
		}
		if view != "" {
			return "Return to source first"
		}
		if a.paused.Selected == 0 {
			return "No frame selected"
		}
		if id == cmdWatch && a.source == nil {
			if a.navigation != nil {
				return "Loading source"
			}
			return "No source for this frame"
		}
		if id == cmdWatch && len(a.watches) >= debug.MaxWatches {
			return "Remove a watch first"
		}
		return ""
	case cmdStack:
		if a.paused == nil || len(a.paused.Frames) == 0 {
			return "No paused call stack"
		}
		return ""
	case cmdLocals:
		if a.paused == nil {
			return "Pause to inspect"
		}
		return ""
	case cmdStepIn, cmdNext, cmdStepOut:
		if a.paused == nil {
			return "Pause at a breakpoint to step"
		}
		if a.paused.MissingThread {
			return "Goroutine unavailable. Continue or Stop."
		}
		return ""
	case cmdRun:
		if a.paused != nil {
			return ""
		}
	}
	if a.job != nil {
		return "Stop the current job first"
	}
	if id == cmdMessages && len(a.items) == 0 {
		return "No messages yet"
	}
	if id == cmdReload && a.current().path == "" {
		return "Save the file first"
	}
	if (id == cmdTarget || (id == cmdArguments || id == cmdBuildAs) && a.target.Dir == "") && a.current().path == "" && a.workspacePath == "" {
		return "Open a project file first"
	}
	if (id == cmdNextWindow || id == cmdPrevWindow) && len(a.windows) < 2 {
		return "Open a second file to switch windows"
	}
	if id == cmdUndo && !a.current().CanUndo() {
		return "Nothing to undo"
	}
	if id == cmdRedo && !a.current().CanRedo() {
		return "Nothing to redo"
	}
	return ""
}

func (a *app) label(c command) string {
	if c.id == cmdRun && a.paused != nil {
		return "Run / Continue"
	}
	if c.id == cmdAutoIdentifiers && a.autoIdentifiers || c.id == cmdNumbers && a.lineNumbers || c.id == cmdColors && a.highlight {
		return c.label + " ✓"
	}
	if c.id == cmdBreak && a.current().Marked(a.current().Row()+1) {
		return "Clear Breakpoint"
	}
	switch c.id {
	case cmdNew, cmdNewGraphics, cmdDrawExamples, cmdOpen, cmdQuick, cmdRecent, cmdSaveAs, cmdCopy, cmdOpenWorkspace, cmdFind, cmdReplace, cmdFindFiles, cmdPackageSymbols, cmdWorkspaceSymbols, cmdReferences, cmdReferenceResults, cmdGoToLine, cmdJumpBookmark, cmdSetBookmark, cmdClearBookmark, cmdTarget, cmdArguments, cmdBuildAs:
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

func (a *app) execute(id commandID) {
	// Help describes the underlying menu but cannot send input through it.
	if id == cmdSendCtrlP && a.topic != nil {
		return
	}
	// A footer command can arrive without a preceding keyboard event.
	a.interruptNavigation()
	a.prefix = pendingPrefix{}
	if reason := a.disabled(id); reason != "" {
		if searchNavigation(id) || id == cmdPalette || id == cmdWindowSelector {
			a.navigationFeedback(reason)
		} else {
			a.status = reason
		}
		return
	}
	a.closeMenus()
	switch id {
	case cmdNumbers, cmdAutoIdentifiers, cmdColors, cmdTabWidth, cmdAbout:
		// Display options and About leave the diagnostic preview in place.
	default:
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
	case cmdWindowSelector:
		a.dialogState = dialogState{prompt: promptID(id), navigationOwner: a.inputOwner()}
		a.filterWindows()
		return
	case cmdAbout:
		a.openAbout()
		return
	case cmdWatch, cmdEvaluate:
		a.expressionDialog(promptID(id), newWatch)
		return
	case cmdStack:
		a.dialogState = dialogState{prompt: promptStack, navigationOwner: a.inputOwner()}
		for i, f := range a.paused.Frames {
			if f.ID == a.paused.Selected {
				a.localIndex = i
			}
		}
		return
	case cmdLocals, cmdPalette:
		a.dialogState = dialogState{prompt: promptID(id), navigationOwner: a.inputOwner()}
		return
	case cmdFind, cmdGoToLine:
		a.dialogState = dialogState{prompt: promptID(id), navigationOwner: a.inputOwner(), searchOptions: a.defaults}
		return
	case cmdMatchBracket:
		origin := a.bookmark()
		if a.navigationSource().MatchBracket() {
			a.finishJump(origin)
		} else {
			a.navigationFeedback("No matching Go bracket")
		}
		return
	case cmdFindNext, cmdFindPrevious:
		s := a.repeatSearch()
		s.entire = false
		s.backward = id == cmdFindPrevious
		if err := a.findText(s, false); err != nil {
			a.showPrefixNotice(err.Error())
			if a.job == nil {
				a.status = err.Error()
			}
		}
		return
	case cmdTabWidth:
		a.dialogState = dialogState{prompt: promptID(id), tabDraft: a.tabWidth, navigationOwner: a.inputOwner()}
		return
	case cmdAutoIdentifiers:
		a.autoIdentifiers = !a.autoIdentifiers
		a.rememberOption(id)
		return
	case cmdNumbers:
		a.lineNumbers = !a.lineNumbers
		a.rememberOption(id)
		return
	case cmdRestart:
		a.startLanguage(a.lang.exe)
		a.lang.status = "Restarting gopls…"
		return
	case cmdProblemDetails:
		d := a.active()
		a.status = ""
		a.lang.version = d.snapshot.Version
		a.lang.popup = popup{details: true, docPage: docPage{doc: d.problemDetails()}}
		return
	case cmdPackageSymbols, cmdWorkspaceSymbols, cmdReferences, cmdReferenceResults:
		a.openBrowse(id)
	case cmdHover, cmdCompletion, cmdDefinition, cmdOrganizeImports:
		a.view = ""
		a.askLanguage(languageMethods[id], false)
		return
	case cmdBack, cmdForward:
		a.retrace(id == cmdForward)
		return
	case cmdHelp, cmdColors, cmdStop:
	default:
		a.lang.preview = nil
	}
	if id == cmdHelp {
		if a.view == viewHelp {
			a.closeView()
			return
		}
		a.priorView, a.priorScroll = a.view, a.scroll
		a.index = helpIndex{}
		a.view, a.scroll = viewHelp, 0
		return
	}
	// Keep the underlying view visible until a dialog succeeds. Escape
	// should return to the exact help page, output or diagnostic selection.
	switch id {
	case cmdArguments, cmdBuildAs:
		a.configureCommand(id)
		return
	case cmdBuild, cmdRun, cmdDebug, cmdRunTerminal, cmdDebugTerminal:
		if a.paused == nil {
			if a.current().path == "" && a.target.Dir == "" && a.targetOrigin == "" {
				a.pending = id
				a.prompt = promptProject
			} else {
				a.start(id, nil)
			}
			return
		}
		a.view = ""
	case cmdPrevError, cmdNextError:
		step := 1
		if id == cmdPrevError {
			step = -1
		}
		a.stepDiagnostic(step)
		return
	case cmdDiagnostics:
		a.focusPanel()
		return
	case cmdProblems:
		a.useProblems = true
		a.view = viewProblems
		return
	case cmdMessages:
		a.useProblems = false
		a.view = viewMessages
		return
	case cmdTarget:
		a.selectTarget()
		return
	case cmdReopen:
		last := a.closed[len(a.closed)-1]
		a.navigate(location{path: last.path, line: last.row + 1, reopen: &last})
		return
	case cmdOpen, cmdQuick, cmdRecent:
		a.startPicker(id)
		return
	case cmdReload:
		if a.current().dirty() {
			a.prompt = promptReload
		} else {
			a.reload()
		}
		return
	case cmdJumpBookmark, cmdSetBookmark, cmdClearBookmark:
		a.prompt = promptBookmarks
		a.bookmarkAction = id
		return
	case cmdSaveAs:
		a.prompt = promptSave
		return
	case cmdFindFiles:
		a.startFileSearch()
		return
	case cmdReplace:
		a.dialogState = dialogState{prompt: promptID(id), searchOptions: a.defaults}
		return
	case cmdNewFile:
		d := newDocument("", "")
		d.draftDir = a.fileDir(a.current())
		a.addOpened(d)
		a.pruneHistory()
		a.view, a.status = "", ""
		return
	case cmdNew, cmdNewGraphics, cmdDrawExamples, cmdCopy, cmdOpenWorkspace:
		a.prompt = promptID(id)
		return
	case cmdExit, cmdSaveAll, cmdCloseAll, cmdClose, cmdCloseWorkspace:
		if id == cmdExit && a.job != nil && a.job.preparing {
			a.job.exitAfterStop = true
			a.job.cancel()
			return
		}
		a.beginBatch(id, "")
		return
	case cmdSave:
		if a.save(a.current()) {
			a.view = ""
		}
		return
	case cmdPaste:
		a.pasteClipboard()
		return
	case cmdAdjust:
		a.beginAdjustment()
		return
	case cmdSendCtrlP:
		p := a.job.program
		a.terminalInputError(p.screen.Key(tcell.NewEventKey(tcell.KeyCtrlP, 0, 0), p.transport.Send))
		return
	case cmdScreen:
		if a.view == viewUserScreen {
			a.closeView()
		} else {
			a.view = viewUserScreen
			a.scroll = 0
		}
		return
	default:
		a.view = ""
	}
	if id == cmdStop {
		if a.job == nil {
			a.stopDiscovery()
			a.targetHint = scanStopped
			return
		}
		a.stopNavigation()
		a.job.execution = cursorState{}
		a.source, a.paused = nil, nil
		a.job.stopping = true
		a.validateInput()
		a.job.cancel()
		a.status = "Stopping..."
		return
	}
	if a.paused != nil && (id == cmdRun || id == cmdStepIn || id == cmdNext || id == cmdStepOut) {
		command := debug.Continue
		switch id {
		case cmdNext:
			command = debug.StepOver
		case cmdStepIn:
			command = debug.StepInto
		case cmdStepOut:
			command = debug.StepOut
		}
		a.stopNavigation()
		a.job.running = command != debug.Continue
		if a.job.program != nil {
			a.leaveProgram()
			a.job.program.screen.Resume()
			a.job.program.transport.ResumeInput(a.paused.Pause)
			a.job.running = true
			a.view = viewUserScreen
		}
		a.job.execution = cursorState{}
		a.job.commands <- command
		a.paused = nil
		a.source = nil
		a.validateInput()
		a.status = "Running"
		return
	}
	switch id {
	case cmdIndent, cmdUnindent:
		a.status = ""
		a.current().Indent(id == cmdUnindent)
	case cmdDeleteLeft:
		a.status = ""
		a.current().DeleteWord(-1)
	case cmdDeleteRight:
		a.status = ""
		a.current().DeleteWord(1)
	case cmdDeleteLine:
		a.status = ""
		a.current().DeleteLines()
	case cmdToggleComment:
		a.status = ""
		a.current().ToggleComment()
	case cmdDuplicate:
		a.status = ""
		a.current().Duplicate()
	case cmdSelectAll:
		d := a.current()
		d.Move(d.Len()-1, len(d.Line(d.Len()-1)))
		d.SelectFrom(editor.Position{})
	case cmdCut, cmdClipCopy:
		a.copySelection(id == cmdCut)
	case cmdTile, cmdCascade:
		a.layout = layout{tiled: id == cmdTile}
		a.status = ""
	case cmdZoom:
		a.maximized = !a.maximized
		a.status = ""
	case cmdNextWindow:
		a.cycle(1)
		a.status = ""
	case cmdPrevWindow:
		a.cycle(-1)
		a.status = ""
	case cmdUndo:
		a.current().Undo()
	case cmdRedo:
		a.current().Redo()
	case cmdFormat:
		d := a.current()
		digits, points := a.bookmarkDigits(d), d.BreakpointCount()
		if err := d.Format(); err != nil {
			a.messages(err.Error())
		} else {
			a.status = "Formatted"
			a.replacementStatus("Formatted", d, digits, points)
		}
	case cmdBreak:
		a.current().ToggleBreakpoint()
		if a.current().Marked(a.current().Row() + 1) {
			a.status = breakpointSet
		} else {
			a.status = "Breakpoint cleared"
		}
	case cmdColors:
		a.highlight = !a.highlight
		a.rememberOption(id)
		if !a.highlight {
			a.parsing.stop()
		}
	}
}

package ide

import (
	"cmp"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

const argumentsGuide = `Enter arguments for Run and Delve for this command only. Separate values with spaces. Use single or double quotes for spaces and "" for an empty argument. A backslash quotes the next character outside single quotes. No shell expansion.

Example: --name "Ada Lovelace" "" *

Enter confirms without running. Ctrl+U then Enter clears. Esc keeps the previous arguments. Leaving the workspace forgets them.`

// Look up effects by catalog ID. Labels, keys and availability come from
// the live command so a topic cannot advertise a different binding.
var effects = map[string]string{
	"viewBottom":      "Move to the last visible line, keeping the column where possible.",
	"viewTop":         "Move to the first visible line, keeping the column where possible.",
	"fileEnd":         "Go to End of File",
	"fileStart":       "Go to File Start",
	"lineEnd":         "Go to Line End",
	"lineStart":       "Go to Line Start",
	"new":             "Create a module in a new directory and select it for Build and Run.",
	"newFile":         "Open a blank editor. Choose a file name on the first save.",
	"open":            "Open a file or folder. Ctrl+B browses a typed folder. Browse needs a path. Ctrl+Y or ▼ in Path recalls successful typed paths from this session. Tab to the list and type the start of a name, matching case. Pause for a second to start over. With an empty path, Backspace or [../] goes up. The line below the list shows the selected path and, when space permits, size and modification time. Enter or double-click opens the selection. Return to Path to use the typed value. Ctrl+U clears the path.",
	"quick":           "Type letters in order to find a file in this module. Enter or double-click opens the selected file.",
	"recent":          "Enter or double-click opens a recent file or project. Delete removes only its history entry.",
	"save":            "Write this file, checking for changes on disk. An unnamed file needs a path.",
	"saveAs":          "Write to an unused path and continue editing there. The original stays on disk.",
	"copy":            "Write an LF copy at an unused path. Keep editing the original.",
	"reload":          "Read the file from disk. In the confirmation dialog, R immediately replaces unsaved text. Enter initially cancels. C saves a copy instead.",
	"saveAll":         "Save modified files in turn. Completed saves stand if you cancel or a save fails.",
	"closeAll":        "Review unsaved files before closing all windows. Esc during review keeps the windows open.",
	"openWorkspace":   "Review unsaved files and switch to the layout for another directory or file.",
	"closeWorkspace":  "Review edits, save the layout and return to a blank editor.",
	"reopen":          "Restore the last closed file and position. Discarded edits stay discarded.",
	"exit":            "Review unsaved files and save this workspace layout before quitting.",
	"undo":            "Reverse the last edit in this window.",
	"redo":            "Reapply the last edit undone in this window.",
	"organizeImports": "Ask gopls to add missing imports and remove unused ones in this Go file. Esc cancels. Undo reverses the whole change. No files are saved or packages installed.",
	"format":          "Format Go source in one edit. Changed text clears breakpoints.",
	"cut":             "Copy the selection and remove it in one edit.",
	"clipCopy":        "Copy the selection without changing the file. During a job Ctrl+C stops it.",
	"paste":           "Insert clipboard text at the cursor or replace the selection.",
	"selectAll":       "Select the entire document.",
	"completion":      "Ask gopls for suggestions. Ctrl+P, ? shows documentation and Enter accepts the selection.",
	"wordLeft":        "Skip separators and move to the start of the previous word.",
	"wordRight":       "Skip separators and move to the end of the next word.",
	"selectWordLeft":  "Extend or shrink the selection toward the previous word.",
	"selectWordRight": "Extend or shrink the selection toward the next word.",
	"deleteLeft":      "Delete the selection or delete back to the previous word boundary.",
	"deleteRight":     "Delete the selection or delete through the next word boundary.",
	"deleteLine":      "Remove the current line or all lines touched by the selection.",
	"duplicate":       "Copy selected text after itself or duplicate this line below. The clipboard stays unchanged.",
	"indent":          "Add a tab to each selected line. With no selection Tab inserts a tab.",
	"toggleComment":   "Add // after indentation on this line or selected lines. If every nonblank line starts with //, remove one layer instead. Skip blank lines and a last line selected only up to column one. Undo once for the whole change.",
	"unindent":        "Remove one leading tab or up to four spaces from each selected line. With no selection, remove a tab just before the cursor or unindent the current line.",
	"palette":         "Type a command, menu path or shortcut. Use ↑↓ to select a match. At the end of the query, → fills the name without running it. Enter runs the selection. Ctrl+U clears the query. Esc returns to source.",
	"find":            "Find literal text. Ctrl+L repeats once. Ctrl+Q then period repeats forward and comma backward in the last valid scope.",
	"findPrevious":    "Repeat backward in the last scope, wrapping once.",
	"findFiles":       "Search UTF-8 text in go.work members, the module or folder. Unsaved text wins. Tab to Options for C Case and W Whole words. Ctrl+R resets, Up recalls text, Down opens history. After a search, Tab out of the field and press P for Previous results. Esc cancels. Hidden entries, symlinks, vendor and node_modules are excluded. Limits: 2 MiB per file, 10,000 files, 50,000 entries and 1,000 results.",
	"findNext":        "Repeat forward in the last scope, wrapping once.",
	"replace":         "Tab to New text. OK replaces one match. From New text, press Tab then L for Change All.",
	"goToLine":        "Enter a line number to jump to its first column, including unsaved lines.",
	"definition":      "Open the definition or preview library code. Esc cancels a pending lookup.",
	"back":            "Return to the previous source position and selection.",
	"forward":         "Revisit a source position after going back.",
	"jumpBookmark":    "Choose a digit to jump to a marked line in an open window.",
	"setBookmark":     "Choose a digit for this line. Moving a used digit needs confirmation.",
	"clearBookmark":   "Choose a digit to clear, then confirm with Enter.",
	"matchBracket":    "Jump to the partner of the Go delimiter under the cursor or immediately before it.",
	"run":             "Save relevant edits, build and run the selected command. Breakpoints start Delve. When paused, continue execution.",
	"stop":            "Cancel discovery, building, running or debugging.",
	"build":           "Save relevant edits and compile the selected command without running it.",
	"arguments":       argumentsGuide,
	"buildAs":         "Save relevant edits and build an executable without launching it. Relative paths start in the selected package directory. Ctrl+U clears the proposed name. Existing files require confirmation. Esc cancels. Ctrl+C stops a build. Run always builds a fresh program.",
	"messages":        "Show the last messages and use this list for error navigation. Enter jumps to a source location.",
	"target":          "Choose the command to build and run. Selecting a target resumes a pending build or run.",
	"problems":        "Show live diagnostics for open files and use them for error navigation. Enter jumps to source. Underlines mark the affected text. The gutter shows ! when the underline cannot be seen.",
	"problemDetails":  "Read all diagnostics for this line. Scroll with arrows or Page Up and Page Down.",
	"prevError":       "Jump to the previous usable location in Messages or Live Problems, wrapping at the start.",
	"nextError":       "Jump to the next usable location in Messages or Live Problems, wrapping at the end.",
	"diagnostics":     "Keep Messages or Live Problems below the editor. " + diagnosticGuide,
	"break":           "Set or clear a breakpoint on this line for debugging. The gutter shows ● at a breakpoint and ▶ where execution paused.",
	"locals":          "Read the values supplied by Delve for this stop. Use ↑↓, PgUp/PgDn or Home and End to select a variable. Scroll a long row with ←→. Esc returns to the pause. Ctrl+C stops the program.",
	"stepIn":          "Advance execution into a call and show the next stop.",
	"next":            "Execute this line, stepping over calls, and show the next stop.",
	"tabWidth":        "Choose 2, 4 or 8 columns with the arrows or digits. The sample shows one tab. Reset selects the default of 4. Apply changes all source windows and previews for this session. Esc cancels. Source text and indentation commands stay unchanged.",
	"numbers":         "Line numbers start on in every window and preview. Hide them for this session to highlight the divider at the cursor line instead.",
	"colors":          "Toggle Go syntax colors and highlighting of the partner of the bracket under the cursor.",
	"restart":         "Ctrl+P, O, G restarts gopls. The server receives the latest open text, including unsaved edits.",
	"windowSelector":  "Type letters in order to filter window names. Ctrl+U clears the filter. Press 1–9 to focus a matching window by its original number, or use ↑↓ and Enter. Esc cancels.",
	"nextWindow":      "Focus the next file in opening order. Keep the build target.",
	"prevWindow":      "Focus the previous file in opening order. Keep the build target.",
	"tile":            "Arrange windows side by side, replacing manual adjustments.",
	"cascade":         "Overlap windows in opening order, replacing manual adjustments.",
	"zoom":            "Expand the active window or restore the previous layout.",
	"adjust":          "Move with arrows or resize with Shift and arrows. Enter accepts and Esc cancels.",
	"close":           "Close this window after reviewing any unsaved changes.",
	"screen":          "Show or hide program output. During a run Enter sends a line of input.",
	"help":            "Open the shortcut list. Press / there to look up a command. ? in a menu or Ctrl+P, ? in a dialog explains the current action.",
	"hover":           "Read Go documentation for the symbol or call at the cursor.",

	"packageSymbols":   "Filter declarations in the current Go package by name, including unsaved changes.",
	"workspaceSymbols": "Search Go symbols across the workspace. Type part of a name to narrow the matches.",
	"references":       "Find uses of the symbol at the cursor. Browse → Reference Results recalls the list after a jump.",
	"referenceResults": "Return to the last reference list. Run Find References again to refresh stale results.",
}

func (a *app) commandEffect(id string) string {
	if id == "run" && a.paused != nil {
		return "Continue execution until the next stop or program exit."
	}
	return effects[id]
}

// Keep the underlying input owner intact, even across a second ?.
func (a *app) openContext() {
	if a.interruptNavigation() && a.prompt == "fileResults" {
		a.problem = ""
	}
	a.topic = &contextHelp{}
}

// Destination order matches the form's tab stops.
func (a *app) destinations() []accessLabel {
	if a.history != nil {
		return nil
	}
	var labels []string
	switch a.prompt {
	case "find", "replace":
		labels = []string{"&Text"}
		if a.prompt == "replace" {
			labels = append(labels, "&New")
		}
		labels = append(labels, "&Options", "&Direction", "&Scope", "O&rigin")
	case "findFiles":
		if a.pending != "findFiles" {
			labels = []string{"&Text", "&Options"}
		}
	case "open":
		labels = []string{"&Path", "&Files"}
	case "packageSymbols", "workspaceSymbols":
		labels = []string{"&Filter", "&Symbols"}
	case "references", "referenceResults":
		labels = []string{"&Results"}
	case "windowSelector":
		labels = []string{"&Filter", "&Windows"}
	case "palette":
		labels = []string{"&Search", "&Matches"}
	case "quick":
		labels = []string{"&Find", "&Project files"}
	}
	var out []accessLabel
	for _, label := range labels {
		out = append(out, markedLabel(label))
	}
	return out
}

type contextHelp struct {
	lookup      *commandLookup
	explanation string
	index       helpIndex
	family      tcell.Key
	formState
	priorFocus    int
	shortcuts     bool
	scroll, prior int
}

func (a *app) decisionHelp(text string) string {
	d := a.dialogDocument()
	return "File: " + cmp.Or(d.path, d.name()) + "\n\n" + text
}

func (a *app) helpTopic() (string, string) {
	title, body := a.helpContent()
	if a.prompt != "" && a.history == nil && a.problem != "" {
		body = "! " + a.problem + "\n\n" + body
	}
	if a.localNav {
		for _, d := range a.destinations() {
			body += "\n" + strings.ToUpper(string(d.key)) + " " + d.label
		}
	}
	return title, body
}

const inspectionGuide = "Ctrl+F Find   Ctrl+J Go to Line   Ctrl+] Matching Bracket\nRead only. Search just this source. Ctrl+L finds once. Ctrl+Q then comma or period starts repeat. Use ↑ or ↓ to reverse or continue."

func (a *app) helpContent() (string, string) {
	if a.topic != nil && a.topic.explanation != "" {
		return "Explain", a.topic.explanation
	}
	if a.topic != nil && a.topic.family != 0 {
		return keyName(a.topic.family), a.prefixHelp(a.topic.family)
	}
	if l := a.history; l != nil {
		return "History", "Selected: " + l.row(*l.index, math.MaxInt) + "\n\nUse arrows or PgUp/PgDn to select an entry. Enter or a double-click copies it to the field for editing. Esc returns to your draft."
	}
	id := a.prompt
	menu := a.menu >= 0 && id == "" && a.draft == nil
	if menu {
		m := a.activeMenu()
		if a.item == headingOnly {
			return "Menu bar", m.name + " selected. Type a heading letter or use Left and Right. Home and End select the first and last headings. Enter or Down opens the first item. Up opens the last.\n\nInside a menu, letters choose local commands. Right opens ► or the next heading. Left returns from a submenu or opens the previous heading. Esc backs out one level. Ctrl+P closes all menus."
		}
		if a.item >= len(m.commands) {
			d := a.windows[a.item-len(m.commands)]
			text := cmp.Or(d.path, d.name()) + "\n\nEnter focuses this window without changing the build target."
			if a.job != nil {
				text = "Stop the current job first.\n" + cmp.Or(d.path, d.name())
			}
			return "Window", text
		}
		c := m.commands[a.item]
		if c.child != nil {
			return c.label, m.name + " → " + c.label + "\n" + c.menuKeys() + "\n\nEnter, Right or a click opens this submenu. Choose an underlined letter there. Left or Esc returns to this row."
		}
		id = c.id
	} else {
		switch id {
		case "":
			if a.draft != nil {
				id = "adjust"
				break
			}
			switch {
			case a.lang.popup.visible():
				return "Details", "Esc returns to source. Use arrows to scroll and Tab to select links."
			case a.acceptingInput():
				return a.view, "Enter sends a line. Ctrl+D on an empty line ends input. Ctrl+C stops. Esc returns to source. Use File → Exit during input."
			case a.view == "User Screen":
				return a.view, "Use arrows to scroll output. Enter or Esc returns to source."
			case a.diagnosticList():
				return a.view, diagnosticGuide
			case a.view != "":
				return a.view, "Use arrows to navigate and Esc to return."
			case a.paused != nil:
				controls := "I Step Into   O Step Over\nCtrl+R Continue   Ctrl+C Stop\nCtrl+Q, U User Screen\n" + commandByID("locals").menuKeys() + " Locals"
				if a.source == nil {
					return "Paused", controls + "\n\nNo source for this frame. Navigation is unavailable."
				}
				return "Paused", controls + "\n\n" + inspectionGuide + "\n▶ stays on the execution line."
			case a.lang.preview != nil:
				return "Read only", inspectionGuide + "\nEsc returns from the preview. Ctrl+Q then arrows moves by word or switches available windows."
			case a.job != nil:
				return "Read only", "Ctrl+C Stop   Ctrl+Q, U User Screen\n\n" + inspectionGuide
			default:
				return "Editor", "Ctrl+P Menu   Ctrl+K Actions   Ctrl+Q Navigation\nCtrl+R Run   Ctrl+B Build\n? Keyboard Help   Esc Back"
			}
		case "save":
			if a.parent != nil {
				return "Save As", "Choose a new file to save this draft and continue closing. Esc returns to the unsaved changes decision."
			}
			id = "saveAs"
		case "bookmarks":
			if a.bookmarkConfirm {
				return a.bookmarkVerb() + " Bookmark", "Enter confirms the change. Esc returns to the same slot without changing the bookmark."
			}
			id = a.bookmarkAction
		case "windowSelector":
			text := effects[id]
			if len(a.windowRows) > 0 {
				d := a.windows[a.windowRows[a.windowIndex]]
				text = "Selected: " + cmp.Or(d.path, d.name()) + "\n\n" + text
			}
			return commandByID(id).label, text
		case "replaceExecutable":
			return "Replace Executable", a.executable.Path + "\n\nR builds and replaces this file only on success. Enter on Cancel or Esc returns to Build As."
		case "discard":
			return prompts[id].title, a.decisionHelp("S saves this file. D marks it for discard. Esc cancels the review and keeps pending edits. Earlier saves stand.")
		case "endings":
			return prompts[id].title, a.decisionHelp("L saves all lines as LF. W saves as CRLF. C writes a separate copy. Esc keeps the edits unsaved.")
		case "project":
			return prompts[id].title, "Choose a new directory under an existing parent to save this program as a module and resume the pending command. Esc keeps the draft."
		case "find", "replace":
			scope := "Select text before opening to limit the scope."
			if a.sourceReadOnly() {
				scope = "Read only • Current file only. Selected text and All open files are unavailable. Search again after a new pause or preview."
			}
			text := scope + "\n\nTab and Shift+Tab move between fields, panels and buttons. In a field, Up recalls text, Down opens history and Esc restores the draft. Only the active panel shows its letter shortcuts. Use those letters or the arrows. Space toggles a checkbox. Enter runs the focused button or OK. Esc cancels. Ctrl+R resets options.\n\nFrom cursor wraps once. Entire scope starts at the first match forward or last backward. Ctrl+L repeats once. Ctrl+Q then period repeats forward and comma backward."
			if id == "replace" {
				text += "\n\nTab to New text. Empty deletes. In history, Delete clears the field and quoted entries insert literal text. OK replaces one. From New text, press Tab then L for Change All. Across files you confirm before applying. Prompt on replace reviews each match."
			}
			return prompts[id].title, text
		case "packageSymbols", "workspaceSymbols", "references", "referenceResults":
			text := effects[id] + "\n\n↑↓ and PgUp/PgDn select a row. Enter opens the location. Esc cancels."
			if selected := a.browseSelection(); selected != "" {
				text += "\n\n" + selected
			}
			return commandByID(id).label, text
		case "scanning":
			return "Find in Files", "Esc cancels the scan and keeps earlier results."
		case "fileResults":
			text := "Open needs a match. ↑↓ and PgUp/PgDn select a match. Enter or a double-click opens the current source after checking the line. S starts another search. From source use Ctrl+Q, I then Tab, P to return. Esc closes without saving."
			if a.files != nil {
				text = fmt.Sprintf("Find: %q\n\n%s", a.files.query, text)
			}
			if r := a.files; r != nil && len(r.hits) > 0 {
				hit := r.hits[r.index]
				text = fmt.Sprintf("Selected: %s:%d:%d\n\n%s", hit.path, hit.start.Row+1, hit.start.Col+1, text)
			}
			return "Find in Files", text
		case "reviewReplace":
			change := ""
			if r := a.review; r != nil && len(r.pending) > 0 {
				change = replacementSummary(r.pending[0].hit.Text, string(a.newText.input), math.MaxInt) + "\n\n"
			}
			return "Confirm Replacement", change + "R replaces this match. S skips it. A applies the remaining changes, after confirmation across files. Esc stops now and keeps accepted edits. Undo each R separately and undo All Remaining once per changed window. Nothing is saved."
		case "confirmReplace":
			change := strings.Join(a.previewChange(math.MaxInt), "\n")
			if a.previewIndex < len(a.preview) {
				d := a.preview[a.previewIndex].doc
				change = "File: " + cmp.Or(d.path, d.name()) + "\n" + change
			}
			return "Replace All", change + fmt.Sprintf("\nFind: %q\n\n", a.searchOptions.query) + "Enter applies the listed changes in memory. Delete removes the matches. Quoted text is literal. Esc cancels. Undo separately in each window."
		}
	}
	c := commandByID(id)
	keys := a.shortcutList(c, " / ")
	text := keys + "\n\n" + a.commandEffect(id)
	if searchNavigation(id) && a.sourceReadOnly() && a.navigationSource() != nil && a.view == "" {
		text += "\n\nRead only • Current file only. Navigation leaves execution and editor jump history unchanged."
	}
	if tool, ok := toolHints[id]; ok {
		text += "\n" + tool.invocation + "\n" + tool.scope
	}
	if id == "buildAs" && a.lastExport != "" {
		text += "\n\nLast executable built in this workspace\n" + a.lastExport
	}
	if id == "run" || id == "target" || id == "build" || id == "arguments" || id == "buildAs" {
		text += "\n\n" + a.targetHelp()
	}
	if !menu && id == "reload" {
		text = a.decisionHelp(text)
	}
	if p := a.picker; !menu && p != nil && a.results == nil && len(p.rows) > 0 && (id != "open" || len(a.input) == 0 || p.useRow) {
		name := p.rows[p.index].Path
		if id == "target" {
			name = p.targets[p.index].Dir
		} else if !filepath.IsAbs(name) {
			name = filepath.Join(p.root, name)
		}
		text = "Selected: " + name + "\n\n" + text
	}
	if !menu && a.picker != nil && a.results == nil && len(a.picker.rows) == 0 {
		if id == "open" {
			text += "\nThere are no entries to select. Type a path to open it."
		} else {
			text += "\nThere are no rows to select."
		}
	}
	if menu {
		path := menus[a.menu].name
		if a.menuParent != nil {
			path += " → " + a.activeMenu().name
		}
		text = path + " → " + a.label(c) + "\n" + text
		if route := c.menuKeys(); route != keys {
			text += "\n\n" + route
		}
		if reason := a.disabled(id); reason != "" {
			text = "Unavailable • " + reason + "\n\n" + text
		}
	}
	return a.label(c), text
}

// Keyboard and footer requests explain the surface that had focus before
// Ctrl+P. Once the menu selection moves, the menu itself owns help.
func (a *app) contextualHelp() {
	if a.topic != nil {
		a.topic.openShortcuts()
		return
	}
	if a.menu >= 0 && a.menuOrigin {
		a.closeMenus()
	}
	if a.prompt == "" && a.menu < 0 {
		p := &a.lang.popup
		if len(p.items) > 0 {
			if p.doc == "" {
				p.docPage = newDocPage(completionHelp(p.items[p.index]), true)
			}
			return
		}
	}
	a.localNav = len(a.destinations()) > 0
	a.openContext()
}

func (a *app) contextKey(k *tcell.EventKey) bool {
	h := a.topic
	question := k.Key() == tcell.KeyRune && k.Rune() == '?' && k.Modifiers()&^tcell.ModShift == 0
	if h == nil {
		if a.localNav {
			if question {
				a.contextualHelp()
				return true
			}
			a.localNav = false
			if f, ok := a.activeForm(); ok && k.Modifiers()&^tcell.ModShift == 0 && k.Key() == tcell.KeyRune {
				for i, d := range a.destinations() {
					if d.key == unicode.ToLower(k.Rune()) {
						f.move(i)
						break
					}
				}
			}
			return true
		}
		if (a.prompt != "" || a.draft != nil) && k.Key() == tcell.KeyCtrlP {
			a.localNav = true
			return true
		}
		if question && a.menu >= 0 {
			a.contextualHelp()
			return true
		}
		return false
	}
	if h.shortcuts && h.lookup == nil {
		if !h.index.open && lookupKey(k) {
			h.lookup = &commandLookup{}
			return true
		}
		w, _ := a.screen.Size()
		if h.index.handle(k.Key(), &h.scroll, a.shortcutRows(max(40, w))) {
			return true
		}
	}
	if question && h.lookup == nil {
		h.openShortcuts()
		return true
	}
	if !a.contextForm().handle(k) {
		a.backFromHelp()
	}
	return true
}

func (h *contextHelp) openShortcuts() {
	if !h.shortcuts {
		h.index = helpIndex{}
		h.shortcuts = true
		h.prior, h.priorFocus = h.scroll, h.focus
		h.scroll, h.focus = 0, 0
	}
}

func (a *app) backFromHelp() {
	h := a.topic
	if h.shortcuts {
		if h.lookup != nil {
			h.lookup, h.focus = nil, 0
			return
		}
		h.shortcuts = false
		h.scroll, h.focus = h.prior, h.priorFocus
		return
	}
	a.topic = nil
}

func (a *app) shortcutRows(w int) []string {
	width := overlayWidth(w) - 4
	var rows []string
	if f, ok := a.activeForm(); ok {
		for _, h := range f.hints() {
			binding := h.key + " " + h.label
			last := len(rows) - 1
			if last >= 0 && widthOf(rows[last]+"  "+binding) <= width {
				rows[last] += "  " + binding
			} else {
				rows = append(rows, binding)
			}
		}
	}
	return append(rows, a.helpRows(w)...)
}

func (a *app) contextForm() form {
	w, height := a.screen.Size()
	w = max(40, w)
	h := a.topic
	if h.lookup != nil {
		return a.lookupForm(w, height)
	}
	page := max(1, height-6)
	title, body := a.helpTopic()
	var rows []string
	for _, line := range strings.Split(body, "\n") {
		sep := " "
		if filepath.IsAbs(line) {
			sep = "/"
		}
		rows = append(rows, wrapText(line, overlayWidth(w)-4, sep)...)
	}
	f := form{formState: &h.formState, width: overlayWidth(w), buttons: []formButton{{markedLabel("&Back"), a.backFromHelp}}}
	if h.shortcuts {
		title = "Shortcuts"
		h.index.resize(w, &h.scroll, a.shortcutRows)
		if h.index.open {
			f.title = "Index"
			f.lines = h.index.list(page)
			f.buttons[0].run = func() { h.index.open = false }
			return f
		}
		rows = a.shortcutRows(w)
	} else {
		f.buttons = append(f.buttons, formButton{markedLabel("&Shortcuts"), h.openShortcuts})
	}
	f.title = "Help • " + title
	h.scroll = max(0, min(h.scroll, len(rows)-page))
	end := min(len(rows), h.scroll+page)
	f.lines = rows[h.scroll:end]
	if len(rows) > page {
		f.lines = append(f.lines, fmt.Sprintf("%d–%d / %d", h.scroll+1, end, len(rows)))
	}
	f.shortcut = func(key tcell.Key) bool {
		switch key {
		case tcell.KeyHome, tcell.KeyEnd, tcell.KeyUp, tcell.KeyDown, tcell.KeyPgUp, tcell.KeyPgDn:
			h.scroll = listIndex(key, h.scroll, page, len(rows)-page+1)
			return true
		}
		return false
	}
	return f
}

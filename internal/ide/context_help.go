package ide

import (
	"cmp"
	"fmt"
	"math"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Look up effects by catalog ID. Labels, keys and availability come from
// the live command so a topic cannot advertise a different binding.
var effects = map[string]string{
	"new":             "Create a module in a new directory and select it for Build and Run.",
	"newFile":         "Create an empty file at an unused path and open a new window.",
	"open":            "Open a file or folder. F4 browses a typed folder. Browse needs a path. F2 or ▼ in Path recalls successful typed paths from this session. Tab to the list and type the start of a name, matching case. Pause for a second to start over. With an empty path, Backspace or [../] goes up. The line below the list shows the selected path and, when space permits, size and modification time. Enter or double-click opens the selection. Return to Path to use the typed value. Ctrl+U clears the path.",
	"quick":           "Type letters in order to find a file in this module. Enter or double-click opens the selected file.",
	"recent":          "Enter or double-click opens a recent file or project. Delete removes only its history entry.",
	"save":            "Write this file, checking for changes on disk. An unnamed file needs a path.",
	"saveAs":          "Write to an unused path and continue editing there. The original stays on disk.",
	"copy":            "Write an LF copy at an unused path. Keep editing the original.",
	"reload":          "Read the file from disk. In the confirmation dialog, R immediately replaces unsaved text. Enter initially cancels. C saves a copy instead.",
	"saveAll":         "Save modified files in turn. Completed saves stand if you cancel or a save fails.",
	"closeAll":        "Review unsaved files before closing all windows. Esc during review keeps the windows open.",
	"openWorkspace":   "Review unsaved files and switch to the layout for another directory or file.",
	"closeWorkspace":  "Save the current layout and return to scratch after reviewing edits.",
	"reopen":          "Restore the last closed file and position. Discarded edits stay discarded.",
	"exit":            "Review unsaved files and save this workspace layout before quitting.",
	"undo":            "Reverse the last edit in this window.",
	"redo":            "Reapply the last edit undone in this window.",
	"format":          "Format Go source in one edit. Changed text clears breakpoints.",
	"cut":             "Copy the selection and remove it in one edit.",
	"clipCopy":        "Copy the selection without changing the file. During a job Ctrl+C stops it.",
	"paste":           "Insert clipboard text at the cursor or replace the selection.",
	"selectAll":       "Select the entire document.",
	"completion":      "Ask gopls for suggestions. F1 shows documentation and Enter accepts the selection.",
	"wordLeft":        "Skip separators and move to the start of the previous word.",
	"wordRight":       "Skip separators and move to the end of the next word.",
	"selectWordLeft":  "Extend or shrink the selection toward the previous word.",
	"selectWordRight": "Extend or shrink the selection toward the next word.",
	"deleteLeft":      "Delete the selection or delete back to the previous word boundary.",
	"deleteRight":     "Delete the selection or delete through the next word boundary.",
	"deleteLine":      "Remove the current line or all lines touched by the selection.",
	"duplicate":       "Copy selected text after itself or duplicate this line below. The clipboard stays unchanged.",
	"indent":          "Add a tab to each selected line. With no selection Tab inserts a tab.",
	"unindent":        "Remove one leading tab or up to four spaces from each selected line. With no selection, remove a tab just before the cursor or unindent the current line.",
	"find":            "Find literal text. Ctrl+L or Ctrl+F7 repeats forward and Shift+F11 backward in the last valid scope.",
	"findPrevious":    "Repeat backward in the last scope, wrapping once.",
	"findFiles":       "Search UTF-8 text in go.work members, the module or folder. Unsaved text wins. F2 toggles case, F3 whole words, F6 resets, Up recalls text, Down opens history. After a search, press F5 or Tab out of the field and press P for Previous results. Esc cancels. Hidden entries, symlinks, vendor and node_modules are excluded. Limits: 2 MiB per file, 10,000 files, 50,000 entries and 1,000 results.",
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
	"messages":        "Show the last messages and use this list for error navigation. Enter jumps to a source location.",
	"target":          "Choose the command to build and run. Selecting a target resumes a pending build or run.",
	"problems":        "Show live diagnostics for open files and use them for error navigation. Enter jumps to source.",
	"problemDetails":  "Read all diagnostics for this line. Scroll with arrows or Page Up and Page Down.",
	"prevError":       "Jump to the previous usable location in Messages or Live Problems, wrapping at the start.",
	"nextError":       "Jump to the next usable location in Messages or Live Problems, wrapping at the end.",
	"break":           "Set or clear a breakpoint on this line for debugging.",
	"stepIn":          "Advance execution into a call and show the next stop.",
	"next":            "Execute this line, stepping over calls, and show the next stop.",
	"numbers":         "Show or hide line numbers in all windows and previews for this session.",
	"colors":          "Toggle syntax highlighting without changing the text.",
	"restart":         "Restart gopls with Ctrl+P, O, G or F10, O, G. Alt+G also works when delivered. The server receives the latest open text, including unsaved edits.",
	"nextWindow":      "Focus the next file in opening order. Keep the build target.",
	"prevWindow":      "Focus the previous file in opening order. Keep the build target.",
	"tile":            "Arrange windows side by side, replacing manual adjustments.",
	"cascade":         "Overlap windows in opening order, replacing manual adjustments.",
	"zoom":            "Expand the active window or restore the previous layout.",
	"adjust":          "Move with arrows or resize with Shift and arrows. Enter accepts and Esc cancels.",
	"close":           "Close this window after reviewing any unsaved changes.",
	"screen":          "Show or hide program output. During a run Enter sends a line of input.",
	"help":            "Open the shortcut list. F1 in a menu or dialog explains the current action.",
	"hover":           "Read Go documentation for the symbol or call at the cursor.",
}

// Keep the underlying input owner intact, even across a second F1.
type contextHelp struct {
	family tcell.Key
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
	return title, body
}

func (a *app) helpContent() (string, string) {
	if a.topic != nil && a.topic.family != 0 {
		return keyName(a.topic.family), a.prefixHelp(a.topic.family)
	}
	if l := a.history; l != nil {
		return "History", "Selected: " + l.row(*l.index, math.MaxInt) + "\n\nUse arrows or PgUp/PgDn to select an entry. Enter or a double-click copies it to the field for editing. Esc returns to your draft."
	}
	id := a.prompt
	menu := a.menu >= 0 && id == "" && a.draft == nil
	if menu {
		m := menus[a.menu]
		if a.item == headingOnly {
			return "Menu bar", m.name + " selected. Type a heading letter or use Left and Right. Home and End select the first and last headings. Enter or Down opens the first item. Up opens the last.\n\nInside a menu, letters choose local commands. Esc backs out one level. F10 or Ctrl+P closes all menus."
		}
		if a.item >= len(m.commands) {
			d := a.windows[a.item-len(m.commands)]
			text := cmp.Or(d.path, d.name()) + "\n\nEnter focuses this window without changing the build target."
			if a.job != nil {
				text = "Stop the current job first.\n" + cmp.Or(d.path, d.name())
			}
			return "Window", text
		}
		id = m.commands[a.item].id
	} else {
		switch id {
		case "":
			id = "adjust"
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
		case "discard":
			return prompts[id].title, a.decisionHelp("S saves this file. D marks it for discard. Esc cancels the review and keeps pending edits. Earlier saves stand.")
		case "endings":
			return prompts[id].title, a.decisionHelp("L saves all lines as LF. W saves as CRLF. C writes a separate copy. Esc keeps the edits unsaved.")
		case "project":
			return prompts[id].title, "Choose a new directory under an existing parent to save this program as a module and resume the pending command. Esc keeps the draft."
		case "find", "replace":
			text := "Tab and Shift+Tab move between fields, panels and buttons. In a field, Up recalls text, Down opens history and Esc restores the draft. Only the active panel shows its letter shortcuts. Use those letters or the arrows. Space toggles a checkbox. Enter runs the focused button or OK. Esc cancels. Ctrl+R or F6 resets options.\n\nSelect text before opening to limit the scope. From cursor wraps once. Entire scope starts at the first match forward or last backward. Ctrl+L or Ctrl+F7 repeats forward and Shift+F11 backward."
			if id == "replace" {
				text += "\n\nTab to New text. Empty deletes. In history, Delete clears the field and quoted entries insert literal text. OK replaces one. From New text, press Tab then L for Change All. Across files you confirm before applying. Prompt on replace reviews each match."
			}
			return prompts[id].title, text
		case "scanning":
			return "Find in Files", "Esc cancels the scan and keeps earlier results."
		case "fileResults":
			text := "Open needs a match. ↑↓ and PgUp/PgDn select a match. Enter or a double-click opens the current source after checking the line. F11 starts another search. From source use F11 then F5 to return. Esc closes without saving."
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
	text := keys + "\n\n" + effects[id]
	if tool, ok := toolHints[id]; ok {
		text += "\n" + tool.invocation + "\n" + tool.scope
	}
	if id == "run" && a.paused != nil {
		text = keys + "\n\nContinue execution until the next stop or program exit."
	}
	if id == "run" || id == "target" || id == "build" {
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
		if route := c.menuKeys(); route != keys {
			text += "\n\n" + route
		}
		if reason := a.disabled(id); reason != "" {
			text = "Unavailable • " + reason + "\n\n" + text
		}
	}
	return a.label(c), text
}

func (a *app) contextKey(k *tcell.EventKey) bool {
	h := a.topic
	if h == nil {
		if k.Key() != tcell.KeyF1 || (a.menu < 0 && a.prompt == "" && a.draft == nil) || a.shortcut(k) != "help" {
			return false
		}
		if a.prompt == "fileResults" && a.interruptNavigation() {
			a.problem = ""
		}
		a.topic = &contextHelp{}
		return true
	}
	if k.Key() == tcell.KeyCtrlC && a.disabled("stop") == "" {
		a.topic = nil
		a.execute("stop")
		return true
	}
	if k.Key() == tcell.KeyF1 && a.shortcut(k) == "help" {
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
		h.shortcuts = true
		h.prior, h.priorFocus = h.scroll, h.focus
		h.scroll, h.focus = 0, 0
	}
}

func (a *app) backFromHelp() {
	h := a.topic
	if h.shortcuts {
		h.shortcuts = false
		h.scroll, h.focus = h.prior, h.priorFocus
		return
	}
	a.topic = nil
}

// Keep each key with its action. On the smallest page leave room for
// the menu shortcut and the first two commands, Run and Stop.
func (a *app) shortcutRows(w, page int) []string {
	width := overlayWidth(w) - 4
	if w >= 60 {
		full := a.helpRows(w)
		needed := 0
		for _, line := range full[:len(helpIntro)+2] {
			needed += len(wrapDoc(line, width))
		}
		if needed <= page {
			return full
		}
	}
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
	rows = append(rows, "F10 / Ctrl+P       Menus")
	rows = append(rows, a.shortcutCatalog(w, true)...)
	return append(rows, helpIntro...)
}

func (a *app) contextForm() form {
	w, height := a.screen.Size()
	w = max(40, w)
	h := a.topic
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
		rows = nil
		for _, line := range a.shortcutRows(w, page) {
			rows = append(rows, wrapDoc(line, overlayWidth(w)-4)...)
		}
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

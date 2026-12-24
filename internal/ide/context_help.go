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
const terminalGuide = "Ctrl+P opens the IDE menu. U shows source. Ctrl+Q, U returns. During play Esc and Ctrl+C go to the program. Use Ctrl+P then Ctrl+C to stop. Ctrl+P, R, P sends Ctrl+P."

var effects = map[commandID]string{
	cmdViewBottom:      "Move to the last visible line, keeping the column where possible.",
	cmdViewTop:         "Move to the first visible line, keeping the column where possible.",
	cmdFileEnd:         "Go to End of File",
	cmdFileStart:       "Go to File Start",
	cmdLineEnd:         "Go to Line End",
	cmdLineStart:       "Go to Line Start",
	cmdNew:             "Create a module in a new directory and select it for Build and Run.",
	cmdDrawExamples:    "Choose an editable drawing with ↑↓. Enter or double-click asks for a new directory. Creating a copy does not run it.",
	cmdNewGraphics:     "Create an offline graphics module in a new directory. Esc cancels copying and keeps your previous project.",
	cmdNewFile:         "Open a blank editor. Choose a file name on the first save.",
	cmdOpen:            "Open a file or folder. Ctrl+B browses a typed folder. Browse needs a path. Ctrl+Y or ▼ in Path recalls successful typed paths from this session. Tab to the list and type the start of a name, matching case. Pause for a second to start over. With an empty path, Backspace or [../] goes up. The line below the list shows the selected path and, when space permits, size and modification time. Enter or double-click opens the selection. Return to Path to use the typed value. Ctrl+U clears the path.",
	cmdQuick:           "Type letters in order to find a file under the displayed folder. Project and nested .gitignore rules apply. Use Ctrl+O to open excluded files. Enter or double-click opens it. Esc returns to the editor and keeps the workspace open.",
	cmdRecent:          "Enter or double-click opens a recent file or project. Delete removes only its history entry.",
	cmdSave:            "Write this file, checking for changes on disk. An unnamed file needs a path.",
	cmdSaveAs:          "Write to an unused path and continue editing there. The original stays on disk.",
	cmdCopy:            "Write an LF copy at an unused path. Keep editing the original.",
	cmdReload:          "Read the file from disk. In the confirmation dialog, R immediately replaces unsaved text. Enter initially cancels. C saves a copy instead.",
	cmdSaveAll:         "Save modified files in turn. Completed saves stand if you cancel or a save fails.",
	cmdCloseAll:        "Review unsaved files before closing all windows. Esc during review keeps the windows open.",
	cmdOpenWorkspace:   "Review unsaved files and switch to the layout for another directory or file.",
	cmdCloseWorkspace:  "Review edits, save the layout and return to a blank editor.",
	cmdReopen:          "Restore the last closed file and position. Discarded edits stay discarded.",
	cmdExit:            "Review unsaved files and save this workspace layout before quitting.",
	cmdUndo:            "Reverse the last edit in this window.",
	cmdRedo:            "Reapply the last edit undone in this window.",
	cmdOrganizeImports: "Ask gopls to add missing imports and remove unused ones in this Go file. Esc cancels. Undo reverses the whole change. No files are saved or packages installed.",
	cmdFormat:          "Format Go source in one edit. Bookmarks and breakpoints follow uniquely matched lines. Check the status for cleared marks. Undo restores the previous text and marks.",
	cmdCut:             "Copy the selection and remove it in one edit.",
	cmdClipCopy:        "Copy the selection without changing the file. During a job Ctrl+C stops it.",
	cmdPaste:           "Insert clipboard text at the cursor or replace the selection.",
	cmdSelectAll:       "Select the entire document.",
	cmdCompletion:      "Ask gopls immediately at any prefix, including names that need imports. Ctrl+P, ? shows documentation and Enter accepts the selection.",
	cmdWordLeft:        "Skip separators and move to the start of the previous word.",
	cmdWordRight:       "Skip separators and move to the end of the next word.",
	cmdSelectWordLeft:  "Extend or shrink the selection toward the previous word.",
	cmdSelectWordRight: "Extend or shrink the selection toward the next word.",
	cmdDeleteLeft:      "Delete the selection or delete back to the previous word boundary.",
	cmdDeleteRight:     "Delete the selection or delete through the next word boundary.",
	cmdDeleteLine:      "Remove the current line or all lines touched by the selection.",
	cmdDuplicate:       "Copy selected text after itself or duplicate this line below. The clipboard stays unchanged.",
	cmdIndent:          "Add a tab to each selected line. With no selection Tab inserts a tab.",
	cmdToggleComment:   "Add // after indentation on this line or selected lines. If every nonblank line starts with //, remove one layer instead. Skip blank lines and a last line selected only up to column one. Undo once for the whole change.",
	cmdUnindent:        "Remove one leading tab or up to four spaces from each selected line. With no selection, remove a tab just before the cursor or unindent the current line.",
	cmdPalette:         "Type a command, menu path or shortcut. Use ↑↓ to select a match. At the end of the query, → fills the name without running it. Enter runs the selection. Ctrl+U clears the query. Esc returns to source.",
	cmdFind:            "Find literal text. Ctrl+L repeats once. Ctrl+Q then period repeats forward and comma backward in the last valid scope.",
	cmdFindPrevious:    "Repeat backward in the last scope, wrapping once.",
	cmdFindFiles:       "Search UTF-8 text in go.work members, the module or folder. Project and nested .gitignore rules apply even to open files. Use Ctrl+O to open excluded files. Unsaved text wins for included files. Tab to Options for C Case and W Whole words. Ctrl+R resets, Up recalls text, Down opens history. After a search, Tab out of the field and press P for Previous results. Esc cancels. Hidden entries, symlinks, vendor and node_modules are excluded. Limits: 2 MiB per file, 10,000 files, 50,000 entries and 1,000 results.",
	cmdFindNext:        "Repeat forward in the last scope, wrapping once.",
	cmdReplace:         "Tab to New text. OK replaces one match. From New text, press Tab then L for Change All.",
	cmdGoToLine:        "Enter a line number to jump to its first column, including unsaved lines.",
	cmdDefinition:      "Open the definition or preview library code. Esc cancels a pending lookup.",
	cmdBack:            "Return to the previous source position and selection.",
	cmdForward:         "Revisit a source position after going back.",
	cmdJumpBookmark:    "Choose a digit to jump to a marked line in an open window.",
	cmdSetBookmark:     "Choose a digit for this line. Moving a used digit needs confirmation.",
	cmdClearBookmark:   "Choose a digit to clear, then confirm with Enter.",
	cmdMatchBracket:    "Jump to the partner of the Go delimiter under the cursor or immediately before it.",
	cmdDebug:           "Start Delve with the selected command. Stop at breakpoints or at the first executable line of main if none apply.",
	cmdRun:             "Save relevant edits, build and run the selected command. Run ignores breakpoints. When paused, continue execution.",
	cmdRunTerminal:     "Build and run full screen, ignoring breakpoints. " + terminalGuide,
	cmdDebugTerminal:   "Debug full screen with Delve. Ctrl+Q, U inspects the frozen display. Esc returns to Locals. " + terminalGuide,
	cmdSendCtrlP:       "Close the menu and send one Ctrl+P to the running terminal program.",
	cmdStop:            "Cancel discovery, building, running or debugging.",
	cmdBuild:           "Save relevant edits and compile the selected command without running it.",
	cmdArguments:       argumentsGuide,
	cmdBuildAs:         "Save relevant edits and build an executable without launching it. Relative paths start in the selected package directory. Ctrl+U clears the proposed name. Existing files require confirmation. Esc cancels. Ctrl+C stops a build. Run always builds a fresh program.",
	cmdMessages:        "Show the last messages and use this list for error navigation. Enter jumps to a source location.",
	cmdTarget:          "Choose which program to build, run or debug. Selecting a target resumes the pending command.",
	cmdProblems:        "Show live diagnostics for open files and use them for error navigation. Enter jumps to source. Underlines mark the affected text. The gutter shows ! when the underline cannot be seen.",
	cmdProblemDetails:  "Read all diagnostics for this line. Scroll with arrows or Page Up and Page Down.",
	cmdPrevError:       "Jump to the previous usable location in Messages or Live Problems, wrapping at the start.",
	cmdNextError:       "Jump to the next usable location in Messages or Live Problems, wrapping at the end.",
	cmdDiagnostics:     "Keep Messages or Live Problems below the editor. " + diagnosticGuide,
	cmdBreak:           "Set or clear a breakpoint on this line for debugging. The gutter shows ● at a breakpoint and ▶ where execution paused.",
	cmdStepOut:         "Run until the stopped function returns or Delve stops earlier. Inspecting a caller does not change which function returns. Ctrl+C stops.",
	cmdStack:           "Choose a frame with arrows or PgUp/PgDn. Enter inspects its source and locals. Choose More to load deeper frames. ▶ marks execution and ◆ marks the caller. Esc goes back. Stepping always uses the stopped goroutine.",
	cmdWatch:           "Enter adds a read-only expression to Watches. Ctrl+U clears the field. Use names, fields, indexing or arithmetic. Calls and assignments are blocked. Esc cancels. Open Locals and choose Watches to edit or remove entries.",
	cmdEvaluate:        "Evaluate a read-only expression once in this frame. Use Ctrl+U to clear the field. Enter shows the result. Esc returns without adding a watch.",
	cmdLocals:          "Read the values supplied by Delve for this stop. Use ↑↓, PgUp/PgDn or Home and End to select a variable. Scroll a long row with ←→. Esc returns to the pause. Ctrl+C stops the program.",
	cmdStepIn:          "Advance execution into a call and show the next stop.",
	cmdNext:            "Execute this line, stepping over calls, and show the next stop.",
	cmdTabWidth:        "Choose 2, 4 or 8 columns with the arrows or digits. The sample shows one tab. Reset selects the default of 4. Apply saves the width for all windows, previews and future launches, including --clean. Esc cancels. Source text and indentation commands stay unchanged.",
	cmdAutoIdentifiers: "Suggest in-scope Go names after three characters and a 150 ms pause. Enter accepts the first selection. Esc silences this name. This choice persists across workspaces and launches. Dot and manual completion stay available.",
	cmdNumbers:         "Line numbers start on by default. Hide them to highlight the divider at the cursor line instead. This choice persists across workspaces and launches.",
	cmdColors:          "Toggle Go syntax colors and highlighting of the partner of the bracket under the cursor. This choice persists across workspaces and launches.",
	cmdRestart:         "Ctrl+P, O, G restarts gopls. The server receives the latest open text, including unsaved edits.",
	cmdWindowSelector:  "Type letters in order to filter window names. Ctrl+U clears the filter. Press 1–9 to focus a matching window by its original number, or use ↑↓ and Enter. Esc cancels.",
	cmdNextWindow:      "Focus the next file in opening order. Keep the build target.",
	cmdPrevWindow:      "Focus the previous file in opening order. Keep the build target.",
	cmdTile:            "Arrange windows side by side, replacing manual adjustments.",
	cmdCascade:         "Overlap windows in opening order, replacing manual adjustments.",
	cmdZoom:            "Expand the active window or restore the previous layout.",
	cmdAdjust:          "Move with arrows or resize with Shift and arrows. Enter accepts and Esc cancels.",
	cmdClose:           "Close this window after reviewing any unsaved changes.",
	cmdScreen:          "Show or hide program output. During a run Enter sends a line of input.",
	cmdHelp:            "Open the shortcut list. Press / there to look up a command. ? in a menu or Ctrl+P, ? in a dialog explains the current action.",
	cmdAbout:           "Show the Turbo Go version and the tools bundled with this copy. Unavailable means the version could not be read. Press Esc to return.",
	cmdHover:           "Read Go documentation for the symbol or call at the cursor.",

	cmdPackageSymbols:   "Filter declarations in the current Go package by name, including unsaved changes.",
	cmdWorkspaceSymbols: "Search Go symbols across the workspace. Type part of a name to narrow the matches.",
	cmdReferences:       "Find uses of the symbol at the cursor. Browse → Reference Results recalls the list after a jump.",
	cmdReferenceResults: "Return to the last reference list. Run Find References again to refresh stale results.",
}

func (a *app) commandEffect(id commandID) string {
	if id == cmdRun && a.paused != nil {
		return "Continue execution until the next stop or program exit."
	}
	return effects[id]
}

// Keep the underlying input owner intact, even across a second ?.
func (a *app) openContext() {
	if a.interruptNavigation() && a.prompt == promptFileResults {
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
	case promptFind, promptReplace:
		labels = []string{"&Text"}
		if a.prompt == promptReplace {
			labels = append(labels, "&New")
		}
		labels = append(labels, "&Options", "&Direction", "&Scope", "O&rigin")
	case promptFindFiles:
		if a.pending != cmdFindFiles {
			labels = []string{"&Text", "&Options"}
		}
	case promptOpen:
		labels = []string{"&Path", "&Files"}
	case promptPackageSymbols, promptWorkspaceSymbols:
		labels = []string{"&Filter", "&Symbols"}
	case promptReferences, promptReferenceResults:
		labels = []string{"&Results"}
	case promptWindowSelector:
		labels = []string{"&Filter", "&Windows"}
	case promptPalette:
		labels = []string{"&Search", "&Matches"}
	case promptQuick:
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
	id := commandID(a.prompt)
	menu := a.menu >= 0 && id == "" && a.draft == nil
	if menu {
		m := a.activeMenu()
		if a.item == headingOnly && a.menuOrigin && a.liveProgram() {
			return "Terminal program", "U shows the editor. Ctrl+Q, U returns to the program. R, P sends Ctrl+P. Ctrl+C stops. Esc closes one layer. During play Esc and Ctrl+C go to the program."
		}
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
		switch a.prompt {
		case "":
			if a.draft != nil {
				id = cmdAdjust
				break
			}
			switch {
			case a.lang.popup.visible():
				return "Details", "Esc returns to source. Use arrows to scroll and Tab to select links."
			case a.acceptingInput():
				return a.view, "Enter sends a line. Ctrl+D on an empty line ends input. Ctrl+C stops. Esc returns to source. Use File → Exit during input."
			case a.view == viewUserScreen:
				return a.view, "Use arrows to scroll output. Enter or Esc returns to source."
			case a.diagnosticList():
				return a.view, diagnosticGuide
			case a.view != "":
				return a.view, "Use arrows to navigate and Esc to return."
			case a.paused != nil:
				if a.paused.MissingThread {
					return "Paused", "Goroutine unavailable. Ctrl+R Continue   Ctrl+C Stop"
				}
				controls := "I Step Into   O Step Over\nCtrl+R Continue   Ctrl+C Stop\nCtrl+Q, U User Screen\n" + commandByID(cmdLocals).menuKeys() + " Locals\n" + commandByID(cmdStepOut).menuKeys() + " Step Out"
				if len(a.paused.Frames) > 0 {
					controls += "\n" + commandByID(cmdStack).menuKeys() + " Call Stack • ◆ caller, Esc returns"
				}
				if a.paused.Selected != 0 {
					controls += "\n" + commandByID(cmdEvaluate).menuKeys() + " Evaluate"
					if a.disabled(cmdWatch) == "" {
						controls += "   " + commandByID(cmdWatch).menuKeys() + " Add Watch"
					}
				}
				if a.source == nil {
					return "Paused", controls + "\n\nNo source for this frame. Navigation is unavailable."
				}
				if a.inspectingCaller() {
					return "Paused", controls + "\n\n" + inspectionGuide + "\n◆ marks this caller. Step from the execution frame."
				}
				return "Paused", controls + "\n\n" + inspectionGuide + "\n▶ stays on the execution line."
			case a.lang.preview != nil:
				return "Read only", inspectionGuide + "\nEsc returns from the preview. Ctrl+Q then arrows moves by word or switches available windows."
			case a.job != nil:
				return "Read only", "Ctrl+C Stop   Ctrl+Q, U User Screen\n\n" + inspectionGuide
			default:
				return "Editor", "Ctrl+P Menu   Ctrl+K Actions   Ctrl+Q Navigation\nCtrl+R Run   Ctrl+B Build\n? Keyboard Help   Esc Back"
			}
		case promptWatch:
			if a.watchIndex != newWatch {
				return "Edit Watch", "Enter saves the replacement for the selected watch. Ctrl+U clears the field. Esc keeps the original expression."
			}
		case promptWatches:
			return "Watches", "Use arrows to choose a watch. Edit changes it, Remove deletes it and Locals returns to variables. Esc closes. Values follow the inspected frame. Expressions last until you leave this workspace."
		case promptResult:
			return "Evaluate", "Read the result with ←→. Esc returns to source without adding a watch."
		case promptSave:
			if a.parent != nil {
				return "Save As", "Choose a new file to save this draft and continue closing. Esc returns to the unsaved changes decision."
			}
			id = cmdSaveAs
		case promptBookmarks:
			if a.bookmarkConfirm {
				return a.bookmarkVerb() + " Bookmark", "Enter confirms the change. Esc returns to the same slot without changing the bookmark."
			}
			id = a.bookmarkAction
		case promptWindowSelector:
			text := effects[id]
			if len(a.windowRows) > 0 {
				d := a.windows[a.windowRows[a.windowIndex]]
				text = "Selected: " + cmp.Or(d.path, d.name()) + "\n\n" + text
			}
			return commandByID(id).label, text
		case promptReplaceExecutable:
			return "Replace Executable", a.executable.Path + "\n\nR builds and replaces this file only on success. Enter on Cancel or Esc returns to Build As."
		case promptDiscard:
			return prompts[a.prompt].title, a.decisionHelp("S saves this file. D marks it for discard. Esc cancels the review and keeps pending edits. Earlier saves stand.")
		case promptExternal:
			title := prompts[a.prompt].title
			reload := "R reloads from disk. Confirm first if you have unsaved edits."
			if a.change.Missing {
				title = "File missing"
				reload = "Reload is unavailable until the file returns."
			}
			return title, a.decisionHelp("K keeps this window and acknowledges this disk version. Save and Build still check for conflicts. " + reload + " C saves a separate copy. Esc leaves the change unacknowledged.")
		case promptEndings:
			return prompts[a.prompt].title, a.decisionHelp("L saves all lines as LF. W saves as CRLF. C writes a separate copy. Esc keeps the edits unsaved.")
		case promptProject:
			return prompts[a.prompt].title, "Choose a new directory under an existing parent to save this program as a module and resume the pending command. Esc keeps the draft."
		case promptFind, promptReplace:
			scope := "Select text before opening to limit the scope."
			if a.sourceReadOnly() {
				scope = "Read only • Current file only. Selected text and All open files are unavailable. Search again after a new pause or preview."
			}
			text := scope + "\n\nTab and Shift+Tab move between fields, panels and buttons. In a field, Up recalls text, Down opens history and Esc restores the draft. Only the active panel shows its letter shortcuts. Use those letters or the arrows. Space toggles a checkbox. Enter runs the focused button or OK. Esc cancels. Ctrl+R resets options.\n\nFrom cursor wraps once. Entire scope starts at the first match forward or last backward. Ctrl+L repeats once. Ctrl+Q then period repeats forward and comma backward."
			if a.prompt == promptReplace {
				text += "\n\nTab to New text. Empty deletes. In history, Delete clears the field and quoted entries insert literal text. OK replaces one. From New text, press Tab then L for Change All. Across files you confirm before applying. Prompt on replace reviews each match."
			}
			return prompts[a.prompt].title, text
		case promptPackageSymbols, promptWorkspaceSymbols, promptReferences, promptReferenceResults:
			text := effects[id] + "\n\n↑↓ and PgUp/PgDn select a row. Enter opens the location. Esc cancels."
			if selected := a.browseSelection(); selected != "" {
				text += "\n\n" + selected
			}
			return commandByID(id).label, text
		case promptScanning:
			return "Find in Files", "Esc cancels the scan and keeps earlier results."
		case promptFileResults:
			text := "Open needs a match. ↑↓ and PgUp/PgDn select a match. Enter or a double-click opens the current source after checking the line. S starts another search. From source use Ctrl+Q, I then Tab, P to return. Esc closes without saving."
			if a.files != nil {
				text = fmt.Sprintf("Find: %q\n\n%s", a.files.query, text)
			}
			if r := a.files; r != nil && len(r.hits) > 0 {
				hit := r.hits[r.index]
				text = fmt.Sprintf("Selected: %s:%d:%d\n\n%s", hit.path, hit.start.Row+1, hit.start.Col+1, text)
			}
			return "Find in Files", text
		case promptReviewReplace:
			change := ""
			if r := a.review; r != nil && len(r.pending) > 0 {
				change = replacementSummary(r.pending[0].hit.Text, string(a.newText.input), math.MaxInt) + "\n\n"
			}
			return "Confirm Replacement", change + "R replaces this match. S skips it. A applies the remaining changes, after confirmation across files. Esc stops now and keeps accepted edits. Undo each R separately and undo All Remaining once per changed window. Nothing is saved."
		case promptConfirmReplace:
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
	exampleDirectory := a.prompt == promptNewGraphics && a.parent != nil
	if exampleDirectory {
		keys = commandByID(cmdDrawExamples).menuKeys()
	}
	text := keys + "\n\n" + a.commandEffect(id)
	if searchNavigation(id) && a.sourceReadOnly() && a.navigationSource() != nil && a.view == "" {
		text += "\n\nRead only • Current file only. Navigation leaves execution and editor jump history unchanged."
	}
	if id == cmdNewGraphics || id == cmdDrawExamples {
		if a.prompt == promptDrawExamples {
			text = graphicsExamples[a.exampleIndex].help() + "\n\n" + text
		} else if exampleDirectory {
			text = graphicsExamples[a.parent.exampleIndex].help() + "\nEsc in the directory dialog returns to Examples.\n\n" + text
		} else if id == cmdNewGraphics {
			text += "\n\nIn the starter, change graphics.Yellow to graphics.LightCyan and run again."
		}
		text += "\n\n" + graphicsGuide
		if id == cmdNewGraphics && !exampleDirectory {
			text += "\n\nMore examples • " + commandByID(cmdDrawExamples).menuKeys()
		}
	}
	if tool, ok := toolHints[id]; ok {
		text += "\n" + tool.invocation + "\n" + tool.scope
	}
	if id == cmdBuildAs && a.lastExport != "" {
		text += "\n\nLast executable built in this workspace\n" + a.lastExport
	}
	if id == cmdDebug || id == cmdDebugTerminal {
		text += "\n\nDebug needs Delve and Apple's debugserver. If it fails, press E in Messages for the full error. Run works independently."
	}
	if id == cmdRun || id == cmdDebug || id.terminalLaunch() || id == cmdTarget || id == cmdBuild || id == cmdArguments || id == cmdBuildAs {
		text += "\n\n" + a.targetHelp()
	}
	if !menu && id == cmdReload {
		text = a.decisionHelp(text)
	}
	if p := a.picker; !menu && p != nil && a.results == nil && len(p.rows) > 0 && (id != cmdOpen || len(a.input) == 0 || p.useRow) {
		name := p.rows[p.index].Path
		if id == cmdTarget {
			name = p.targets[p.index].Dir
		} else if !filepath.IsAbs(name) {
			name = filepath.Join(p.root, name)
		}
		text = "Selected: " + name + "\n\n" + text
	}
	if !menu && a.picker != nil && a.results == nil && len(a.picker.rows) == 0 {
		if id == cmdOpen {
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
	if a.menu >= 0 && a.menuOrigin && !a.liveProgram() {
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
	// Keep the full body for shortcuts, including Run and Stop on short screens.
	page := max(1, formBodyRows(height))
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
		f.notice = fmt.Sprintf("%d–%d / %d", h.scroll+1, end, len(rows))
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

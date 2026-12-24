package ide

// Complete phrases also fit alongside Stop and ? on a compact terminal.
var briefEffects = map[commandID]string{
	cmdViewBottom:      "Go to bottom row",
	cmdViewTop:         "Go to Viewport Top",
	cmdFileEnd:         "Go to End of File",
	cmdFileStart:       "Go to File Start",
	cmdLineEnd:         "Go to Line End",
	cmdLineStart:       "Go to Line Start",
	cmdNew:             "Create a Go module",
	cmdDrawExamples:    "Choose a drawing",
	cmdNewGraphics:     "Create a drawing",
	cmdNewFile:         "Start a blank file",
	cmdOpen:            "Open file or folder",
	cmdQuick:           "Find a module file",
	cmdRecent:          "Open recent work",
	cmdReopen:          "Restore closed file",
	cmdSave:            "Write this file",
	cmdSaveAs:          "Save under new name",
	cmdCopy:            "Write an LF copy",
	cmdSaveAll:         "Save changed files",
	cmdReload:          "Read file from disk",
	cmdOpenWorkspace:   "Switch workspace",
	cmdCloseWorkspace:  "Back to blank editor",
	cmdExit:            "Review and quit",
	cmdUndo:            "Reverse last edit",
	cmdRedo:            "Reapply edit",
	cmdCut:             "Copy and remove text",
	cmdClipCopy:        "Copy selection",
	cmdPaste:           "Insert clipboard",
	cmdSelectAll:       "Select entire file",
	cmdCompletion:      "Suggest Go names",
	cmdFormat:          "Format Go source",
	cmdOrganizeImports: "Update Go imports",
	cmdWordLeft:        "Move to word start",
	cmdWordRight:       "Move to word end",
	cmdSelectWordLeft:  "Select to word start",
	cmdSelectWordRight: "Select to word end",
	cmdDeleteLeft:      "Delete to word start",
	cmdDeleteRight:     "Delete to word end",
	cmdDeleteLine:      "Remove lines",
	cmdDuplicate:       "Copy text in place",
	cmdIndent:          "Add indentation",
	cmdToggleComment:   "Toggle // on lines",
	cmdUnindent:        "Remove indentation",
	cmdPalette:         "Find a command",
	cmdFind:            "Find literal text",
	cmdFindNext:        "Repeat forward",
	cmdFindPrevious:    "Repeat backward",
	cmdReplace:         "Replace matches",
	cmdFindFiles:       "Search project files",
	cmdGoToLine:        "Jump to line number",
	cmdMatchBracket:    "Jump to paired brace",
	cmdDefinition:      "Open definition",
	cmdBack:            "Return to location",
	cmdForward:         "Revisit location",
	cmdJumpBookmark:    "Visit a marked line",
	cmdSetBookmark:     "Mark this line",
	cmdClearBookmark:   "Remove a mark",
	cmdRun:             "Ignore breakpoints",
	cmdDebug:           "Start Delve",
	cmdArguments:       "Set run arguments",
	cmdBuildAs:         "Save an executable",
	cmdRunTerminal:     "Ctrl+P opens menu",
	cmdDebugTerminal:   "Ctrl+P opens menu",
	cmdSendCtrlP:       "Send one Ctrl+P",
	cmdStop:            "Cancel active work",
	cmdBuild:           "Compile the target",
	cmdTarget:          "Choose what to run",
	cmdMessages:        "Review job results",
	cmdProblems:        "View live errors",
	cmdProblemDetails:  "Read line problems",
	cmdPrevError:       "Jump to prior error",
	cmdNextError:       "Jump to next error",
	cmdDiagnostics:     "Focus lower panel",
	cmdBreak:           "Set a breakpoint",
	cmdStepOut:         "Return to caller",
	cmdStack:           "Inspect callers",
	cmdWatch:           "Follow an expression",
	cmdEvaluate:        "Inspect once",
	cmdLocals:          "Inspect local values",
	cmdStepIn:          "Step into a call",
	cmdNext:            "Step over a call",
	cmdColors:          "Toggle highlighting",
	cmdTabWidth:        "Set source tab stops",
	cmdAutoIdentifiers: "Suggest Go names",
	cmdNumbers:         "Toggle line numbers",
	cmdRestart:         "Restart Go analysis",
	cmdWindowSelector:  "Filter open windows",
	cmdNextWindow:      "Focus next file",
	cmdPrevWindow:      "Focus previous file",
	cmdTile:            "Arrange side by side",
	cmdCascade:         "Overlap windows",
	cmdZoom:            "Maximize or restore",
	cmdAdjust:          "Move or resize",
	cmdClose:           "Close this window",
	cmdCloseAll:        "Close all windows",
	cmdScreen:          "Show program output",
	cmdHelp:            "List shortcuts",
	cmdAbout:           "Show versions",
	cmdHover:           "Read symbol docs",

	cmdPackageSymbols:   "Browse this package",
	cmdWorkspaceSymbols: "Search Go symbols",
	cmdReferences:       "Find uses of symbol",
	cmdReferenceResults: "Recall references",
}

// Tool entries can provide the actual invocation and its scope in both views.
type toolHint struct{ invocation, scope string }

var toolHints = map[commandID]toolHint{}

func (a *app) menuEffect(compact bool) string {
	if reason := a.menuReason(a.activeMenu(), a.item); reason != "" {
		if compact {
			switch reason {
			case "Stop the current job first":
				return "Stop the job first"
			case "Goroutine unavailable. Continue or Stop.":
				return "Continue or Stop"
			case "Pause at a breakpoint to step":
				return "Pause to step"
			case "No problems on this line":
				return "Find a marked line"
			case "Read only • cannot select text", "Read only • return with Esc":
				return "Read only"
			case "No source for this frame":
				return "No frame source"
			case "Focus a source window first":
				return "Focus source first"
			case "Select source text first":
				return "Select text first"
			case "Open a project file first":
				return "Open a project file"
			case "No closed files in this workspace":
				return "No closed files"
			case "No program is running":
				return "No active job"
			case "Open a second file to switch windows":
				return "Open a second file"
			case "Copy unavailable during target discovery":
				return "Wait for scan"
			}
			if widthOf(reason) > 20 {
				return "Return to source"
			}
		}
		return reason
	}
	cmds := a.activeMenu().commands
	if a.item >= len(cmds) {
		return "Focus this window"
	}
	if cmds[a.item].child != nil {
		return "Open submenu"
	}
	return a.commandHintText(cmds[a.item].id, compact)
}

func (a *app) commandHintText(id commandID, compact bool) string {
	if tool, ok := toolHints[id]; ok {
		if !compact && widthOf(tool.invocation+" • "+tool.scope) <= 38 {
			return tool.invocation + " • " + tool.scope
		}
		return tool.invocation
	}
	if id == cmdFind && a.sourceReadOnly() {
		return "Find in this source"
	}
	if id == cmdRun && a.paused != nil {
		return "Continue execution"
	}
	if id == cmdBreak && a.current().Marked(a.current().Row()+1) {
		return "Clear breakpoint"
	}
	return briefEffects[id]
}

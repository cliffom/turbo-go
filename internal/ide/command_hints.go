package ide

// Complete phrases also fit alongside Stop and ? on a compact terminal.
var briefEffects = map[string]string{
	"viewBottom":      "Go to bottom row",
	"viewTop":         "Go to Viewport Top",
	"fileEnd":         "Go to End of File",
	"fileStart":       "Go to File Start",
	"lineEnd":         "Go to Line End",
	"lineStart":       "Go to Line Start",
	"new":             "Create a Go module",
	"newFile":         "Start a blank file",
	"open":            "Open file or folder",
	"quick":           "Find a module file",
	"recent":          "Open recent work",
	"reopen":          "Restore closed file",
	"save":            "Write this file",
	"saveAs":          "Save under new name",
	"copy":            "Write an LF copy",
	"saveAll":         "Save changed files",
	"reload":          "Read file from disk",
	"openWorkspace":   "Switch workspace",
	"closeWorkspace":  "Back to blank editor",
	"exit":            "Review and quit",
	"undo":            "Reverse last edit",
	"redo":            "Reapply edit",
	"cut":             "Copy and remove text",
	"clipCopy":        "Copy selection",
	"paste":           "Insert clipboard",
	"selectAll":       "Select entire file",
	"completion":      "Suggest Go names",
	"format":          "Format Go source",
	"organizeImports": "Update Go imports",
	"wordLeft":        "Move to word start",
	"wordRight":       "Move to word end",
	"selectWordLeft":  "Select to word start",
	"selectWordRight": "Select to word end",
	"deleteLeft":      "Delete to word start",
	"deleteRight":     "Delete to word end",
	"deleteLine":      "Remove lines",
	"duplicate":       "Copy text in place",
	"indent":          "Add indentation",
	"toggleComment":   "Toggle // on lines",
	"unindent":        "Remove indentation",
	"palette":         "Find a command",
	"find":            "Find literal text",
	"findNext":        "Repeat forward",
	"findPrevious":    "Repeat backward",
	"replace":         "Replace matches",
	"findFiles":       "Search project files",
	"goToLine":        "Jump to line number",
	"matchBracket":    "Jump to paired brace",
	"definition":      "Open definition",
	"back":            "Return to location",
	"forward":         "Revisit location",
	"jumpBookmark":    "Visit a marked line",
	"setBookmark":     "Mark this line",
	"clearBookmark":   "Remove a mark",
	"run":             "Build and launch",
	"arguments":       "Set run arguments",
	"buildAs":         "Save an executable",
	"stop":            "Cancel active work",
	"build":           "Compile the target",
	"target":          "Choose what to run",
	"messages":        "Review job results",
	"problems":        "View live errors",
	"problemDetails":  "Read line problems",
	"prevError":       "Jump to prior error",
	"nextError":       "Jump to next error",
	"diagnostics":     "Focus lower panel",
	"break":           "Set a breakpoint",
	"locals":          "Inspect local values",
	"stepIn":          "Step into a call",
	"next":            "Step over a call",
	"colors":          "Toggle highlighting",
	"tabWidth":        "Set source tab stops",
	"numbers":         "Toggle line numbers",
	"restart":         "Restart Go analysis",
	"windowSelector":  "Filter open windows",
	"nextWindow":      "Focus next file",
	"prevWindow":      "Focus previous file",
	"tile":            "Arrange side by side",
	"cascade":         "Overlap windows",
	"zoom":            "Maximize or restore",
	"adjust":          "Move or resize",
	"close":           "Close this window",
	"closeAll":        "Close all windows",
	"screen":          "Show program output",
	"help":            "List shortcuts",
	"hover":           "Read symbol docs",

	"packageSymbols":   "Browse this package",
	"workspaceSymbols": "Search Go symbols",
	"references":       "Find uses of symbol",
	"referenceResults": "Recall references",
}

// Tool entries can provide the actual invocation and its scope in both views.
type toolHint struct{ invocation, scope string }

var toolHints = map[string]toolHint{}

func (a *app) menuEffect(compact bool) string {
	if reason := a.menuReason(a.activeMenu(), a.item); reason != "" {
		if compact {
			switch reason {
			case "Stop the current job first":
				return "Stop the job first"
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

func (a *app) commandHintText(id string, compact bool) string {
	if tool, ok := toolHints[id]; ok {
		if !compact && widthOf(tool.invocation+" • "+tool.scope) <= 38 {
			return tool.invocation + " • " + tool.scope
		}
		return tool.invocation
	}
	if id == "find" && a.sourceReadOnly() {
		return "Find in this source"
	}
	if id == "run" && a.paused != nil {
		return "Continue execution"
	}
	if id == "break" && a.current().Marked(a.current().Row()+1) {
		return "Clear breakpoint"
	}
	return briefEffects[id]
}

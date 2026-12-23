package ide

// A commandID identifies an action in menus, including one resumed after a dialog.
type commandID string

const (
	cmdNew            commandID = "new"
	cmdDrawExamples   commandID = "graphicsExamples"
	cmdNewGraphics    commandID = "newGraphics"
	cmdNewFile        commandID = "newFile"
	cmdOpen           commandID = "open"
	cmdQuick          commandID = "quick"
	cmdRecent         commandID = "recent"
	cmdReopen         commandID = "reopen"
	cmdSave           commandID = "save"
	cmdSaveAs         commandID = "saveAs"
	cmdCopy           commandID = "copy"
	cmdSaveAll        commandID = "saveAll"
	cmdReload         commandID = "reload"
	cmdOpenWorkspace  commandID = "openWorkspace"
	cmdCloseWorkspace commandID = "closeWorkspace"
	cmdExit           commandID = "exit"

	cmdUndo            commandID = "undo"
	cmdRedo            commandID = "redo"
	cmdCut             commandID = "cut"
	cmdClipCopy        commandID = "clipCopy"
	cmdPaste           commandID = "paste"
	cmdSelectAll       commandID = "selectAll"
	cmdCompletion      commandID = "completion"
	cmdFormat          commandID = "format"
	cmdOrganizeImports commandID = "organizeImports"
	cmdWordLeft        commandID = "wordLeft"
	cmdWordRight       commandID = "wordRight"
	cmdSelectWordLeft  commandID = "selectWordLeft"
	cmdSelectWordRight commandID = "selectWordRight"
	cmdDeleteLeft      commandID = "deleteLeft"
	cmdDeleteRight     commandID = "deleteRight"
	cmdDeleteLine      commandID = "deleteLine"
	cmdDuplicate       commandID = "duplicate"
	cmdIndent          commandID = "indent"
	cmdUnindent        commandID = "unindent"
	cmdToggleComment   commandID = "toggleComment"

	cmdFind          commandID = "find"
	cmdFindNext      commandID = "findNext"
	cmdFindPrevious  commandID = "findPrevious"
	cmdReplace       commandID = "replace"
	cmdFindFiles     commandID = "findFiles"
	cmdPalette       commandID = "palette"
	cmdGoToLine      commandID = "goToLine"
	cmdMatchBracket  commandID = "matchBracket"
	cmdDefinition    commandID = "definition"
	cmdBack          commandID = "back"
	cmdForward       commandID = "forward"
	cmdJumpBookmark  commandID = "jumpBookmark"
	cmdSetBookmark   commandID = "setBookmark"
	cmdClearBookmark commandID = "clearBookmark"
	cmdLineStart     commandID = "lineStart"
	cmdLineEnd       commandID = "lineEnd"
	cmdFileStart     commandID = "fileStart"
	cmdFileEnd       commandID = "fileEnd"
	cmdViewTop       commandID = "viewTop"
	cmdViewBottom    commandID = "viewBottom"

	cmdPackageSymbols   commandID = "packageSymbols"
	cmdWorkspaceSymbols commandID = "workspaceSymbols"
	cmdReferences       commandID = "references"
	cmdReferenceResults commandID = "referenceResults"

	cmdDebug         commandID = "debug"
	cmdRun           commandID = "run"
	cmdRunTerminal   commandID = "runTerminal"
	cmdDebugTerminal commandID = "debugTerminal"
	cmdSendCtrlP     commandID = "sendCtrlP"
	cmdStop          commandID = "stop"
	cmdArguments     commandID = "arguments"

	cmdBuild          commandID = "build"
	cmdTarget         commandID = "target"
	cmdMessages       commandID = "messages"
	cmdProblems       commandID = "problems"
	cmdProblemDetails commandID = "problemDetails"
	cmdPrevError      commandID = "prevError"
	cmdNextError      commandID = "nextError"
	cmdBuildAs        commandID = "buildAs"
	cmdDiagnostics    commandID = "diagnostics"

	cmdBreak    commandID = "break"
	cmdStepIn   commandID = "stepIn"
	cmdNext     commandID = "next"
	cmdStepOut  commandID = "stepOut"
	cmdStack    commandID = "callStack"
	cmdWatch    commandID = "watch"
	cmdEvaluate commandID = "evaluate"
	cmdLocals   commandID = "locals"

	cmdColors          commandID = "colors"
	cmdAutoIdentifiers commandID = "automaticIdentifiers"
	cmdNumbers         commandID = "numbers"
	cmdTabWidth        commandID = "tabWidth"
	cmdRestart         commandID = "restart"

	cmdNextWindow     commandID = "nextWindow"
	cmdPrevWindow     commandID = "prevWindow"
	cmdWindowSelector commandID = "windowSelector"
	cmdTile           commandID = "tile"
	cmdCascade        commandID = "cascade"
	cmdZoom           commandID = "zoom"
	cmdAdjust         commandID = "adjust"
	cmdClose          commandID = "close"
	cmdCloseAll       commandID = "closeAll"
	cmdScreen         commandID = "screen"

	cmdAbout commandID = "about"
	cmdHelp  commandID = "help"
	cmdHover commandID = "hover"
)

// A promptID identifies a dialog. Command-backed dialogs share their
// command's spelling so they can use its label and help.
type promptID string

const (
	promptNew              = promptID(cmdNew)
	promptDrawExamples     = promptID(cmdDrawExamples)
	promptNewGraphics      = promptID(cmdNewGraphics)
	promptOpen             = promptID(cmdOpen)
	promptQuick            = promptID(cmdQuick)
	promptRecent           = promptID(cmdRecent)
	promptSave             = promptID(cmdSave)
	promptCopy             = promptID(cmdCopy)
	promptReload           = promptID(cmdReload)
	promptOpenWorkspace    = promptID(cmdOpenWorkspace)
	promptFind             = promptID(cmdFind)
	promptReplace          = promptID(cmdReplace)
	promptFindFiles        = promptID(cmdFindFiles)
	promptPalette          = promptID(cmdPalette)
	promptGoToLine         = promptID(cmdGoToLine)
	promptPackageSymbols   = promptID(cmdPackageSymbols)
	promptWorkspaceSymbols = promptID(cmdWorkspaceSymbols)
	promptReferences       = promptID(cmdReferences)
	promptReferenceResults = promptID(cmdReferenceResults)
	promptArguments        = promptID(cmdArguments)
	promptTarget           = promptID(cmdTarget)
	promptBuildAs          = promptID(cmdBuildAs)
	promptStack            = promptID(cmdStack)
	promptWatch            = promptID(cmdWatch)
	promptEvaluate         = promptID(cmdEvaluate)
	promptLocals           = promptID(cmdLocals)
	promptAbout            = promptID(cmdAbout)
	promptTabWidth         = promptID(cmdTabWidth)
	promptWindowSelector   = promptID(cmdWindowSelector)

	promptWatches           promptID = "watches"
	promptResult            promptID = "evaluationResult"
	promptProject           promptID = "project"
	promptDiscard           promptID = "discard"
	promptEndings           promptID = "endings"
	promptExternal          promptID = "external"
	promptBookmarks         promptID = "bookmarks"
	promptReplaceExecutable promptID = "replaceExecutable"
	promptScanning          promptID = "scanning"
	promptFileResults       promptID = "fileResults"
	promptReviewReplace     promptID = "reviewReplace"
	promptConfirmReplace    promptID = "confirmReplace"
)

// View names also serve as window titles.
const (
	viewHelp       = "Help"
	viewUserScreen = "User Screen"
	viewMessages   = "Messages"
	viewProblems   = "Live Problems"
)

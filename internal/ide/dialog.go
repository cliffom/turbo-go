package ide

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/project"
)

type dialogState struct {
	change          project.DiskChange
	exampleIndex    int
	browse          *browseResults
	tabDraft        int
	paletteID       commandID
	windowRows      []int
	windowIndex     int
	watchIndex      int
	evaluated       string
	localIndex      int
	localOffset     int
	navigationOwner inputOwner
	parent          *dialogState
	executable      *project.Destination
	progress        <-chan int
	scanned         int
	topic           *contextHelp // Closing or replacing a picker also closes its help.
	bookmarkAction  commandID
	bookmarkDigit   int
	bookmarkConfirm bool
	area            project.SearchArea
	searchOptions   search
	formState
	newText       textField
	optionCursor  int
	preview       []replacement
	review        *replaceReview
	promptEach    bool
	previewIndex  int
	previewLabels pathLabels
	picker        *picker
	prompt        promptID
	pending       commandID
	textField
}

type textField struct {
	input   []rune
	caret   int
	problem string
	limit   int
}

var prompts = map[promptID]struct{ title, hint string }{
	promptCopy:          {"Save a Copy", "Enter a new path. Keep editing the original."},
	promptOpenWorkspace: {"Open Workspace", "Enter a project directory or file path"},
	promptReload:        {"Reload from Disk", "Reload and lose unsaved edits?"},
	promptExternal:      {"File changed on disk", "Keep leaves disk and editor alone."},
	promptEndings:       {"Mixed line endings", "Convert all lines and save?"},
	promptNewGraphics:   {"New Graphics Project", "Use a new directory in an existing folder."},
	promptNew:           {"New Project", "Use a new directory in an existing folder, e.g. ~/hello"},
	promptProject:       {"Save Program", "New directory for main.go and go.mod. Parent must exist."},
	promptSave:          {"Save As", "Save to a new file and edit it instead."},
	promptFindFiles:     {"Find in Files", ""},
	promptFind:          {"Find", ""},
	promptGoToLine:      {"Go to Line", ""},
	promptReplace:       {"Replace", ""},
	promptDiscard:       {"Unsaved changes", "Save changes before closing?"},
}

func (d *textField) typeInput(text string) {
	if d.limit > 0 && strings.IndexFunc(text, unicode.IsControl) >= 0 {
		d.problem = "Use one line without tabs"
		return
	}
	if d.limit > 0 && len(text)+len(string(d.input)) > d.limit {
		d.problem = fmt.Sprintf("Limit is %d bytes", d.limit)
		return
	}
	text = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, text)
	r := []rune(text)
	d.input = append(d.input[:d.caret], append(r, d.input[d.caret:]...)...)
	d.caret += len(r)
	d.problem = ""
}

func (a *app) activeForm() (form, bool) {
	if a.picker != nil {
		return a.pickerForm(), true
	}
	switch a.prompt {
	case promptNew, promptNewGraphics, promptSave, promptCopy, promptProject, promptOpenWorkspace, promptGoToLine:
		return a.entryForm(), true
	case promptArguments, promptBuildAs, promptReplaceExecutable:
		return a.commandForm(), true
	case promptBookmarks:
		return a.bookmarkForm(), true
	case promptAbout:
		return a.aboutForm(), true
	case promptTabWidth:
		return a.tabWidthForm(), true
	case promptDrawExamples:
		return a.graphicsExamplesForm(), true
	case promptWindowSelector:
		return a.windowSelectorForm(), true
	case promptPalette:
		return a.paletteForm(), true
	case promptWatch, promptEvaluate:
		return a.expressionForm(), true
	case promptWatches, promptResult:
		return a.localsForm(), true
	case promptStack:
		return a.stackForm(), true
	case promptLocals:
		return a.localsForm(), true
	case promptDiscard, promptReload, promptEndings, promptExternal:
		return a.decisionForm(), true
	case promptFindFiles, promptScanning:
		return a.fileSearchForm(), true
	case promptPackageSymbols, promptWorkspaceSymbols, promptReferences, promptReferenceResults:
		return a.browseForm(), true
	case promptFileResults:
		return a.resultsForm(), true
	case promptReviewReplace:
		return a.proposalForm(), true
	case promptConfirmReplace:
		return a.previewForm(), true
	case promptFind, promptReplace:
		return a.searchForm(), true
	}
	return form{}, false
}

func (a *app) dialogKey(k *tcell.EventKey) {
	if (a.prompt == promptTarget || a.copyingGraphics()) && k.Key() == tcell.KeyCtrlC {
		a.cancelDialog()
		return
	}
	if a.prompt == promptWindowSelector && k.Key() == tcell.KeyRune && k.Modifiers() == 0 && k.Rune() >= '1' && k.Rune() <= '9' {
		if i := slices.Index(a.windowRows, int(k.Rune()-'1')); i >= 0 {
			a.focusWindowRow(i)
		}
		return
	}
	f, ok := a.activeForm()
	if !ok {
		return
	}
	// A queued Enter or Run mnemonic cannot activate a newly enabled Copy.
	if a.prompt == promptPalette && a.paletteID == cmdClipCopy && !k.When().After(a.discoveryEnded) {
		f.buttons[0].run = nil
	}
	if !f.handle(k) {
		a.cancelDialog()
	}
}

func (f *textField) edit(k *tcell.EventKey) {
	f.problem = ""
	switch k.Key() {
	case tcell.KeyLeft:
		f.caret = max(0, f.caret-1)
	case tcell.KeyRight:
		f.caret = min(len(f.input), f.caret+1)
	case tcell.KeyHome:
		f.caret = 0
	case tcell.KeyEnd:
		f.caret = len(f.input)
	case tcell.KeyCtrlU:
		f.input = nil
		f.caret = 0
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if f.caret > 0 {
			f.caret--
			f.input = append(f.input[:f.caret], f.input[f.caret+1:]...)
		}
	case tcell.KeyDelete:
		if f.caret < len(f.input) {
			f.input = append(f.input[:f.caret], f.input[f.caret+1:]...)
		}
	case tcell.KeyRune:
		f.typeInput(string(k.Rune()))
	}
}

func (a *app) confirm(choice rune) {
	switch choice {
	case 's':
		parent := a.dialogState
		a.dialogState = dialogState{}
		if a.save(a.dialogDocument()) {
			a.advanceBatch()
		} else if a.prompt == promptSave {
			a.parent = &parent
		}
	case 'd':
		a.dialogState = dialogState{}
		a.advanceBatch()
	}
}

func (a *app) goToLine(input string) {
	d := a.dialogDocument()
	line, err := strconv.ParseUint(input, 10, strconv.IntSize-1)
	origin := a.bookmark()
	if err != nil || !d.Jump(int(line), 1) {
		a.problem = fmt.Sprintf("Enter a line from 1 to %d", d.Len())
		return
	}
	a.finishJump(origin)
	a.dialogState = dialogState{}
}

func (a *app) submit() {
	input := string(a.input)
	if a.prompt == promptGoToLine {
		a.goToLine(strings.TrimSpace(input))
		return
	}
	if input == "" {
		a.problem = "Enter a value or press Esc"
		return
	}
	if a.prompt == promptOpenWorkspace {
		path, err := project.Resolve(input)
		if err != nil {
			a.problem = pathError(err)
			return
		}
		a.dialogState = dialogState{}
		a.beginBatch(cmdOpenWorkspace, path)
		return
	}
	if err := a.submitPath(input); err != nil {
		a.problem = pathError(err)
		return
	}
	if a.copyingGraphics() {
		return
	}
	next := a.pending
	a.dialogState = dialogState{}
	if a.batch != nil {
		a.advanceBatch()
		return
	}
	a.view = ""
	if next != "" {
		a.execute(next)
	}
}

func (a *app) submitPath(path string) error {
	d := a.dialogDocument()
	file := a.prompt == promptSave || a.prompt == promptCopy
	if file && !filepath.IsAbs(path) && !strings.HasPrefix(path, "~/") {
		path = filepath.Join(a.fileDir(d), path)
	}
	path, err := project.Resolve(path)
	if err != nil {
		return err
	}
	// A missing destination can still be owned by an open buffer if a
	// file or its directory was removed outside the editor.
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	path = filepath.Join(parent, filepath.Base(path))
	var reserved []string
	if file {
		if a.lookup(path) != nil {
			return fmt.Errorf("file already open • %s", filepath.Base(path))
		}
		for _, open := range a.windows {
			reserved = append(reserved, open.path)
		}
	} else {
		for _, name := range []string{"main.go", "go.mod"} {
			if a.lookup(filepath.Join(path, name)) != nil {
				return fmt.Errorf("file already open • %s", name)
			}
		}
	}
	switch a.prompt {
	case promptNewGraphics:
		a.startGraphics(path)
		return nil
	case promptNew:
		path, err = project.New(path)
	case promptProject:
		path, err = project.Create(path, d.Text())
	case promptCopy, promptSave:
		err = project.SaveNew(path, d.Text(), reserved...)
	}
	if err != nil {
		return err
	}
	a.lang.diskChanged(path)
	if a.prompt == promptCopy {
		a.status = "Saved copy • " + filepath.Base(path)
		return nil
	}
	if a.prompt == promptProject || a.prompt == promptNew {
		a.setTarget(project.NewProgramTarget(path))
	}
	if a.prompt == promptSave || a.prompt == promptProject {
		// Keep the window's cursor, undo history and breakpoints.
		d.path, d.openedFrom = path, ""
		d.acknowledged = project.DiskChange{}
		d.saved = project.Revision{Text: d.Text()}
		a.recent.Remember(d.path)
		a.autoTarget(d.path)
		a.status = "Saved " + filepath.Base(path)
		return nil
	}
	if err := a.open(path); err != nil {
		return err
	}
	a.view, a.status = "", ""
	return nil
}

func (a *app) reviewName(d *document, width int) string {
	title := a.windowName(d)
	if uniseg.StringWidth(title) <= width {
		return title
	}
	pos := fmt.Sprintf("#%d ", slices.Index(a.windows, d)+1)
	return pos + shortName(title, width-len(pos))
}

func (a *app) drawField(x, y, width int, f *textField) { a.paintField(x, y, width, f, true) }
func (a *app) paintField(x, y, width int, f *textField, focused bool) (bool, bool) {
	input := string(f.input)
	fullLength := len(input)
	before := string(f.input[:f.caret])
	col := uniseg.StringWidth(before)
	// Advance by whole grapheme clusters so the caret stays in the field.
	g := uniseg.NewGraphemes(before)
	for col > width-3 && g.Next() {
		col -= g.Width()
		input = input[len(g.Str()):]
	}
	hiddenLeft, hiddenRight := len(input) < fullLength, widthOf(input) > width-2
	a.fill(x, y, width, a.palette[inputText])
	if hiddenLeft {
		a.put(x, y, 1, "‹", a.palette[inputText])
	}
	if hiddenRight {
		a.put(x+width-1, y, 1, "›", a.palette[inputText])
	}
	a.put(x+1, y, width-2, input, a.palette[inputText])
	if focused {
		a.screen.ShowCursor(x+1+col, y)
	}
	return hiddenLeft, hiddenRight
}

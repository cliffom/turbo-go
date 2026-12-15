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
	topic           *contextHelp // Closing or replacing a picker also closes its help.
	bookmarkAction  string
	bookmarkDigit   int
	bookmarkConfirm bool
	area            project.SearchArea
	searchOptions   search
	formState
	newText         textField
	optionCursor    int
	preview         []replacement
	review          *replaceReview
	promptEach      bool
	previewTop      int
	picker          *picker
	prompt, pending string
	textField
}

type textField struct {
	input   []rune
	caret   int
	problem string
}

var prompts = map[string]struct{ title, hint string }{
	"newFile":       {"New File", "Enter a new path for an empty file"},
	"copy":          {"Save a Copy", "Enter a new path. Keep editing the original."},
	"openWorkspace": {"Open Workspace", "Enter a project directory or file path"},
	"reload":        {"Reload from Disk", "Replace unsaved edits?"},
	"endings":       {"Mixed line endings", "Convert all lines and save?"},
	"new":           {"New Program", "Enter a new directory, e.g. ~/turbo-hello"},
	"project":       {"Save Program", "Enter a new directory for main.go and go.mod"},
	"save":          {"Save As", "Enter a new file path, e.g. ~/main.go"},
	"findFiles":     {"Find in Files", ""},
	"find":          {"Find", ""},
	"goToLine":      {"Go to Line", ""},
	"replace":       {"Replace", ""},
	"discard":       {"Unsaved changes", "Save changes before closing?"},
}

func (d *textField) typeInput(text string) {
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
	switch a.prompt {
	case "new", "newFile", "save", "copy", "project", "openWorkspace", "goToLine":
		return a.entryForm(), true

	case "find", "replace":
		return a.searchForm(), true
	}
	return form{}, false
}

func (a *app) dialogKey(k *tcell.EventKey) {
	if a.review != nil && k.Key() == tcell.KeyEsc {
		a.endReview("Cancelled")
		return
	}
	if a.prompt == "reviewReplace" {
		a.reviewKey(k)
		return
	}
	if a.prompt == "fileResults" && k.Key() != tcell.KeyEsc {
		a.fileResultsKey(k)
		return
	}
	if (a.prompt == "scanning" || a.pending == "findFiles") && k.Key() != tcell.KeyEsc {
		return
	}
	if f, ok := a.activeForm(); ok && f.handle(k) {
		return
	}
	if a.prompt == "findFiles" && a.recallText(&a.textField, a.queries, k.Key()) {
		return
	}
	if k.Key() == tcell.KeyEsc || (a.prompt == "target" && k.Key() == tcell.KeyCtrlC) {
		a.stopScan()
		a.cancelBatch()
		return
	}
	if a.prompt == "bookmarks" {
		a.bookmarkKey(k)
		return
	}
	if a.prompt == "discard" {
		if k.Key() == tcell.KeyRune {
			a.confirm(unicode.ToLower(k.Rune()))
		}
		return
	}
	if a.prompt == "endings" {
		if k.Key() != tcell.KeyRune || k.Modifiers()&^tcell.ModShift != 0 {
			return
		}
		switch choice := unicode.ToLower(k.Rune()); choice {
		case 'l', 'w':
			endings := project.LF
			if choice == 'w' {
				endings = project.CRLF
			}
			a.dialogState = dialogState{}
			if a.saveWithEndings(a.current(), endings) {
				a.view = ""
			}
		case 'c':
			a.prompt = "copy"
		}
		return
	}
	if a.prompt == "reload" {
		if k.Key() == tcell.KeyRune {
			switch unicode.ToLower(k.Rune()) {
			case 'r':
				a.reload()
			case 'c':
				a.prompt = "copy"
			}
		}
		return
	}
	if a.picker != nil && a.pickerKey(k) {
		return
	}
	if a.searchKey(k) {
		return
	}
	if k.Key() == tcell.KeyEnter {
		a.submit()
		return
	}
	before := len(a.input)
	a.edit(k)
	if len(a.input) != before {
		a.inputChanged()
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
		a.dialogState = dialogState{}
		if a.save(a.dialogDocument()) {
			a.advanceBatch()
		}
	case 'd':
		a.dialogState = dialogState{}
		a.advanceBatch()
	}
}

func (a *app) goToLine(input string) {
	d := a.current()
	line, err := strconv.ParseUint(input, 10, strconv.IntSize-1)
	origin := a.bookmark()
	if err != nil || !d.Jump(int(line), 1) {
		a.problem = fmt.Sprintf("Enter a line number from 1 to %d", d.Len())
		return
	}
	if a.bookmark() != origin {
		a.lang.recordJump(origin)
	}
	a.dialogState = dialogState{}
	a.status = ""
}

func (a *app) submit() {
	input := strings.TrimSpace(string(a.input))
	if a.prompt == "goToLine" {
		a.goToLine(input)
		return
	}
	if input == "" {
		a.problem = "Enter a value or press Esc to cancel"
		return
	}
	if a.prompt == "openWorkspace" {
		path, err := project.Resolve(input)
		if err != nil {
			a.problem = pathError(err)
			return
		}
		a.dialogState = dialogState{}
		a.beginBatch("openWorkspace", path)
		return
	}
	if err := a.submitPath(input); err != nil {
		a.problem = pathError(err)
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
	file := a.prompt == "save" || a.prompt == "newFile" || a.prompt == "copy"
	if file && d.path != "" && !filepath.IsAbs(path) && !strings.HasPrefix(path, "~/") {
		path = filepath.Join(filepath.Dir(d.path), path)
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
			return fmt.Errorf("%s is already open", filepath.Base(path))
		}
		for _, open := range a.windows {
			reserved = append(reserved, open.path)
		}
	} else {
		for _, name := range []string{"main.go", "go.mod"} {
			if a.lookup(filepath.Join(path, name)) != nil {
				return fmt.Errorf("%s is already open", name)
			}
		}
	}
	switch a.prompt {
	case "new":
		path, err = project.New(path)
	case "project":
		path, err = project.Create(path, d.Text())
	case "newFile":
		err = project.SaveNew(path, "", reserved...)
	case "copy", "save":
		err = project.SaveNew(path, d.Text(), reserved...)
	}
	if err != nil {
		return err
	}
	a.lang.diskChanged(path)
	if a.prompt == "copy" {
		a.status = "Saved copy • " + filepath.Base(path)
		return nil
	}
	if a.prompt == "project" || a.prompt == "new" {
		a.setTarget(project.NewProgramTarget(path))
	}
	if a.prompt == "save" || a.prompt == "project" {
		// Keep the window's cursor, undo history and breakpoints.
		d.path, d.openedFrom = path, ""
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

func (a *app) dialog(w, h int) {
	if a.prompt == "bookmarks" {
		a.drawBookmarks(w, h)
		return
	}
	if a.prompt == "reviewReplace" {
		a.drawProposal(w, h)
		return
	}
	if a.prompt == "fileResults" {
		a.drawFileResults(w, h)
		return
	}
	if f, ok := a.activeForm(); ok {
		a.drawForm(w, h, f)
		return
	}
	if a.prompt == "findFiles" || a.prompt == "scanning" {
		a.drawFileSearch(w, h)
		return
	}
	if a.prompt == "confirmReplace" {
		a.drawPreview(w, h)
		return
	}
	if a.picker != nil {
		a.drawPicker(w, h)
		return
	}
	width := min(w-6, 62)
	x, y := (w-width)/2, h/2-3
	spec := prompts[a.prompt]
	if a.prompt == "goToLine" {
		spec.hint = fmt.Sprintf("Line number (1 to %d)", a.current().Len())
	}
	if a.prompt == "reload" {
		spec.title = "Reload • " + shortName(a.windowName(a.current()), width-16)
	}
	if (a.prompt == "copy" || a.prompt == "save") && a.dialogDocument().saved.Endings == project.Mixed {
		spec.hint = "New file will use LF endings"
	}
	if a.prompt == "discard" {
		d := a.dialogDocument()
		spec.title = "Unsaved • " + a.reviewName(d, width-16)
	}
	a.box(x, y, width, 7, " "+spec.title+" ", a.palette[dialogText], raisedFrame)
	a.put(x+3, y+1, width-6, spec.hint, a.palette[dialogText])
	if a.prompt == "endings" {
		a.screen.HideCursor()
		a.put(x+2, y+3, width-4, "[L] LF   [W] Windows CRLF", a.palette[dialogText].Bold(true))
		a.put(x+2, y+4, width-4, "[C] Save a Copy   [Esc] Cancel", a.palette[dialogText])
		return
	}
	if a.prompt == "reload" {
		a.screen.HideCursor()
		a.put(x+2, y+3, width-4, "[R] Reload   [C] Save a Copy", a.palette[dialogText].Bold(true))
		a.put(x+2, y+4, width-4, "[Esc] Cancel", a.palette[dialogText])
		return
	}
	if a.prompt == "discard" {
		a.screen.HideCursor()
		buttons := "[S] Save   [D] Discard   [Esc] Cancel"
		if len(buttons) > width-4 {
			buttons = "S Save  D Discard  Esc Cancel"
		}
		a.put(x+2, y+3, width-4, buttons, a.palette[dialogText].Bold(true))
		return
	}
	a.inputField(x+2, y+3, width-4)
	if a.prompt == "newFile" || a.prompt == "save" || a.prompt == "copy" {
		if path := a.dialogDocument().path; path != "" {
			a.put(x+3, y+2, width-6, shortName(filepath.Dir(path), width-6), a.palette[dialogText])
		}
	}
	if a.problem != "" {
		a.put(x+3, y+5, width-6, fmt.Sprintf("! %s", a.problem), a.palette[diagnosticText].Bold(true))
	}
}

func (a *app) inputField(x, y, width int) { a.drawField(x, y, width, &a.textField) }

func (a *app) drawField(x, y, width int, f *textField) { a.paintField(x, y, width, f, true) }
func (a *app) paintField(x, y, width int, f *textField, focused bool) {
	input := string(f.input)
	before := string(f.input[:f.caret])
	col := uniseg.StringWidth(before)
	// Advance by whole grapheme clusters so the caret stays in the field.
	g := uniseg.NewGraphemes(before)
	for col > width-3 && g.Next() {
		col -= g.Width()
		input = input[len(g.Str()):]
	}
	a.fill(x, y, width, a.palette[inputText])
	a.put(x+1, y, width-2, input, a.palette[inputText])
	if focused {
		a.screen.ShowCursor(x+1+col, y)
	}
}

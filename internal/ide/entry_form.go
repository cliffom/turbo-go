package ide

import (
	"fmt"
	"path/filepath"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) cancelDialog() {
	if a.review != nil {
		a.endReview("Cancelled")
		return
	}
	a.interruptNavigation()
	a.stopScan()
	a.cancelBatch()
}

func (a *app) cancelButton() formButton { return formButton{"Cancel", 'n', a.cancelDialog} }
func (a *app) helpButton() formButton {
	return formButton{"Help", 'h', func() { a.key(tcell.NewEventKey(tcell.KeyF1, 0, 0)) }}
}

func (a *app) entryForm() form {
	spec := prompts[a.prompt]
	f := form{formState: &a.formState, title: spec.title, lines: []string{spec.hint}}
	short := "Path"
	label, verb, key := "File name", "Save", 's'
	d := a.dialogDocument()
	switch a.prompt {
	case "goToLine":
		f.width = 44
		short = "Line"
		label, verb, key = "Line number", "OK", 'o'
		f.lines = []string{fmt.Sprintf("Line number (1 to %d)", d.Len())}
	case "new", "project":
		label = "Directory"
		if a.prompt == "new" {
			verb, key = "Create", 'c'
		}
	case "openWorkspace":
		label, verb, key = "Path", "Open", 'o'
	default:
		if a.prompt == "newFile" {
			verb, key = "Create", 'c'
		}
		if a.prompt == "copy" {
			verb, key = "Copy", 'c'
		}
		if d.path != "" {
			f.lines = append(f.lines, shortName(filepath.Dir(d.path), a.formWidth(64)-4))
		}
		if a.prompt != "newFile" && d.saved.Endings == project.Mixed {
			f.lines = append(f.lines, "New file will use LF endings")
		}
	}
	if width := a.formWidth(64) - 4; widthOf(f.lines[0]) > width {
		f.lines = append(wrapDoc(f.lines[0], width), f.lines[1:]...)
	}
	f.fields = []formField{{label, short, &a.textField, nil}}
	f.buttons = []formButton{{verb, key, func() { a.focus = 0; a.submit() }}, a.cancelButton(), a.helpButton()}
	return f
}

func (a *app) decisionForm() form {
	spec := prompts[a.prompt]
	f := form{formState: &a.formState, title: spec.title, lines: []string{spec.hint}}
	name := a.reviewName(a.dialogDocument(), a.formWidth(64)-16)
	copyButton := formButton{"Save a Copy", 'c', func() { a.dialogState = dialogState{prompt: "copy"} }}
	switch a.prompt {
	case "discard":
		f.title = "Unsaved • " + name
		f.buttons = []formButton{{"Save", 's', func() { a.confirm('s') }}, {"Discard", 'd', func() { a.confirm('d') }}, a.cancelButton()}
	case "reload":
		f.title = "Reload • " + name
		f.buttons = []formButton{a.cancelButton(), {"Reload", 'r', a.reload}, copyButton}
	case "endings":
		f.lines = append([]string{name}, f.lines...)
		save := func(e project.LineEnding) func() {
			return func() {
				a.dialogState = dialogState{}
				if a.saveWithEndings(a.current(), e) {
					a.view = ""
				}
			}
		}
		f.buttons = []formButton{a.cancelButton(), {"LF", 'l', save(project.LF)}, {"Windows CRLF", 'w', save(project.CRLF)}, copyButton}
	}
	if a.prompt == "discard" {
		f.extra = buttonHints(f.buttons[:2])
	} else {
		f.extra = buttonHints(f.buttons[1:])
	}
	return f
}

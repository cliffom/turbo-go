package ide

import (
	"fmt"
	"os"

	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) cancelDialog() {
	if a.browse != nil {
		a.dismissLanguage()
	}
	if a.parent != nil {
		a.dialogState = *a.parent
		return
	}
	if a.review != nil {
		a.endReview("Cancelled")
		return
	}
	if a.prompt == "target" && a.results != nil && a.target.Dir == "" && a.targetHint == "" {
		a.targetHint = "Scan stopped"
	}
	a.interruptNavigation()
	a.stopScan()
	a.cancelBatch()
}

func (a *app) cancelButton() formButton { return formButton{markedLabel("Ca&ncel"), a.cancelDialog} }
func (a *app) helpButton() formButton {
	return formButton{markedLabel("&Help"), func() { a.openContext() }}
}

func (a *app) entryForm() form {
	spec := prompts[a.prompt]
	f := form{formState: &a.formState, title: spec.title}
	base := ""
	short := "Path"
	label, verb := "File name", "&Save"
	d := a.dialogDocument()
	switch a.prompt {
	case "goToLine":
		f.width = 44
		short = "Line"
		label, verb = "Line number", "&OK"
		if a.problem == "" {
			f.notice = fmt.Sprintf("Valid range 1 to %d", d.Len())
		}
	case "new", "project":
		label = "Directory"
		if a.prompt == "new" {
			verb = "&Create"
			f.lines = []string{"Selects the new module for Build and Run."}
		} else if a.pending != "" {
			f.lines = []string{"Saving resumes " + commandByID(a.pending).label + "."}
		}
	case "openWorkspace":
		label, verb = "Path", "&Open"
		f.lines = []string{"Review unsaved edits before switching workspaces."}
	default:
		if a.prompt == "save" && d.path == "" {
			spec.hint = "Choose a file name for this draft."
		}
		if a.prompt == "save" && a.parent != nil {
			spec.hint = "Save to a new file before closing. Esc returns to review."
		}
		if a.prompt == "newFile" {
			verb = "&Create"
		}
		if a.prompt == "copy" {
			verb = "&Copy"
		}
		base = a.fileDir(d)
		if a.prompt != "newFile" && d.saved.Endings == project.Mixed {
			f.lines = append(f.lines, "New file will use LF endings")
		}
	}
	if a.prompt != "goToLine" {
		width := a.formInner(64)
		if base == "" {
			base, _ = os.Getwd()
			if base == "" {
				base = "Unavailable • use an absolute path"
			}
		}
		lines := wrapDoc(spec.hint, width)
		for _, line := range f.lines {
			lines = append(lines, wrapDoc(line, width)...)
		}
		f.lines = append(lines, "Base: "+shortName(base, width-6))
	}
	f.fields = []formField{{label: label, short: short, value: &a.textField}}
	f.buttons = []formButton{{markedLabel(verb), func() { a.focus = 0; a.submit() }}, a.cancelButton(), a.helpButton()}
	return f
}

func (a *app) decisionForm() form {
	spec := prompts[a.prompt]
	f := form{formState: &a.formState, title: spec.title, lines: []string{spec.hint}}
	name := a.reviewName(a.dialogDocument(), a.formInner(64)-16)
	copyButton := formButton{markedLabel("Save a &Copy"), func() {
		parent := a.dialogState
		a.dialogState = dialogState{prompt: "copy", parent: &parent}
	}}
	switch a.prompt {
	case "discard":
		f.title = "Unsaved • " + name
		f.buttons = []formButton{{markedLabel("&Save"), func() { a.confirm('s') }}, {markedLabel("&Discard"), func() { a.confirm('d') }}, a.cancelButton()}
	case "reload":
		f.title = "Reload • " + name
		f.buttons = []formButton{a.cancelButton(), {markedLabel("&Reload"), a.reload}, copyButton}
	case "endings":
		f.lines = []string{name, spec.hint, "Save a Copy writes LF."}
		save := func(e project.LineEnding) func() {
			return func() {
				a.dialogState = dialogState{}
				if a.saveWithEndings(a.current(), e) {
					a.view = ""
				}
			}
		}
		f.buttons = []formButton{a.cancelButton(), {markedLabel("&LF"), save(project.LF)}, {markedLabel("&Windows CRLF"), save(project.CRLF)}, copyButton}
	}
	if a.prompt == "discard" {
		f.extra = buttonHints(f.buttons[:2])
	} else {
		f.extra = buttonHints(f.buttons[1:])
	}
	return f
}

package ide

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/project"
)

type dialogState struct {
	prompt, pending string
	input           []rune
	caret           int
	problem         string
}

var prompts = map[string]struct{ title, hint string }{
	"new":     {"New Program", "Enter a new directory, e.g. ~/turbo-hello"},
	"project": {"Save Program", "Enter a new directory for main.go and go.mod"},
	"open":    {"Open", "Enter a Go file or a module directory"},
	"save":    {"Save As", "Enter a new file path, e.g. ~/main.go"},
	"find":    {"Find", "Search forward, wrapping at the end"},
	"discard": {"Unsaved changes", "Save your changes before leaving?"},
}

func (d *dialogState) typeInput(text string) {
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

func (a *app) dialogKey(k *tcell.EventKey) {
	if k.Key() == tcell.KeyEsc {
		a.dialogState = dialogState{}
		return
	}
	if a.prompt == "discard" {
		if k.Key() == tcell.KeyRune {
			a.confirm(unicode.ToLower(k.Rune()))
		}
		return
	}
	a.problem = ""
	switch k.Key() {
	case tcell.KeyEnter:
		a.submit()
	case tcell.KeyLeft:
		a.caret = max(0, a.caret-1)
	case tcell.KeyRight:
		a.caret = min(len(a.input), a.caret+1)
	case tcell.KeyHome:
		a.caret = 0
	case tcell.KeyEnd:
		a.caret = len(a.input)
	case tcell.KeyCtrlU:
		a.input = nil
		a.caret = 0
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.caret > 0 {
			a.caret--
			a.input = append(a.input[:a.caret], a.input[a.caret+1:]...)
		}
	case tcell.KeyDelete:
		if a.caret < len(a.input) {
			a.input = append(a.input[:a.caret], a.input[a.caret+1:]...)
		}
	case tcell.KeyRune:
		a.typeInput(string(k.Rune()))
	}
}

func (a *app) confirm(choice rune) {
	next := a.pending
	switch choice {
	case 's':
		a.dialogState = dialogState{}
		if a.buf.path == "" {
			a.prompt = "save"
			a.pending = next
			return
		}
		if a.save() {
			a.execute(next)
		}
	case 'y', 'd':
		a.dialogState = dialogState{}
		if next == "exit" {
			a.exiting = true
		} else {
			a.prompt = next
		}
	case 'n':
		a.dialogState = dialogState{}
	}
}

func (a *app) submit() {
	input := string(a.input)
	if a.prompt != "find" {
		input = strings.TrimSpace(input)
	}
	if input == "" {
		a.problem = "Enter a value or press Esc to cancel"
		return
	}
	var err error
	if a.prompt == "find" {
		err = a.buf.Find(input)
	} else {
		err = a.submitPath(input)
	}
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			err = pe.Err
		}
		a.problem = err.Error()
		return
	}
	next := a.pending
	a.dialogState = dialogState{}
	if next != "" {
		a.execute(next)
	}
}

func (a *app) submitPath(path string) error {
	path, err := project.Resolve(path)
	if err != nil {
		return err
	}
	switch a.prompt {
	case "new":
		path, err = project.New(path)
	case "project":
		path, err = project.Create(path, a.buf.Text())
	case "save":
		err = project.SaveNew(path, a.buf.Text())
	}
	if err != nil {
		return err
	}
	if a.prompt == "save" || a.prompt == "project" {
		// Keep the scratch buffer's cursor, undo history and breakpoints.
		a.buf.path = path
		if resolved, err := filepath.EvalSymlinks(path); err == nil {
			a.buf.path = resolved
		}
		a.buf.saved = a.buf.Text()
		a.status = "Saved " + filepath.Base(path)
		return nil
	}
	b, err := openFile(path)
	if err != nil {
		return err
	}
	a.buf = b
	a.view, a.status = "", ""
	return nil
}

func (a *app) dialog(w, h int) {
	width := min(w-6, 62)
	x, y := (w-width)/2, h/2-3
	spec := prompts[a.prompt]
	a.box(x, y, width, 7, " "+spec.title+" ", paper, true)
	a.put(x+3, y+1, width-6, spec.hint, paper)
	if a.prompt == "discard" {
		a.screen.HideCursor()
		a.put(x+2, y+3, width-4, "[S] Save   [D] Discard   [Esc] Cancel", paper.Bold(true))
		return
	}
	input := string(a.input)
	before := string(a.input[:a.caret])
	col := uniseg.StringWidth(before)
	// Advance by whole grapheme clusters so the caret stays in the field.
	g := uniseg.NewGraphemes(before)
	for col > width-7 && g.Next() {
		col -= g.Width()
		input = input[len(g.Str()):]
	}
	a.fill(x+2, y+3, width-4, code)
	a.put(x+3, y+3, width-6, input, code)
	a.screen.ShowCursor(x+3+col, y+3)
	if a.problem != "" {
		a.put(x+3, y+5, width-6, fmt.Sprintf("! %s", a.problem), hot.Bold(true))
	}
}

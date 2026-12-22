package ide

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

type cursorState struct {
	doc                 *document
	row, col, top, left int
	anchor              editor.Position
}

func (a *app) acceptingInput() bool {
	return a.acceptingInputIn(a.view)
}

func (a *app) acceptingInputIn(view string) bool {
	j := a.job
	return view == viewUserScreen && j != nil && j.program == nil && j.running && !j.stopping && !j.eof && a.paused == nil
}

func (a *app) appendOutput(chunk string) {
	a.output += chunk
	if len(a.output) > 64*1024 {
		a.output = a.output[len(a.output)-64*1024:]
		for len(a.output) > 0 && !utf8.RuneStart(a.output[0]) {
			a.output = a.output[1:]
		}
	}
}

// programKey handles the editable draft. Only Enter can submit text, even
// when a paste contains terminal commands or line breaks.
func (a *app) programKey(k *tcell.EventKey) bool {
	j := a.job
	switch k.Key() {
	case tcell.KeyEnter:
		line := string(j.line.input) + "\n"
		select {
		case j.input <- line:
			a.appendOutput(line)
			j.line = textField{}
			a.scroll = 0
			a.status = "Running"
		default:
			a.status = "Input busy, retry"
		}
	case tcell.KeyCtrlD:
		if len(j.line.input) > 0 {
			a.status = "Send or clear first"
			return true
		}
		close(j.input)
		j.eof = true
		a.status = "Input closed"
	case tcell.KeyRune, tcell.KeyLeft, tcell.KeyRight, tcell.KeyHome, tcell.KeyEnd, tcell.KeyCtrlU, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete:
		j.line.edit(k)
		a.status = "Running"
	default:
		return false
	}
	return true
}

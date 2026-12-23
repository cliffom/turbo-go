package ide

import (
	"go/token"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
)

const newWatch = -1

func (a *app) openWatches() {
	a.dialogState = dialogState{prompt: promptWatches, navigationOwner: a.inputOwner()}
}

func (a *app) removeWatch() {
	i := a.localIndex
	a.watches = slices.Delete(a.watches, i, i+1)
	a.openWatches()
	a.localIndex = max(0, min(i, len(a.watches)-1))
	a.requestInspection(false)
}

func (a *app) watchLines() []string {
	lines := make([]string, len(a.watches))
	for i, name := range a.watches {
		value := "…"
		if i < len(a.paused.Results) && a.paused.Results[i].Name == name {
			value = a.paused.Results[i].Text
		}
		lines[i] = name + " = " + value
	}
	return lines
}

func identifierUnderCursor(d *document) string {
	if d == nil {
		return ""
	}
	line := d.Line(d.Row())
	suffix := d.LineSuffix(editor.Position{Row: d.Row(), Col: d.Col()})
	lo := len(line) - len(suffix)
	hi := lo
	for lo > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:lo])
		if !editor.WordRune(r) {
			break
		}
		lo -= n
	}
	for hi < len(line) {
		r, n := utf8.DecodeRuneInString(line[hi:])
		if !editor.WordRune(r) {
			break
		}
		hi += n
	}
	if hi-lo <= debug.MaxExpressionBytes && token.IsIdentifier(line[lo:hi]) {
		return line[lo:hi]
	}
	return ""
}

func (a *app) expressionDialog(id promptID, index int) {
	d := dialogState{prompt: id, watchIndex: index, navigationOwner: a.inputOwner()}
	d.limit = debug.MaxExpressionBytes
	if index == newWatch {
		d.typeInput(identifierUnderCursor(a.source))
	} else {
		parent := a.dialogState
		d.parent = &parent
		d.typeInput(a.watches[index])
	}
	a.dialogState = d
}

func (a *app) expressionForm() form {
	title := commandByID(commandID(a.prompt)).label
	action := "&Add"
	if a.prompt == promptEvaluate {
		action = "&Evaluate"
	} else if a.watchIndex != newWatch {
		title, action = "Edit Watch", "&Save"
	}
	return form{formState: &a.formState, title: title, width: 64,
		fields:  []formField{{label: "Expression", short: "Expr", value: &a.textField}},
		buttons: []formButton{{markedLabel(action), a.submitExpression}, a.cancelButton(), a.helpButton()},
		detail:  "Ctrl+U Clear   No calls or assignments"}
}

func (a *app) submitExpression() {
	if a.problem != "" {
		return
	}
	expr := strings.TrimSpace(string(a.input))
	if err := debug.ValidateExpression(expr); err != nil {
		a.problem = err.Error()
		return
	}
	switch {
	case a.prompt == promptEvaluate:
		a.dialogState = dialogState{prompt: promptResult, evaluated: expr, navigationOwner: a.inputOwner()}
	case a.watchIndex != newWatch:
		a.watches[a.watchIndex] = expr
		a.cancelDialog()
		a.localOffset = 0
	default:
		a.watches = append(a.watches, expr)
		a.dialogState = dialogState{}
	}
	a.requestInspection(false)
}

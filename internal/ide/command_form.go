package ide

import (
	"errors"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/cliffom/turbo-go/internal/project"
)

// Keep the user's spelling for the next edit. Only parsed values reach a process.
type programArguments struct {
	text   string
	values []string
}

// parseArguments groups literal words without invoking a shell. Adjacent
// quoted and unquoted parts form one word, including an explicitly empty one.
func parseArguments(text string) ([]string, error) {
	var args []string
	var word strings.Builder
	var quote rune
	var started, escape bool
	flush := func() {
		if started {
			args = append(args, word.String())
			word.Reset()
			started = false
		}
	}
	for _, r := range text {
		switch {
		case escape:
			word.WriteRune(r)
			escape = false
		case r == '\\' && quote != '\'':
			escape, started = true, true
		case quote != 0:
			if r == quote {
				quote = 0
			} else {
				word.WriteRune(r)
			}
		case r == '"' || r == '\'':
			quote, started = r, true
		case unicode.IsSpace(r):
			flush()
		default:
			word.WriteRune(r)
			started = true
		}
	}
	if escape {
		return nil, errors.New("missing character after backslash")
	}
	if quote != 0 {
		return nil, errors.New("missing closing quote")
	}
	flush()
	return args, nil
}

func (a *app) configureCommand(id commandID) {
	if a.target.Dir == "" {
		a.selectTarget()
		a.pending = id
		return
	}
	a.dialogState = dialogState{prompt: promptID(id)}
	if id == cmdArguments {
		a.typeInput(a.arguments[a.target].text)
	} else {
		a.typeInput(filepath.Base(a.target.Dir))
	}
}

func (a *app) commandForm() form {
	width := a.formInner(64)
	f := form{formState: &a.formState, lines: []string{"Target: " + a.targetStatus(width-8)}}
	if a.prompt == promptReplaceExecutable {
		f.title = "Replace Executable"
		f.lines = append(f.lines, "Replace the existing file?", shortName(a.executable.Path, width), "Ctrl+P, ? shows the full path.")
		f.buttons = []formButton{a.cancelButton(), {markedLabel("&Replace"), func() { a.buildAs(a.executable) }}}
		f.extra = buttonHints(f.buttons[1:])
		return f
	}
	f.title = commandByID(commandID(a.prompt)).label
	label, short, verb := "Arguments", "Args", "&OK"
	if a.prompt == promptArguments {
		f.lines = append(f.lines, `Example: --name "Ada Lovelace" ""`, "Ctrl+U clears all arguments.")
	} else {
		label, short, verb = "Executable", "Path", "&Build"
		f.lines = append(f.lines, "Base: "+shortName(a.target.Dir, width-6), "Ctrl+U clears the proposed name.")
	}
	f.fields = []formField{{label: label, short: short, value: &a.textField}}
	f.buttons = []formButton{{markedLabel(verb), a.submitCommand}, a.cancelButton(), a.helpButton()}
	return f
}

func (a *app) submitCommand() {
	a.focus = 0
	text := string(a.input)
	if a.prompt == promptArguments {
		values, err := parseArguments(text)
		if err != nil {
			a.problem = err.Error()
			return
		}
		if len(values) == 0 {
			delete(a.arguments, a.target)
		} else {
			if a.arguments == nil {
				a.arguments = make(map[project.Target]programArguments)
			}
			a.arguments[a.target] = programArguments{text, values}
		}
		a.dialogState = dialogState{}
		a.status = "Arguments updated"
		return
	}
	var paths []string
	for _, d := range a.windows {
		if d.path != "" {
			paths = append(paths, d.path)
		}
	}
	dest, err := project.BuildDestination(a.target, text, paths)
	if err != nil {
		a.problem = err.Error()
		return
	}
	if dest.Exists() {
		parent := a.dialogState
		a.dialogState = dialogState{prompt: promptReplaceExecutable, parent: &parent, executable: dest}
		return
	}
	a.buildAs(dest)
}

func (a *app) buildAs(dest *project.Destination) {
	a.dialogState = dialogState{}
	a.start(cmdBuildAs, dest)
}

package ide

import (
	"strings"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

// The menus are the command catalog. Keys, help text and status hints all
// resolve through these bindings. A mnemonic is an ASCII letter in the label.
type command struct {
	id, label string
	mnemonic  rune
	key       tcell.Key
	mod       tcell.ModMask
	alternate tcell.Key
}

type menu struct {
	name     string
	commands []command
}

var menus = []menu{
	{"File", []command{
		{"new", "New Program", 'n', tcell.KeyCtrlN, 0, 0},
		{"open", "Open", 'o', tcell.KeyF3, 0, tcell.KeyCtrlO},
		{"save", "Save", 's', tcell.KeyF2, 0, tcell.KeyCtrlS},
		{"exit", "Exit", 'x', tcell.KeyRune, tcell.ModAlt, tcell.KeyCtrlQ},
	}},
	{"Edit", []command{
		{"undo", "Undo", 'u', tcell.KeyCtrlZ, 0, 0},
		{"redo", "Redo", 'r', tcell.KeyCtrlY, 0, 0},
		{"format", "Format Go", 'f', tcell.KeyCtrlG, 0, 0},
	}},
	{"Search", []command{{"find", "Find", 'f', tcell.KeyCtrlF, 0, 0}}},
	{"Run", []command{
		{"run", "Run", 'r', tcell.KeyF9, tcell.ModCtrl, tcell.KeyCtrlR},
		{"stop", "Stop", 's', tcell.KeyCtrlC, 0, 0},
	}},
	{"Compile", []command{{"build", "Build", 'b', tcell.KeyF9, 0, tcell.KeyCtrlB}}},
	{"Debug", []command{
		{"break", "Toggle Breakpoint", 'b', tcell.KeyF8, tcell.ModCtrl, 0},
		{"stepIn", "Step Into", 'i', tcell.KeyF7, 0, 0},
		{"next", "Step Over", 'o', tcell.KeyF8, 0, 0},
	}},
	{"Options", []command{{"colors", "Syntax Colors", 's', tcell.KeyF4, 0, 0}}},
	{"Window", []command{{"screen", "User Screen", 'u', tcell.KeyF5, tcell.ModAlt, 0}}},
	{"Help", []command{{"help", "Help", 'h', tcell.KeyF1, 0, 0}}},
}

func (m menu) mnemonic() rune { return unicode.ToLower(rune(m.name[0])) }

func (c command) shortcut() string {
	if c.key == tcell.KeyRune {
		return "Alt+" + string(unicode.ToUpper(c.mnemonic))
	}
	prefix := ""
	switch c.mod {
	case tcell.ModCtrl:
		prefix = "Ctrl+"
	case tcell.ModAlt:
		prefix = "Alt+"
	}
	return prefix + keyName(c.key)
}

func keyName(k tcell.Key) string { return strings.ReplaceAll(tcell.KeyNames[k], "-", "+") }

func commandByID(id string) command {
	for _, m := range menus {
		for _, c := range m.commands {
			if c.id == id {
				return c
			}
		}
	}
	panic("unknown command: " + id)
}

func shortcut(k *tcell.EventKey) string {
	key, mod := k.Key(), k.Modifiers()
	// Some terminals encode modified function keys as higher function numbers.
	switch key {
	case tcell.KeyF32:
		key, mod = tcell.KeyF8, tcell.ModCtrl
	case tcell.KeyF33:
		key, mod = tcell.KeyF9, tcell.ModCtrl
	case tcell.KeyF53:
		key, mod = tcell.KeyF5, tcell.ModAlt
	}
	if key <= tcell.KeyCtrlZ {
		mod &^= tcell.ModCtrl
	}
	for _, m := range menus {
		for _, c := range m.commands {
			if key == c.alternate && key != 0 && mod == 0 {
				return c.id
			}
			if key == c.key && mod == c.mod && (key != tcell.KeyRune || unicode.ToLower(k.Rune()) == c.mnemonic) {
				return c.id
			}
		}
	}
	return ""
}

// disabled returns the same explanation for menu and shortcut invocation.
func (a *app) disabled(id string) string {
	switch id {
	case "help", "colors", "screen", "exit":
		return ""
	case "stop":
		if a.job == nil {
			return "No program is running"
		}
		return ""
	case "stepIn", "next":
		if a.paused == nil {
			return "Pause at a breakpoint to step"
		}
		return ""
	case "run":
		if a.paused != nil {
			return ""
		}
	}
	if a.job != nil {
		return "Stop the current job first"
	}
	if id == "undo" && !a.buf.CanUndo() {
		return "Nothing to undo"
	}
	if id == "redo" && !a.buf.CanRedo() {
		return "Nothing to redo"
	}
	return ""
}

func (a *app) label(c command) string {
	if c.id == "run" && a.paused != nil {
		return "Run / Continue"
	}
	if c.id == "colors" && a.highlight {
		return c.label + " ✓"
	}
	if c.id == "break" && a.buf.Marked(a.buf.Row()+1) {
		return "Clear Breakpoint"
	}
	return c.label
}

func (a *app) execute(id string) {
	if reason := a.disabled(id); reason != "" {
		a.status = reason
		return
	}
	a.menu = -1
	if id == "help" {
		if a.view == "Help" {
			a.closeView()
			return
		}
		a.priorView, a.priorScroll = a.view, a.scroll
		a.view, a.scroll = "Help", 0
		return
	}
	if id != "screen" {
		a.view = ""
	}
	if id == "stop" {
		a.job.cancel()
		a.status = "Stopping..."
		return
	}
	if a.paused != nil && (id == "run" || id == "stepIn" || id == "next") {
		command := debug.Continue
		switch id {
		case "next":
			command = debug.StepOver
		case "stepIn":
			command = debug.StepInto
		}
		a.job.commands <- command
		a.paused = nil
		a.source = nil
		a.status = "Running"
		return
	}
	switch id {
	case "exit", "open", "new":
		if a.buf.dirty() {
			a.prompt = "discard"
			a.pending = id
			return
		}
		if id == "exit" {
			a.exiting = true
		} else {
			a.prompt = id
		}
	case "save":
		a.save()
	case "undo":
		a.buf.Undo()
	case "redo":
		a.buf.Redo()
	case "find":
		a.prompt = "find"
	case "format":
		before := len(a.buf.Breakpoints())
		if err := a.buf.Format(); err != nil {
			a.messages(err.Error())
		} else {
			a.status = "Formatted"
			if before > 0 && len(a.buf.Breakpoints()) == 0 {
				a.status += " • breakpoints cleared"
			}
		}
	case "build", "run":
		if a.buf.path == "" {
			a.pending = id
			a.prompt = "project"
			return
		}
		if !a.save() {
			return
		}
		a.start(id)
	case "break":
		a.buf.ToggleBreakpoint()
		if a.buf.Marked(a.buf.Row() + 1) {
			a.status = "Breakpoint set • " + commandByID("run").shortcut() + " to debug"
		} else {
			a.status = "Breakpoint cleared"
		}
	case "colors":
		a.highlight = !a.highlight
	case "screen":
		if a.view == "User Screen" {
			a.view = ""
		} else {
			a.view = "User Screen"
			a.scroll = 0
		}
	}
}

package ide

import (
	"slices"

	"github.com/gdamore/tcell/v2"
)

func (a *app) localsForm() form {
	_, h := a.screen.Size()
	lines := a.paused.Locals
	f := form{
		formState: &a.formState, title: commandByID(cmdLocals).label, width: 82,
		buttons: []formButton{{markedLabel("&Back"), a.cancelDialog}, a.helpButton()},
	}
	switch a.prompt {
	case promptResult:
		f.title = commandByID(cmdEvaluate).label
		lines = []string{a.evaluated}
	case promptWatches:
		f.title = "Watches"
		lines = a.watchLines()
		var edit, remove func()
		if len(lines) > 0 {
			edit = func() { a.expressionDialog(promptWatch, a.localIndex) }
			remove = a.removeWatch
		}
		f.buttons = []formButton{{markedLabel("&Edit"), edit}, {markedLabel("&Remove"), remove}, {markedLabel("&Locals"), func() { a.execute(cmdLocals) }}, a.helpButton()}
	default:
		if a.paused.Selected != 0 {
			f.buttons = slices.Insert(f.buttons, 1, formButton{markedLabel("&Watches"), a.openWatches})
		}
	}
	f.list = &formList{
		title: "Variables", index: &a.localIndex, count: len(lines), page: listPage(h, 0, len(lines)),
		empty: "(no local variables)",
		selectRow: func(i int) {
			if i != a.localIndex {
				a.localIndex, a.localOffset = i, 0
			}
		},
		row: func(i, width int) string {
			offset := 0
			if i == a.localIndex {
				offset = a.localOffset
			}
			row, _ := localRow(lines[i], offset, width)
			return row
		},
	}
	switch a.prompt {
	case promptWatches:
		f.list.title = "Expressions"
		f.list.empty = "(no watches)"
		f.list.open = f.buttons[0].run
	case promptResult:
		f.list.title = "Result"
	}
	if len(lines) > 0 && a.focus == 0 {
		f.detail = "↑↓ Select   ←→ Scroll value"
		f.extra = []hint{{key: "←→", label: "Scroll"}}
		f.shortcut = func(key tcell.Key) bool {
			switch key {
			case tcell.KeyLeft:
				a.localOffset = max(0, a.localOffset-8)
			case tcell.KeyRight:
				// The list frame and the selection marker each use two columns.
				width := a.formInner(f.width) - 4
				line := lines[a.localIndex]
				if _, more := localRow(line, a.localOffset, width); more {
					a.localOffset += 8
				}
			default:
				return false
			}
			return true
		}
	}
	return f
}

// Offsets are display cells. Round down to a complete grapheme and
// reserve space for an ellipsis on each clipped side.
func localRow(line string, offset, width int) (row string, more bool) {
	start, _ := leadingCells(line, offset)
	if start > 0 {
		row = "…"
		width--
	}
	rest := line[start:]
	if end, _ := leadingCells(rest, width); end == len(rest) {
		return row + rest, false
	}
	end, _ := leadingCells(rest, width-1)
	return row + rest[:end] + "…", true
}

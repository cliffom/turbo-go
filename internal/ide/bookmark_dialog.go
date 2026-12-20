package ide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
)

func (a *app) chooseBookmark() {
	digit := a.bookmarkDigit
	d, _ := a.bookmarkLocation(digit)
	if d == nil && a.bookmarkAction != cmdSetBookmark {
		a.problem = fmt.Sprintf("Bookmark %d is empty", digit)
		return
	}
	if d != nil && a.bookmarkAction != cmdJumpBookmark && !a.bookmarkConfirm {
		a.problem = ""
		parent := a.dialogState
		a.parent = &parent
		a.bookmarkConfirm = true
		a.focus = 0
		return
	}
	switch a.bookmarkAction {
	case cmdJumpBookmark:
		a.jumpBookmark(digit)
		a.status = ""
	case cmdSetBookmark:
		a.setBookmark(digit)
		a.status = fmt.Sprintf("Bookmark %d set", digit)
	case cmdClearBookmark:
		a.clearBookmark(digit)
		a.status = fmt.Sprintf("Bookmark %d cleared", digit)
	}
	a.dialogState = dialogState{}
}

func (a *app) bookmarkVerb() string {
	if a.bookmarkConfirm && a.bookmarkAction == cmdSetBookmark {
		return "Move"
	}
	return strings.Fields(commandByID(a.bookmarkAction).label)[0]
}

func (a *app) bookmarkForm() form {
	verb := a.bookmarkVerb()
	f := form{formState: &a.formState, width: 68, title: commandByID(a.bookmarkAction).label, notice: a.problem}
	f.buttons = []formButton{{accessLabel{label: verb}, a.chooseBookmark}, a.cancelButton(), a.helpButton()}
	f.shortcut = func(key tcell.Key) bool {
		if key == tcell.KeyCtrlC && a.discovery != nil {
			a.execute(cmdStop)
			return true
		}
		return false
	}
	if a.bookmarkConfirm {
		f.title = fmt.Sprintf("%s bookmark %d?", verb, a.bookmarkDigit)
		width := a.formInner(f.width) - 6
		d, line := a.bookmarkLocation(a.bookmarkDigit)
		f.lines = []string{"From  " + a.bookmarkAddress(d, line, width)}
		if a.bookmarkAction == cmdSetBookmark {
			f.lines = append(f.lines, "To    "+a.bookmarkAddress(a.current(), a.current().Row()+1, width))
		}
		return f
	}
	f.buttons[0] = formButton{markedLabel("&OK"), a.chooseBookmark}
	_, h := a.screen.Size()
	page := max(1, min(len(a.bookmarks), formBodyRows(h)))
	f.list = &formList{index: &a.bookmarkDigit, count: len(a.bookmarks), page: page, row: a.bookmarkRow,
		selectRow: func(i int) { a.focus, a.bookmarkDigit, a.problem = 0, i, "" },
		navigate: func(key tcell.Key) bool {
			switch key {
			case tcell.KeyUp:
				a.bookmarkDigit = (a.bookmarkDigit + 9) % 10
			case tcell.KeyDown:
				a.bookmarkDigit = (a.bookmarkDigit + 1) % 10
			default:
				return false
			}
			a.problem = ""
			return true
		}}
	for _, id := range []commandID{cmdSetBookmark, cmdClearBookmark} {
		c := commandByID(id)
		f.extra = append(f.extra, hint{strings.ToUpper(string(c.mnemonic)), strings.Fields(c.label)[0], c})
	}
	f.extra = append(f.extra, hint{key: "0–9", label: "Choose"})
	f.letter = func(r rune) bool {
		if r >= '0' && r <= '9' {
			a.bookmarkDigit = int(r - '0')
			a.chooseBookmark()
			return true
		}
		if id := a.shortcut(tcell.NewEventKey(tcell.KeyRune, r, 0)); id != "" {
			a.bookmarkAction = id
			a.problem = ""
			a.focus = 0
			return true
		}
		return false
	}
	return f
}

func (a *app) bookmarkRow(digit, width int) string {
	label := "Empty"
	if d, line := a.bookmarkLocation(digit); d != nil {
		label = a.bookmarkAddress(d, line, width-3)
	}
	return fmt.Sprintf("%d  %s", digit, label)
}

func (a *app) bookmarkAddress(d *document, line, width int) string {
	prefix := fmt.Sprintf("#%d ", slices.Index(a.windows, d)+1)
	suffix := fmt.Sprintf(":%d", line)
	return prefix + shortName(a.windowName(d), width-len(prefix)-len(suffix)) + suffix
}

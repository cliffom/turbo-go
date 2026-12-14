package ide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
)

func (a *app) bookmarkKey(k *tcell.EventKey) {
	if k.Key() == tcell.KeyCtrlC && a.discovery != nil {
		a.execute("stop")
		return
	}
	if a.bookmarkConfirm {
		if k.Key() == tcell.KeyEnter {
			a.chooseBookmark()
		}
		return
	}
	switch k.Key() {
	case tcell.KeyUp:
		a.bookmarkDigit = (a.bookmarkDigit + 9) % 10
	case tcell.KeyDown:
		a.bookmarkDigit = (a.bookmarkDigit + 1) % 10
	case tcell.KeyEnter:
		a.chooseBookmark()
		return
	case tcell.KeyRune:
		if k.Modifiers()&^tcell.ModShift != 0 {
			return
		}
		if r := k.Rune(); r >= '0' && r <= '9' {
			a.bookmarkDigit = int(r - '0')
			a.chooseBookmark()
			return
		}
		if id := a.shortcut(k); id != "" {
			a.bookmarkAction = id
		}
	default:
		return
	}
	a.problem = ""
}

func (a *app) chooseBookmark() {
	digit := a.bookmarkDigit
	d, _ := a.bookmarkLocation(digit)
	if d == nil && a.bookmarkAction != "setBookmark" {
		a.problem = fmt.Sprintf("Bookmark %d is empty", digit)
		return
	}
	if d != nil && a.bookmarkAction != "jumpBookmark" && !a.bookmarkConfirm {
		a.bookmarkConfirm = true
		return
	}
	switch a.bookmarkAction {
	case "jumpBookmark":
		a.jumpBookmark(digit)
		a.status = ""
	case "setBookmark":
		a.setBookmark(digit)
		a.status = fmt.Sprintf("Bookmark %d set", digit)
	case "clearBookmark":
		a.clearBookmark(digit)
		a.status = fmt.Sprintf("Bookmark %d cleared", digit)
	}
	a.dialogState = dialogState{}
}

func (a *app) bookmarkVerb() string {
	if a.bookmarkConfirm && a.bookmarkAction == "setBookmark" {
		return "Move"
	}
	return strings.Fields(commandByID(a.bookmarkAction).label)[0]
}

func (a *app) bookmarkHints() []hint {
	hints := []hint{keyHint(tcell.KeyEnter, "Enter", a.bookmarkVerb()), keyHint(tcell.KeyEsc, "Esc", "Cancel")}
	if !a.bookmarkConfirm {
		for _, id := range []string{"setBookmark", "clearBookmark"} {
			c := commandByID(id)
			hints = append(hints, hint{strings.ToUpper(string(c.mnemonic)), strings.Fields(c.label)[0], c})
		}
		hints = append(hints, hint{key: "↑↓", label: "Select"}, hint{key: "0–9", label: "Choose"})
	}
	return hints
}

func (a *app) drawBookmarks(w, h int) {
	a.screen.HideCursor()
	width := min(w-4, 68)
	x, y := (w-width)/2, (h-12)/2
	title := commandByID(a.bookmarkAction).label
	if a.bookmarkConfirm {
		title = fmt.Sprintf("%s bookmark %d?", a.bookmarkVerb(), a.bookmarkDigit)
	}
	a.box(x, y, width, 12, " "+title+" ", a.palette[dialogText], raisedFrame)
	for digit := range a.bookmarks {
		st := a.palette[dialogText]
		row := y + 1 + digit
		if digit == a.bookmarkDigit {
			st = a.palette[selection]
			a.fill(x+1, row, width-2, st)
			a.put(x+1, row, 1, "›", st)
		}
		label := "Empty"
		if d, line := a.bookmarkLocation(digit); d != nil {
			prefix := fmt.Sprintf("#%d ", slices.Index(a.windows, d)+1)
			suffix := fmt.Sprintf(":%d", line)
			label = prefix + shortName(a.windowName(d), width-8-len(prefix)-len(suffix)) + suffix
		}
		a.put(x+3, row, width-5, fmt.Sprintf("%d  %s", digit, label), st)
	}
	if a.problem != "" {
		a.put(x+3, y+11, width-6, " "+a.problem+" ", a.palette[dialogText].Bold(true))
	}
}

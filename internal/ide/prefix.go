package ide

import (
	"strings"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

// Second strokes refer to the same commands as menu selections.
type sequence struct {
	first  tcell.Key
	second string
	id     string
}

var sequences = []sequence{
	{tcell.KeyCtrlK, "P", "problems"},
	{tcell.KeyCtrlK, "I", "indent"},
	{tcell.KeyCtrlK, "T", "break"},
	{tcell.KeyCtrlK, "M", "completion"},
	{tcell.KeyCtrlK, "D", "duplicate"},
	{tcell.KeyCtrlK, "L", "deleteLine"},
	{tcell.KeyCtrlK, "←", "deleteLeft"},
	{tcell.KeyCtrlK, "→", "deleteRight"},
	{tcell.KeyCtrlK, "U", "unindent"},
	{tcell.KeyCtrlK, "S", "save"},
	{tcell.KeyCtrlK, "F", "format"},
	{tcell.KeyCtrlK, "0–9", "setBookmark"},
	{tcell.KeyCtrlK, "Tab", "indent"},
	{tcell.KeyCtrlQ, "Q", "exit"},
	{tcell.KeyCtrlQ, "←", "wordLeft"},
	{tcell.KeyCtrlQ, "→", "wordRight"},
	{tcell.KeyCtrlQ, "Shift+←", "selectWordLeft"},
	{tcell.KeyCtrlQ, "Shift+→", "selectWordRight"},
	{tcell.KeyCtrlQ, "↑", "prevWindow"},
	{tcell.KeyCtrlQ, "↓", "nextWindow"},
	{tcell.KeyCtrlQ, "Z", "zoom"},
	{tcell.KeyCtrlQ, "U", "screen"},
	{tcell.KeyCtrlQ, "S", "lineStart"},
	{tcell.KeyCtrlQ, "D", "lineEnd"},
	{tcell.KeyCtrlQ, "R", "fileStart"},
	{tcell.KeyCtrlQ, "C", "fileEnd"},
	{tcell.KeyCtrlQ, "E", "viewTop"},
	{tcell.KeyCtrlQ, "X", "viewBottom"},
	{tcell.KeyCtrlQ, "]", "matchBracket"},
	{tcell.KeyCtrlQ, "[", "matchBracket"},
	{tcell.KeyCtrlQ, "L", "goToLine"},
	{tcell.KeyCtrlQ, "F", "find"},
	{tcell.KeyCtrlQ, "A", "replace"},
	{tcell.KeyCtrlQ, "I", "findFiles"},
	{tcell.KeyCtrlQ, "Tab", "findFiles"},
	{tcell.KeyCtrlQ, ",", "findPrevious"},
	{tcell.KeyCtrlQ, ".", "findNext"},
	{tcell.KeyCtrlQ, "G", "definition"},
	{tcell.KeyCtrlQ, "H", "hover"},
	{tcell.KeyCtrlQ, "P", "back"},
	{tcell.KeyCtrlQ, "O", "forward"},
	{tcell.KeyCtrlQ, "V", "prevError"},
	{tcell.KeyCtrlQ, "N", "nextError"},
	{tcell.KeyCtrlQ, "0–9", "jumpBookmark"},
}

func (s sequence) name() string { return keyName(s.first) + ", " + s.second }

func (c command) sequence() string {
	for _, s := range sequences {
		if s.id == c.id {
			return s.name()
		}
	}
	return ""
}

// A pending stroke belongs to the exact surface on which it was started.
// Diagnostic refreshes, resizing and nested help do not change that surface.
type prefixOwner struct {
	doc             *document
	frame           *debug.Stop
	job             *job
	view, workspace string
}

type pendingPrefix struct {
	first   tcell.Key
	owner   prefixOwner
	notice  string
	expires <-chan time.Time
}

// Only feedback expires. A first stroke waits indefinitely for its second key.
func (a *app) showPrefixNotice(message string) {
	a.prefix = pendingPrefix{owner: a.prefixOwner(), notice: message, expires: time.After(2 * time.Second)}
}

func (a *app) prefixOwner() prefixOwner {
	return prefixOwner{a.active(), a.paused, a.job, a.view, a.workspacePath}
}

func (a *app) validatePrefix() {
	if a.prefix.first == 0 && a.prefix.notice == "" {
		return
	}
	if a.prefix.owner != a.prefixOwner() || a.menu >= 0 || a.prompt != "" || a.switching || a.draft != nil || a.acceptingInput() {
		a.prefix = pendingPrefix{}
	}
}

func (a *app) sequenceReason(s sequence) string {
	if s.id == "exit" {
		return ""
	}
	if a.view != "" && (s.id != "problems" || a.view == "Help") || a.paused != nil && a.source == nil && s.id != "screen" {
		return "Only Exit is available here"
	}
	if a.view != "" && (s.id == "break" || s.id == "completion") {
		return "Focus a source window first"
	}
	return a.disabled(s.id)
}

func (a *app) prefixKey(k *tcell.EventKey) bool {
	first := a.prefix.first
	key := k.Key()
	if first == 0 {
		if key != tcell.KeyCtrlQ && key != tcell.KeyCtrlK {
			return false
		}
		if a.acceptingInput() {
			return true
		}
		a.dismissLanguage()
		for _, s := range sequences {
			if s.first == key && a.sequenceReason(s) == "" {
				a.prefix = pendingPrefix{first: key, owner: a.prefixOwner()}
				return true
			}
		}
		a.showPrefixNotice(keyName(key) + " unavailable here")
		return true
	}
	if stroke(k) == "?" {
		a.topic = &contextHelp{family: first}
		return true
	}
	a.prefix = pendingPrefix{}
	switch key {
	case first, tcell.KeyEsc, tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyBackspace2:
		return true
	case tcell.KeyCtrlC:
		if a.job != nil || a.discovery != nil {
			a.execute("stop")
			return true
		}
	}
	second := stroke(k)
	if second == keyName(first)[5:] && k.Modifiers()&tcell.ModCtrl != 0 {
		return true
	}
	for _, s := range sequences {
		if s.first == first && s.second == second {
			a.invokeSequence(s, k)
			return true
		}
	}
	a.showPrefixNotice("Unknown " + keyName(first) + " command")
	return true
}

var arrows = map[tcell.Key]string{tcell.KeyLeft: "←", tcell.KeyRight: "→", tcell.KeyUp: "↑", tcell.KeyDown: "↓"}

func stroke(k *tcell.EventKey) string {
	key, mod := k.Key(), k.Modifiers()
	if mod & ^(tcell.ModShift|tcell.ModCtrl) != 0 {
		return ""
	}
	switch {
	case key == tcell.KeyTab:
		return "Tab"
	case key == tcell.KeyCtrlRightSq || key == tcell.KeyGS:
		return "]"
	case key == tcell.KeyCtrlLeftSq:
		return "["
	case key >= tcell.KeyCtrlA && key <= tcell.KeyCtrlZ:
		return string('A' + rune(key-tcell.KeyCtrlA))
	case key == tcell.KeyRune && k.Rune() <= unicode.MaxASCII:
		if k.Rune() >= '0' && k.Rune() <= '9' {
			return "0–9"
		}
		return string(unicode.ToUpper(k.Rune()))
	case mod == 0:
		return arrows[key]
	case mod == tcell.ModShift:
		return "Shift+" + arrows[key]
	}
	return ""
}

func (a *app) invokeSequence(s sequence, k *tcell.EventKey) {
	if a.sourceReadOnly() && strings.HasPrefix(s.id, "selectWord") {
		s.id = "word" + strings.TrimPrefix(s.id, "selectWord")
	}
	if reason := a.sequenceReason(s); reason != "" {
		a.showPrefixNotice(reason)
		return
	}
	a.execute(s.id)
	if s.second == "0–9" {
		a.bookmarkDigit = int(k.Rune() - '0')
		a.chooseBookmark()
	}
}

func (a *app) prefixHelp(first tcell.Key) string {
	var lines []string
	for _, s := range sequences {
		if s.first != first {
			continue
		}
		line := s.name() + "  " + commandByID(s.id).label
		if reason := a.sequenceReason(s); reason != "" {
			line += " — " + reason
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "Use either case. Ctrl may stay down for a different letter. Release Ctrl before repeating Q or K as a letter.",
		"Repeat the prefix, or press Esc, Enter or Backspace to cancel. Ctrl+C stops an active job.")
	if first == tcell.KeyCtrlK {
		lines = append(lines, "Tab also indents once. Release Ctrl before M if Ctrl+M sends Enter.")
	}
	return strings.Join(lines, "\n")
}

func (a *app) prefixFooter(w, y int) bool {
	if a.topic != nil || a.prompt != "" || a.menu >= 0 {
		return false
	}
	if a.prefix.notice != "" {
		a.put(0, y, w, a.prefix.notice, a.palette[menuText])
		return true
	}
	first := a.prefix.first
	if first == 0 {
		return false
	}
	x := 0
	put := func(label string, key tcell.Key, letter rune, style tcell.Style) {
		size := widthOf(label)
		if x+size > w {
			return
		}
		a.put(x, y, size, label, style)
		if key != 0 {
			owner := a.prefix
			a.control(x, y, size, func() {
				if a.prefix == owner {
					a.key(tcell.NewEventKey(key, letter, 0))
				}
			})
		}
		x += size + 1
	}
	put(keyName(first)+",", 0, 0, a.palette[mnemonicText].Bold(true))
	help, cancel := "?", "Esc"
	if w >= 65 {
		help, cancel = "? More", "Esc Cancel"
	}
	// Leave room for help, cancellation and Stop even as families grow.
	limit := w - len(help) - len(cancel) - 2
	stop := a.disabled("stop") == ""
	if stop {
		limit -= len("Ctrl+C Stop ")
	}
	for _, s := range sequences {
		if s.second == "0–9" || s.first != first || a.sequenceReason(s) != "" {
			continue
		}
		label := commandByID(s.id).label
		if s.id == "break" {
			label = "Breakpoint"
		}
		hint := s.second + " " + label
		if x+widthOf(hint) <= limit {
			start := x
			put(hint, 0, 0, a.palette[menuText])
			owner := a.prefix
			a.control(start, y, widthOf(hint), func() {
				if owner == a.prefix {
					a.prefix = pendingPrefix{}
					a.invokeSequence(s, nil)
				}
			})
		}
	}
	put(help, tcell.KeyRune, '?', a.palette[menuText])
	put(cancel, tcell.KeyEsc, 0, a.palette[menuText])
	if stop {
		put("Ctrl+C Stop", tcell.KeyCtrlC, 0, a.palette[menuText])
	}
	return true
}

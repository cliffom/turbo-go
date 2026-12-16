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

type repetition int

const (
	single repetition = iota
	words
	windows
	matches
)

type pendingPrefix struct {
	repeat repetition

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
	if a.prefix.first == 0 && a.prefix.notice == "" && a.prefix.repeat == single {
		return
	}
	if a.prefix.owner != a.prefixOwner() || a.lang.popup.visible() || a.menu >= 0 || a.prompt != "" || a.switching || a.draft != nil || a.acceptingInput() {
		a.prefix = pendingPrefix{}
	}
}

// Shift extends a word selection only in editable source. Resolve the
// effective command before presenting its label or checking availability.
func (a *app) resolveSequence(s sequence) (command, string) {
	if a.sourceReadOnly() {
		switch s.id {
		case "selectWordLeft":
			s.id = "wordLeft"
		case "selectWordRight":
			s.id = "wordRight"
		}
	}
	c := commandByID(s.id)
	switch {
	case c.id == "exit":
		return c, ""
	case a.view != "" && (c.id != "problems" || a.view == "Help"):
		return c, "Return to source first"
	case a.paused != nil && a.source == nil && c.id != "screen":
		return c, "No source for this frame"
	}
	return c, a.disabled(c.id)
}

func lookupSequence(first tcell.Key, second string) (sequence, bool) {
	for _, s := range sequences {
		if s.first == first && s.second == second {
			return s, true
		}
	}
	return sequence{}, false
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
			if s.first != key {
				continue
			}
			if _, reason := a.resolveSequence(s); reason == "" {
				a.prefix = pendingPrefix{first: key, owner: a.prefixOwner()}
				return true
			}
		}
		if a.paused != nil && a.view == "" {
			// Consume a second stroke even here: I must never escape as Step Into.
			a.prefix = pendingPrefix{first: key, owner: a.prefixOwner()}
		} else {
			a.showPrefixNotice(keyName(key) + " unavailable here")
		}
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
	}
	second := stroke(k)
	if second == strings.TrimPrefix(keyName(first), "Ctrl+") && k.Modifiers()&tcell.ModCtrl != 0 {
		return true
	}
	if s, ok := lookupSequence(first, second); ok {
		a.invokeSequence(s, k)
	} else {
		a.showPrefixNotice("Unknown " + keyName(first) + " command")
	}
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
	}
	return arrowStroke(key, mod)
}

func arrowStroke(key tcell.Key, mod tcell.ModMask) string {
	switch mod {
	case 0:
		return arrows[key]
	case tcell.ModShift:
		return "Shift+" + arrows[key]
	}
	return ""
}

func (a *app) invokeSequence(s sequence, k *tcell.EventKey) {
	c, reason := a.resolveSequence(s)
	if reason != "" {
		a.showPrefixNotice(reason)
		return
	}
	a.execute(c.id)
	if a.prefix.notice != "" {
		return
	}
	var mode repetition
	switch c.id {
	case "wordLeft", "wordRight", "selectWordLeft", "selectWordRight":
		mode = words
	case "prevWindow", "nextWindow":
		mode = windows
	case "findNext", "findPrevious":
		mode = matches
	}
	if mode != single {
		// Only a successful command can transfer ownership to a new document.
		a.prefix = pendingPrefix{repeat: mode, owner: a.prefixOwner()}
	}
	if s.second == "0–9" {
		a.bookmarkDigit = int(k.Rune() - '0')
		a.chooseBookmark()
	}
}

// False hands the original event to the normal dispatcher exactly once.
func (a *app) repeatKey(k *tcell.EventKey) bool {
	mode := a.prefix.repeat
	if mode == single {
		return false
	}
	a.prefix = pendingPrefix{}
	if k.Key() == tcell.KeyEsc {
		return true
	}
	second := stroke(k)
	switch {
	case mode == words:
		if k.Key() != tcell.KeyLeft && k.Key() != tcell.KeyRight {
			return false
		}
	case k.Modifiers() != 0 || (k.Key() != tcell.KeyUp && k.Key() != tcell.KeyDown):
		return false
	case mode == matches:
		second = ","
		if k.Key() == tcell.KeyDown {
			second = "."
		}
	}
	if s, ok := lookupSequence(tcell.KeyCtrlQ, second); ok {
		a.invokeSequence(s, k)
		return true
	}
	return false
}

func (a *app) prefixHelp(first tcell.Key) string {
	var lines []string
	for _, s := range sequences {
		if s.first != first {
			continue
		}
		c, reason := a.resolveSequence(s)
		line := s.name() + "  " + c.label
		if reason != "" {
			line += " — " + reason
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "Use either case. Ctrl may stay down for a different letter. Release Ctrl before repeating Q or K as a letter.",
		"Repeat the prefix, or press Esc, Enter or Backspace to cancel. Ctrl+C stops an active job.")
	if first == tcell.KeyCtrlQ {
		lines = append(lines, "Release Ctrl before arrows, H or [.")
		if a.view == "" && (a.paused == nil || a.source != nil) {
			lines = append(lines, a.repeatGuide())
		}
	}
	if first == tcell.KeyCtrlK {
		lines = append(lines, "Tab also indents once. Release Ctrl before M if Ctrl+M sends Enter.")
	}
	return strings.Join(lines, "\n")
}

func (a *app) prefixFooter(w, y int) bool {
	if a.topic != nil || a.prompt != "" || a.menu >= 0 {
		return false
	}
	if a.prefix.repeat != single {
		label := "↑↓ Windows"
		if a.prefix.repeat == words {
			label = "←→ Words Shift Select"
		}
		if a.prefix.repeat == matches {
			label = "↑ Previous ↓ Next"
		}
		if a.prefix.repeat == words && (a.sourceReadOnly() || a.discovery != nil && w < 48) {
			label = "←→ Words"
		}
		if a.disabled("stop") == "" && w < 45 && a.prefix.repeat == matches {
			label = "↑↓ Matches"
		}
		a.put(0, y, w, label+"  Esc Finish", a.palette[menuText])
		if a.prefix.repeat == words {
			a.hintControl(0, y, widthOf("←→"), hint{key: "←→"})
		} else if label == "↑ Previous ↓ Next" {
			a.hintControl(0, y, 10, keyHint(tcell.KeyUp, "↑", "Previous"))
			a.hintControl(11, y, 6, keyHint(tcell.KeyDown, "↓", "Next"))
		} else {
			a.hintControl(0, y, widthOf(label), hint{key: "↑↓"})
		}
		a.hintControl(widthOf(label)+2, y, 10, keyHint(tcell.KeyEsc, "Esc", "Finish"))
		if a.disabled("stop") == "" {
			a.put(w-11, y, 11, "Ctrl+C Stop", a.palette[menuText])
			a.hintControl(w-11, y, 11, commandHint("stop"))
		}
		return true
	}
	if a.prefix.notice != "" {
		if a.disabled("stop") == "" {
			a.put(w-11, y, 11, "Ctrl+C Stop", a.palette[menuText])
			a.hintControl(w-11, y, 11, commandHint("stop"))
			w -= 12
		}
		a.put(0, y, w, shortName(a.prefix.notice, w), a.palette[menuText])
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
		if s.second == "0–9" || s.first != first {
			continue
		}
		c, reason := a.resolveSequence(s)
		if reason != "" {
			continue
		}
		label := c.label
		if c.id == "break" {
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

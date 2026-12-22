package terminal

import (
	"errors"
	"fmt"
	"io"
	"unicode"

	"charm.land/cvt"
	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"
)

var navigation = map[tcell.Key]rune{
	tcell.KeyUp: cvt.KeyUp, tcell.KeyDown: cvt.KeyDown, tcell.KeyLeft: cvt.KeyLeft, tcell.KeyRight: cvt.KeyRight,
	tcell.KeyHome: cvt.KeyHome, tcell.KeyEnd: cvt.KeyEnd, tcell.KeyPgUp: cvt.KeyPgUp, tcell.KeyPgDn: cvt.KeyPgDown,
	tcell.KeyInsert: cvt.KeyInsert, tcell.KeyDelete: cvt.KeyDelete,
}

// Key serializes one delivered key with terminal replies. send must enqueue
// without waiting for the child, just like the reply callback.
func (s *Screen) Key(e *tcell.EventKey, send func(string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil || s.frozen != nil {
		return io.ErrClosedPipe
	}
	key, mods := e.Key(), e.Modifiers()
	prefix := ""
	if mods&(tcell.ModAlt|tcell.ModMeta) != 0 {
		prefix = "\x1b"
	}
	if key >= tcell.KeyCtrlSpace && key <= tcell.KeyCtrlUnderscore {
		return send(prefix + string(rune(key-tcell.KeyCtrlSpace)))
	}
	if key == tcell.KeyBackspace && mods&tcell.ModCtrl == 0 {
		return send(prefix + "\x7f")
	}
	if key >= tcell.KeyNUL && key <= tcell.KeyUS || key == tcell.KeyBackspace2 {
		return send(prefix + string(rune(key)))
	}
	if key == tcell.KeyRune {
		r := e.Rune()
		if mods&tcell.ModCtrl != 0 {
			upper := unicode.ToUpper(r)
			switch {
			case upper >= '@' && upper <= '_':
				r = upper - '@'
			case r == ' ':
				r = 0
			case r == '?':
				r = 127
			}
		}
		return send(prefix + string(r))
	}
	code := navigation[key]
	// CVT supports F1–F12. Preserve the additional VT key sequences
	// recognized by tcell without passing private rune codes to CVT.
	if key == tcell.KeyBacktab || key >= tcell.KeyF13 && key <= tcell.KeyF20 {
		mod := 1
		if key == tcell.KeyBacktab || mods&tcell.ModShift != 0 {
			mod++
		}
		if prefix != "" {
			mod += 2
		}
		if mods&tcell.ModCtrl != 0 {
			mod += 4
		}
		if key == tcell.KeyBacktab {
			if mod == 2 {
				return send("\x1b[Z")
			}
			return send(fmt.Sprintf("\x1b[27;%d;9~", mod))
		}
		codes := [...]int{25, 26, 28, 29, 31, 32, 33, 34}
		code := codes[key-tcell.KeyF13]
		if mod == 1 {
			return send(fmt.Sprintf("\x1b[%d~", code))
		}
		return send(fmt.Sprintf("\x1b[%d;%d~", code, mod))
	}
	if key >= tcell.KeyF1 && key <= tcell.KeyF12 {
		code = cvt.KeyF1 + rune(key-tcell.KeyF1)
	}
	if code == 0 {
		return errors.New("unsupported terminal key")
	}
	k := cvt.KeyPressEvent{Code: code}
	if prefix != "" {
		k.Mod |= cvt.ModAlt
	}
	if mods&tcell.ModCtrl != 0 {
		k.Mod |= cvt.ModCtrl
	}
	if mods&tcell.ModShift != 0 {
		k.Mod |= cvt.ModShift
	}
	s.vt.SendKey(k)
	return s.flush(send)
}

// Paste submits the entire paste atomically, including mode delimiters.
func (s *Screen) Paste(text string, send func(string, string, string) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil || s.frozen != nil {
		return io.ErrClosedPipe
	}
	if s.modes.BracketedPaste {
		return send(ansi.BracketedPasteStart, text, ansi.BracketedPasteEnd)
	}
	return send("", text, "")
}

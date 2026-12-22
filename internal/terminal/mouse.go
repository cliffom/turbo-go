package terminal

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"
)

var buttons = map[tcell.ButtonMask]ansi.MouseButton{
	tcell.ButtonPrimary: ansi.MouseLeft, tcell.ButtonMiddle: ansi.MouseMiddle, tcell.ButtonSecondary: ansi.MouseRight,
	tcell.WheelUp: ansi.MouseWheelUp, tcell.WheelDown: ansi.MouseWheelDown, tcell.WheelLeft: ansi.MouseWheelLeft, tcell.WheelRight: ansi.MouseWheelRight,
	tcell.Button4: ansi.MouseBackward, tcell.Button5: ansi.MouseForward, tcell.Button6: ansi.MouseButton10, tcell.Button7: ansi.MouseButton11,
}

// MouseMotion reports whether the host needs to capture passive motion.
func (s *Screen) MouseMotion() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.modes.MouseAny
}

// Mouse checks tracking and encodes the event under the same lock as Feed.
// The result tells the caller whether the child saw the press.
func (s *Screen) Mouse(e *tcell.EventMouse, previous tcell.ButtonMask, send func(string) error) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.modes
	x, y := e.Position()
	if s.vt == nil || s.frozen != nil || x < 0 || y < 0 || x >= s.vt.Width() || y >= s.vt.Height() {
		return false, nil
	}
	normal := m.MouseNormal || m.MouseButton || m.MouseAny
	if !normal && !m.MouseX10 {
		return false, nil
	}
	key := e.Buttons()
	release := key == 0 && previous != 0
	motion := key == previous
	if motion && !m.MouseAny && (!m.MouseButton || key == 0) || release && !normal {
		return false, nil
	}
	if release && m.MouseSGR {
		key = previous
	}
	button, ok := buttons[key]
	if key != 0 && !ok {
		return false, nil
	}
	mods := e.Modifiers()
	if !normal {
		if button > ansi.MouseRight {
			return false, nil
		}
		mods = 0
	}
	code := ansi.EncodeMouseButton(button, motion, mods&tcell.ModShift != 0, mods&(tcell.ModAlt|tcell.ModMeta) != 0, mods&tcell.ModCtrl != 0)
	var data string
	const offset = 32
	switch {
	case m.MouseSGR:
		data = ansi.MouseSgr(code, x, y, release)
	case m.MouseUrxvt:
		data = fmt.Sprintf("\x1b[%d;%d;%dM", int(code)+offset, x+1, y+1)
	case m.MouseUTF8:
		if x+offset+1 > 0x7ff || y+offset+1 > 0x7ff {
			return false, nil
		}
		data = fmt.Sprintf("\x1b[M%c%c%c", code+offset, x+1+offset, y+1+offset)
	default:
		// Classic reports use single bytes even above column 95.
		if x+offset+1 > 255 || y+offset+1 > 255 {
			return false, nil
		}
		data = "\x1b[M" + string([]byte{code + offset, byte(x + offset + 1), byte(y + offset + 1)})
	}
	return true, send(data)
}

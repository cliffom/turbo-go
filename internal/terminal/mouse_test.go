package terminal

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestMouseModes(t *testing.T) {
	s := New(132, 43, nil)
	defer func() { _ = s.Close() }()
	const left = tcell.ButtonPrimary
	for _, tt := range []struct {
		mode         string
		button, prev tcell.ButtonMask
		mods         tcell.ModMask
		want         string
	}{
		{"", left, 0, 0, ""},
		{"\x1b[?1005h\x1bc\x1b[?1000h", left, 0, 0, "\x1b[M \xa4K"},
		{"\x1b[?1015h\x1bc\x1b[?1000h", left, 0, 0, "\x1b[M \xa4K"},
		{"\x1bc\x1b[?9h", left, 0, tcell.ModCtrl, "\x1b[M \xa4K"},
		{"", 0, left, 0, ""},
		{"\x1b[?9l\x1b[?1000h", 0, left, 0, "\x1b[M#\xa4K"},
		{"", left, left, 0, ""},
		{"\x1b[?1005h", left, 0, 0, "\x1b[M ¤K"},
		{"\x1b[?1005l\x1b[?1015h", left, 0, 0, "\x1b[32;132;43M"},
		{"\x1b[?1015l\x1b[?1006h", tcell.ButtonMiddle, 0, 0, "\x1b[<1;132;43M"},
		{"", 0, tcell.ButtonSecondary, 0, "\x1b[<2;132;43m"},
		{"", tcell.WheelDown, 0, tcell.ModAlt, "\x1b[<73;132;43M"},
		{"\x1b[?1002h", left, left, tcell.ModCtrl | tcell.ModShift, "\x1b[<52;132;43M"},
		{"", 0, 0, 0, ""},
		{"\x1b[?1003h", 0, 0, 0, "\x1b[<35;132;43M"},
		{"\x1b[?1003l\x1b[?1002l\x1b[?1000l", left, 0, 0, ""},
	} {
		if err := s.Feed(tt.mode); err != nil {
			t.Fatal(err)
		}
		var got string
		sent, err := s.Mouse(tcell.NewEventMouse(131, 42, tt.button, tt.mods), tt.prev, func(data string) error { got += data; return nil })
		if err != nil || sent != (tt.want != "") || got != tt.want {
			t.Errorf("%q: got %q want %q, %v", tt.mode, got, tt.want, err)
		}
	}
}

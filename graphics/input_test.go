package graphics

import (
	"errors"
	"image"
	"math"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestControls(t *testing.T) {
	var seen controls
	for key := range keyCodes {
		bit := keyBit(Key(key))
		if bit == 0 || seen&bit != 0 {
			t.Fatal("missing or overlapping key", key)
		}
		seen |= bit
	}
	for button := range mouseCodes {
		bit := mouseBit(MouseButton(button))
		if bit == 0 || seen&bit != 0 {
			t.Fatal("missing or overlapping button", button)
		}
		seen |= bit
	}
	in := Input{down: seen}
	if in.KeyDown(255) || in.MouseDown(255) {
		t.Fatal("unknown input accepted")
	}
}

func TestLogicalPointer(t *testing.T) {
	size := image.Pt(640, 480)
	// CursorPositionF removes the display scale and letterbox offsets.
	// Supply its fractional logical coordinates, including half-pixel edges.
	for _, tt := range []struct {
		x, y   float64
		px, py int
		ok     bool
	}{
		{0, 0, 0, 0, true}, {639, 0, 639, 0, true}, {0, 479, 0, 479, true},
		{639.5, 479.5, 639, 479, true}, {12.75, 9.125, 12, 9, true},
		{-0.5, 0, 0, 0, false}, {0, -0.25, 0, 0, false}, {640, 10, 0, 0, false},
		{12, 480, 0, 0, false}, {-80, 240, 0, 0, false}, {720, 240, 0, 0, false},
		{math.NaN(), 4, 0, 0, false},
	} {
		var s inputState
		x, y, ok := s.filter(sample{x: tt.x, y: tt.y}, size).MousePosition()
		if x != tt.px || y != tt.py || ok != tt.ok {
			t.Errorf("(%v, %v) mapped to (%d, %d, %t)", tt.x, tt.y, x, y, ok)
		}
	}
}

func TestDrag(t *testing.T) {
	var s inputState
	size := image.Pt(10, 10)
	left := mouseBit(MouseLeft)
	at := func(buttons controls, x float64) Input {
		return s.filter(sample{down: buttons, x: x, y: 4}, size)
	}
	for _, x := range []float64{-1, 2, 3} {
		if at(left, x).MouseDown(MouseLeft) {
			t.Fatal("press in the margin started a stroke")
		}
	}
	at(0, 3)
	start := at(left, 3)
	drag := at(left, 7)
	outside := at(left, 10)
	end := at(0, 11)
	if !start.MousePressed(MouseLeft) || !start.MouseDown(MouseLeft) || drag.MousePressed(MouseLeft) || !drag.MouseDown(MouseLeft) || !outside.MouseDown(MouseLeft) || !end.MouseReleased(MouseLeft) || end.MouseDown(MouseLeft) {
		t.Fatal(start, drag, outside, end)
	}
	if _, _, inside := outside.MousePosition(); inside || at(0, 3).MouseReleased(MouseLeft) {
		t.Fatal("outside drag or repeated release")
	}
}

func TestFocusedFrames(t *testing.T) {
	var frames []Input
	c, err := New(10, 10)
	if err != nil {
		t.Fatal(err)
	}
	w := window{canvas: *c, next: func(in Input) bool {
		frames = append(frames, in)
		return true
	}}
	step := func(focus bool, raw controls) {
		t.Helper()
		if err := w.advance(focus, sample{down: raw, x: 2, y: 3}); err != nil {
			t.Fatal(err)
		}
	}
	held := keyBit(KeyRight) | mouseBit(MouseLeft)
	step(true, held)
	step(true, held)
	if !frames[0].KeyPressed(KeyRight) || !frames[1].KeyDown(KeyRight) || frames[1].KeyPressed(KeyRight) {
		t.Fatal(frames)
	}
	background := held | keyBit(keyEscape) | keyBit(KeySpace) | mouseBit(MouseRight)
	for range 100 {
		step(false, background)
	}
	step(true, background)
	step(true, background)
	if len(frames) != 4 || !frames[2].KeyReleased(KeyRight) || !frames[2].MouseReleased(MouseLeft) || frames[2].down != 0 || frames[3].down != 0 || frames[3].released != 0 {
		t.Fatal("input replayed on resume", frames)
	}
	step(true, 0)
	step(true, held)
	if !frames[5].KeyPressed(KeyRight) || !frames[5].MousePressed(MouseLeft) {
		t.Fatal("new press suppressed", frames)
	}
	if err := w.advance(true, sample{down: keyBit(keyEscape)}); !errors.Is(err, ebiten.Termination) || len(frames) != 6 {
		t.Fatal("Escape did not stop before callback", err, frames)
	}
	if err := w.advance(true, sample{}); !errors.Is(err, ebiten.Termination) || len(frames) != 6 {
		t.Fatal("callback after Escape", err, frames)
	}
	w = window{canvas: *c}
	step(false, keyBit(keyEscape))
	step(true, 0)
	if err := w.advance(true, sample{down: keyBit(keyEscape)}); !errors.Is(err, ebiten.Termination) {
		t.Fatal("static Escape", err)
	}
}

func TestRapidPress(t *testing.T) {
	var s inputState
	size := image.Pt(640, 480)
	both := keyBit(KeySpace) | mouseBit(MouseLeft)
	raw := sample{down: both, pressed: both, x: 10, y: 15}
	s.filter(raw, size)
	raw.x = 400
	again := s.filter(raw, size)
	if !again.KeyPressed(KeySpace) || !again.KeyReleased(KeySpace) || !again.MousePressed(MouseLeft) || !again.MouseReleased(MouseLeft) || again.down != both {
		t.Fatal("missed re-press", again)
	}
	raw.x = -1
	outside := s.filter(raw, size)
	if !outside.MouseReleased(MouseLeft) || outside.MouseDown(MouseLeft) || outside.MousePressed(MouseLeft) {
		t.Fatal("re-press in margin", outside)
	}
	raw.x = 10
	if !s.filter(raw, size).MousePressed(MouseLeft) {
		t.Fatal("suppressed new stroke")
	}
	s.paused = true
	if in := s.filter(raw, size); in.pressed != 0 || in.down != 0 {
		t.Fatal("focus click replayed", in)
	}
	if in := s.filter(raw, size); in.pressed != both || in.released != 0 {
		t.Fatal("blocked after fresh press", in)
	}
}

func TestInitialFocus(t *testing.T) {
	var frames []Input
	w := window{canvas: *artCanvas(t, 2, 2), next: func(in Input) bool { frames = append(frames, in); return true }}
	for _, focused := range []bool{false, true, false, true, true} {
		if err := w.advance(focused, sample{down: mouseBit(MouseLeft)}); err != nil {
			t.Fatal(err)
		}
	}
	if len(frames) != 3 || frames[0].Interrupted() || !frames[1].Interrupted() || frames[2].Interrupted() {
		t.Fatal("expected an interruption only on return", frames)
	}
	for _, in := range frames {
		if in.MouseDown(MouseLeft) || in.MousePressed(MouseLeft) {
			t.Fatal("accepted focus click", in)
		}
	}
}

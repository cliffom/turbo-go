package graphics

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// Key identifies a physical key, independent of text entry or auto-repeat.
type Key uint8

// Keys available during animation. Escape is reserved for closing the window.
const (
	KeyLeft Key = iota
	KeyRight
	KeyUp
	KeyDown
	KeySpace
	KeyEnter
	KeyShiftLeft
	KeyShiftRight
	KeyBackspace
	KeyTab
	KeyA
	KeyB
	KeyC
	KeyD
	KeyE
	KeyF
	KeyG
	KeyH
	KeyI
	KeyJ
	KeyK
	KeyL
	KeyM
	KeyN
	KeyO
	KeyP
	KeyQ
	KeyR
	KeyS
	KeyT
	KeyU
	KeyV
	KeyW
	KeyX
	KeyY
	KeyZ
	Key0
	Key1
	Key2
	Key3
	Key4
	Key5
	Key6
	Key7
	Key8
	Key9
	keyEscape
)

// MouseButton identifies a button on the pointing device.
type MouseButton uint8

// Mouse buttons available during animation.
const (
	MouseLeft MouseButton = iota
	MouseRight
	MouseMiddle
)

// Keep the public key and button numbers independent of the window backend.
var keyCodes = [...]ebiten.Key{
	KeyLeft:       ebiten.KeyArrowLeft,
	KeyRight:      ebiten.KeyArrowRight,
	KeyUp:         ebiten.KeyArrowUp,
	KeyDown:       ebiten.KeyArrowDown,
	KeySpace:      ebiten.KeySpace,
	KeyEnter:      ebiten.KeyEnter,
	KeyShiftLeft:  ebiten.KeyShiftLeft,
	KeyShiftRight: ebiten.KeyShiftRight,
	KeyBackspace:  ebiten.KeyBackspace,
	KeyTab:        ebiten.KeyTab,
	KeyA:          ebiten.KeyA,
	KeyB:          ebiten.KeyB,
	KeyC:          ebiten.KeyC,
	KeyD:          ebiten.KeyD,
	KeyE:          ebiten.KeyE,
	KeyF:          ebiten.KeyF,
	KeyG:          ebiten.KeyG,
	KeyH:          ebiten.KeyH,
	KeyI:          ebiten.KeyI,
	KeyJ:          ebiten.KeyJ,
	KeyK:          ebiten.KeyK,
	KeyL:          ebiten.KeyL,
	KeyM:          ebiten.KeyM,
	KeyN:          ebiten.KeyN,
	KeyO:          ebiten.KeyO,
	KeyP:          ebiten.KeyP,
	KeyQ:          ebiten.KeyQ,
	KeyR:          ebiten.KeyR,
	KeyS:          ebiten.KeyS,
	KeyT:          ebiten.KeyT,
	KeyU:          ebiten.KeyU,
	KeyV:          ebiten.KeyV,
	KeyW:          ebiten.KeyW,
	KeyX:          ebiten.KeyX,
	KeyY:          ebiten.KeyY,
	KeyZ:          ebiten.KeyZ,
	Key0:          ebiten.KeyDigit0,
	Key1:          ebiten.KeyDigit1,
	Key2:          ebiten.KeyDigit2,
	Key3:          ebiten.KeyDigit3,
	Key4:          ebiten.KeyDigit4,
	Key5:          ebiten.KeyDigit5,
	Key6:          ebiten.KeyDigit6,
	Key7:          ebiten.KeyDigit7,
	Key8:          ebiten.KeyDigit8,
	Key9:          ebiten.KeyDigit9,
	keyEscape:     ebiten.KeyEscape,
}

var mouseCodes = [...]ebiten.MouseButton{
	MouseLeft:   ebiten.MouseButtonLeft,
	MouseRight:  ebiten.MouseButtonRight,
	MouseMiddle: ebiten.MouseButtonMiddle,
}

// The keyboard and mouse fit in one word, with the mouse buttons after the keys.
type controls uint64

func keyBit(key Key) controls {
	if int(key) >= len(keyCodes) {
		return 0
	}
	return 1 << key
}

func mouseBit(button MouseButton) controls {
	if int(button) >= len(mouseCodes) {
		return 0
	}
	return 1 << (len(keyCodes) + int(button))
}

// Input is a snapshot for one animation callback. Snapshots are safe to keep.
// With [Canvas.AnimateFixed], the first tick in a batch receives all observed
// transitions since the last tick. A tap can report both pressed and released
// with no button held. Later ticks see only the latest held state and positions.
type Input struct {
	pad                     Gamepad
	down, pressed, released controls
	x, y                    int
	inside, interrupted     bool
}

// Interrupted reports a return to focus or, with [Canvas.AnimateFixed],
// a gap longer than 250 ms. It lasts one callback. The program decides
// whether to pause play.
func (in Input) Interrupted() bool { return in.interrupted }

// KeyDown reports whether key is held in the latest sample.
func (in Input) KeyDown(key Key) bool { return in.down&keyBit(key) != 0 }

// KeyPressed reports a press once, even if the key has since been released.
func (in Input) KeyPressed(key Key) bool { return in.pressed&keyBit(key) != 0 }

// KeyReleased reports a release once, including after losing focus.
func (in Input) KeyReleased(key Key) bool { return in.released&keyBit(key) != 0 }

// MousePosition returns the logical pixel under the pointer, or (0, 0, false)
// outside the canvas, including the margins of a resized window.
func (in Input) MousePosition() (x, y int, inside bool) { return in.x, in.y, in.inside }

// MouseDown reports a held button, including during a drag outside the canvas.
// A press that starts outside the canvas is ignored until release.
func (in Input) MouseDown(button MouseButton) bool { return in.down&mouseBit(button) != 0 }

// MousePressed reports a button press once, even if the button is now up.
func (in Input) MousePressed(button MouseButton) bool {
	return in.pressed&mouseBit(button) != 0
}

// MouseReleased reports a release once, including after losing focus.
func (in Input) MouseReleased(button MouseButton) bool {
	return in.released&mouseBit(button) != 0
}

type inputState struct {
	pad             gamepadState
	down, blocked   controls
	paused, sampled bool
}

// A control can go up and come back down between consecutive updates.
// Keep the new press as well as the held state so separate strokes stay separate.
type sample struct {
	pad           gamepadSample
	down, pressed controls
	x, y          float64
}

func (s *inputState) filter(raw sample, size image.Point) Input {
	var in Input
	// A window can start unfocused. Block its focus click without
	// announcing a return before the program has received any input.
	in.interrupted = s.paused && s.sampled
	s.sampled = true
	in.pad = s.pad.filter(raw.pad, s.paused)
	// The window has converted the pointer to logical canvas coordinates.
	// Test before truncating so a fraction just left of zero stays outside.
	if raw.x >= 0 && raw.x < float64(size.X) && raw.y >= 0 && raw.y < float64(size.Y) {
		in.x, in.y, in.inside = int(raw.x), int(raw.y), true
	}
	if s.paused {
		// Neither the click that brought us back nor a held key may start
		// an action. Report the old controls as released exactly once.
		s.blocked = raw.down
		s.paused = false
	} else {
		s.blocked &= raw.down &^ raw.pressed
		if !in.inside {
			for button := range mouseCodes {
				s.blocked |= (raw.down&^s.down | raw.pressed) & mouseBit(MouseButton(button))
			}
		}
	}
	in.down = raw.down &^ s.blocked
	in.pressed = in.down & (^s.down | raw.pressed)
	in.released = s.down & (^in.down | raw.pressed)
	s.down = in.down
	return in
}

func readControls(static bool) sample {
	var raw sample
	if static {
		raw.readKey(keyEscape)
		return raw
	}
	raw.x, raw.y = ebiten.CursorPositionF()
	for key := range keyCodes {
		raw.readKey(Key(key))
	}
	for button, code := range mouseCodes {
		if ebiten.IsMouseButtonPressed(code) {
			bit := mouseBit(MouseButton(button))
			raw.down |= bit
			if inpututil.IsMouseButtonJustPressed(code) {
				raw.pressed |= bit
			}
		}
	}
	return raw
}

func (raw *sample) readKey(key Key) {
	code := keyCodes[key]
	if ebiten.IsKeyPressed(code) {
		raw.down |= keyBit(key)
		if inpututil.IsKeyJustPressed(code) {
			raw.pressed |= keyBit(key)
		}
	}
}

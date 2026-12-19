package graphics

import (
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// GamepadButton identifies a position on the standard gamepad layout.
type GamepadButton uint8

// Face buttons are named by position, regardless of the printed labels.
// The stick buttons are clicks. The triggers also have analog values.
const (
	ButtonSouth GamepadButton = iota
	ButtonEast
	ButtonWest
	ButtonNorth
	ButtonLeftShoulder
	ButtonRightShoulder
	ButtonLeftTrigger
	ButtonRightTrigger
	ButtonBack
	ButtonStart
	ButtonLeftStick
	ButtonRightStick
	ButtonDPadUp
	ButtonDPadDown
	ButtonDPadLeft
	ButtonDPadRight
	ButtonGuide
)

type gamepadButtons uint32

func buttonBit(b GamepadButton) gamepadButtons {
	if b > ButtonGuide {
		return 0
	}
	return 1 << b
}

type stick struct{ x, y float64 }

type gamepadSample struct {
	left, right               stick
	leftTrigger, rightTrigger float64
	down                      gamepadButtons
	connected                 bool
}

// Gamepad is a snapshot of standard controller input. Its zero value is
// disconnected. A disconnect can still report releases for one callback.
type Gamepad struct {
	gamepadSample
	pressed, released gamepadButtons
	disconnected      bool
}

// Gamepad returns the first standard controller found. It stays selected
// until lost, with one disconnected sample before selecting a replacement.
// Controls held on connection or focus return must come back to neutral first.
func (in Input) Gamepad() Gamepad { return in.pad }

// Connected reports whether a standard controller is selected.
func (p Gamepad) Connected() bool { return p.connected }

// Disconnected reports a loss of the selected controller once. With
// [Canvas.AnimateFixed], Connected can also be true if a controller
// reconnected before the next tick.
func (p Gamepad) Disconnected() bool { return p.disconnected }

// Down reports whether the button is held in the latest sample.
func (p Gamepad) Down(b GamepadButton) bool { return p.down&buttonBit(b) != 0 }

// Pressed reports a press once, even if the button is now up.
func (p Gamepad) Pressed(b GamepadButton) bool { return p.pressed&buttonBit(b) != 0 }

// Released reports a release once, including after disconnection or loss of focus.
func (p Gamepad) Released(b GamepadButton) bool { return p.released&buttonBit(b) != 0 }

// LeftStick returns axes from -1 to 1, positive right and down. Center is
// (0, 0). Allow for drift, e.g. move right only when x > 0.35.
func (p Gamepad) LeftStick() (x, y float64) { return p.left.x, p.left.y }

// RightStick uses the same range and directions as LeftStick.
func (p Gamepad) RightStick() (x, y float64) { return p.right.x, p.right.y }

// Triggers returns pressures from 0 (released) to 1 (fully pressed).
func (p Gamepad) Triggers() (left, right float64) { return p.leftTrigger, p.rightTrigger }

type gamepadState struct {
	ids                   []ebiten.GamepadID
	id                    ebiten.GamepadID
	connected             bool
	down, blocked         gamepadButtons
	blockLeft, blockRight bool
}

// Allow for resting noise only when deciding whether to re-enable a
// control. Leave ordinary movement thresholds to the game.
const (
	stickCenter = 0.15
	triggerRest = 0.05
)

func (v stick) centered() bool {
	return v.x*v.x+v.y*v.y <= stickCenter*stickCenter
}

func (s *gamepadState) filter(raw gamepadSample, paused bool) Gamepad {
	if !raw.connected {
		p := Gamepad{released: s.down, disconnected: s.connected}
		s.connected, s.down = false, 0
		return p
	}

	// Keep each trigger's analog and digital readings blocked together,
	// even if the button switches off before the trigger is fully released.
	held := raw.down
	if raw.leftTrigger > triggerRest {
		held |= buttonBit(ButtonLeftTrigger)
	}
	if raw.rightTrigger > triggerRest {
		held |= buttonBit(ButtonRightTrigger)
	}
	reset := paused || !s.connected
	if reset {
		s.blocked = held
	}
	if reset || s.blockLeft {
		s.blockLeft = !raw.left.centered()
		raw.left = stick{}
	}
	if reset || s.blockRight {
		s.blockRight = !raw.right.centered()
		raw.right = stick{}
	}
	if reset || s.blocked&buttonBit(ButtonLeftTrigger) != 0 {
		raw.leftTrigger = 0
	}
	if reset || s.blocked&buttonBit(ButtonRightTrigger) != 0 {
		raw.rightTrigger = 0
	}
	s.blocked &= held
	raw.down &^= s.blocked
	p := Gamepad{gamepadSample: raw, pressed: raw.down &^ s.down, released: s.down &^ raw.down}
	s.connected, s.down = true, raw.down
	return p
}

func (s *gamepadState) selectPad(ids []ebiten.GamepadID, mapped func(ebiten.GamepadID) bool) bool {
	if s.connected {
		// Let the game observe a disconnect even if another pad is ready.
		return slices.Contains(ids, s.id) && mapped(s.id)
	}
	for _, id := range ids {
		if mapped(id) {
			s.id = id
			return true
		}
	}
	return false
}

var standardButtons = [...]GamepadButton{
	ebiten.StandardGamepadButtonRightBottom:      ButtonSouth,
	ebiten.StandardGamepadButtonRightRight:       ButtonEast,
	ebiten.StandardGamepadButtonRightLeft:        ButtonWest,
	ebiten.StandardGamepadButtonRightTop:         ButtonNorth,
	ebiten.StandardGamepadButtonFrontTopLeft:     ButtonLeftShoulder,
	ebiten.StandardGamepadButtonFrontTopRight:    ButtonRightShoulder,
	ebiten.StandardGamepadButtonFrontBottomLeft:  ButtonLeftTrigger,
	ebiten.StandardGamepadButtonFrontBottomRight: ButtonRightTrigger,
	ebiten.StandardGamepadButtonCenterLeft:       ButtonBack,
	ebiten.StandardGamepadButtonCenterRight:      ButtonStart,
	ebiten.StandardGamepadButtonLeftStick:        ButtonLeftStick,
	ebiten.StandardGamepadButtonRightStick:       ButtonRightStick,
	ebiten.StandardGamepadButtonLeftTop:          ButtonDPadUp,
	ebiten.StandardGamepadButtonLeftBottom:       ButtonDPadDown,
	ebiten.StandardGamepadButtonLeftLeft:         ButtonDPadLeft,
	ebiten.StandardGamepadButtonLeftRight:        ButtonDPadRight,
	ebiten.StandardGamepadButtonCenterCenter:     ButtonGuide,
}

func (s *gamepadState) read() gamepadSample {
	s.ids = ebiten.AppendGamepadIDs(s.ids[:0])
	if !s.selectPad(s.ids, ebiten.IsStandardGamepadLayoutAvailable) {
		return gamepadSample{}
	}

	// inpututil has already sampled the buttons for this update.
	var buttons [ebiten.StandardGamepadButtonMax + 1]ebiten.StandardGamepadButton
	var down gamepadButtons
	for _, b := range inpututil.AppendPressedStandardGamepadButtons(s.id, buttons[:0]) {
		down |= buttonBit(standardButtons[b])
	}
	return gamepadSample{
		connected: true, down: down,
		left: stick{
			ebiten.StandardGamepadAxisValue(s.id, ebiten.StandardGamepadAxisLeftStickHorizontal),
			ebiten.StandardGamepadAxisValue(s.id, ebiten.StandardGamepadAxisLeftStickVertical),
		},
		right: stick{
			ebiten.StandardGamepadAxisValue(s.id, ebiten.StandardGamepadAxisRightStickHorizontal),
			ebiten.StandardGamepadAxisValue(s.id, ebiten.StandardGamepadAxisRightStickVertical),
		},
		leftTrigger:  ebiten.StandardGamepadButtonValue(s.id, ebiten.StandardGamepadButtonFrontBottomLeft),
		rightTrigger: ebiten.StandardGamepadButtonValue(s.id, ebiten.StandardGamepadButtonFrontBottomRight),
	}
}

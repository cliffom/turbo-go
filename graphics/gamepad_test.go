package graphics

import (
	"image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestGamepadButtons(t *testing.T) {
	var seen gamepadButtons
	for _, b := range standardButtons {
		bit := buttonBit(b)
		if bit == 0 || bit&seen != 0 {
			t.Fatalf("missing or duplicate button %d", b)
		}
		seen |= bit
	}
	if len(standardButtons) != int(ebiten.StandardGamepadButtonMax)+1 ||
		standardButtons[ebiten.StandardGamepadButtonRightBottom] != ButtonSouth ||
		standardButtons[ebiten.StandardGamepadButtonLeftTop] != ButtonDPadUp {
		t.Fatal("incomplete or incorrect standard layout")
	}
	var s gamepadState
	idle := gamepadSample{connected: true}
	s.filter(idle, false)
	held := gamepadSample{connected: true, down: seen}
	press := s.filter(held, false)
	repeat := s.filter(held, false)
	release := s.filter(idle, false)
	for _, b := range standardButtons {
		if !press.Pressed(b) || !press.Down(b) || press.Released(b) ||
			repeat.Pressed(b) || !repeat.Down(b) || repeat.Released(b) ||
			!release.Released(b) || release.Down(b) || release.Pressed(b) {
			t.Errorf("bad transitions for button %d", b)
		}
	}
	if press.Down(255) || press.Pressed(255) || release.Released(255) {
		t.Fatal("accepted unknown button")
	}
}

func TestGamepadSelection(t *testing.T) {
	var s gamepadState
	const (
		unmapped ebiten.GamepadID = iota
		second
		first
	)
	mapped := func(id ebiten.GamepadID) bool { return id != unmapped }
	step := func(ids ...ebiten.GamepadID) Gamepad {
		connected := s.selectPad(ids, mapped)
		return s.filter(gamepadSample{connected: connected, down: buttonBit(ButtonStart)}, false)
	}
	if step(unmapped) != (Gamepad{}) || !step(unmapped, first).Connected() || s.id != first {
		t.Fatal("failed to find first mapped controller")
	}
	if p := step(second, first); !p.Connected() || p.Down(ButtonStart) || s.id != first {
		t.Fatal("new controller stole input or held Start leaked", p)
	}
	s.filter(gamepadSample{connected: true}, false)
	if !step(second, first).Pressed(ButtonStart) {
		t.Fatal("missed Start after release")
	}
	if p := step(second); p.Connected() || !p.Released(ButtonStart) {
		t.Fatal("replacement hid disconnect", p)
	}
	if p := step(second); !p.Connected() || p.Down(ButtonStart) || p.Released(ButtonStart) || s.id != second {
		t.Fatal("replacement did not start neutral", p)
	}
	mapped = func(ebiten.GamepadID) bool { return false }
	if p := step(second); !p.Disconnected() || p.Connected() {
		t.Fatal("kept a controller after losing its mapping")
	}
}

func TestGamepadFrames(t *testing.T) {
	for _, event := range []string{"disconnect", "focus"} {
		t.Run(event, func(t *testing.T) {
			c, err := New(8, 8)
			if err != nil {
				t.Fatal(err)
			}
			var frames []Input
			w := window{canvas: *c, next: func(in Input) bool {
				frames = append(frames, in)
				return true
			}}
			step := func(focus bool, raw sample) {
				t.Helper()
				if err := w.advance(focus, raw); err != nil {
					t.Fatal(err)
				}
			}
			idle := sample{pad: gamepadSample{connected: true}}
			held := sample{down: keyBit(KeySpace) | mouseBit(MouseLeft), pad: gamepadSample{
				connected: true, down: buttonBit(ButtonDPadRight) | buttonBit(ButtonSouth) | buttonBit(ButtonWest) | buttonBit(ButtonRightTrigger),
				left: stick{1, -0.5}, right: stick{-1, 0.8}, leftTrigger: 0.25, rightTrigger: 1,
			}}
			step(true, idle)
			step(true, held)
			step(true, held)
			press := frames[1]
			if !press.KeyPressed(KeySpace) || !press.MousePressed(MouseLeft) || !press.Gamepad().Pressed(ButtonSouth) || !press.Gamepad().Down(ButtonWest) {
				t.Fatal("missing simultaneous inputs", press)
			}
			p := frames[2].Gamepad()
			x, y := p.LeftStick()
			rx, ry := p.RightStick()
			l, r := p.Triggers()
			if x != 1 || y != -.5 || rx != -1 || ry != .8 || l != .25 || r != 1 || p.pressed != 0 || p.down != held.pad.down {
				t.Fatal("held state", p)
			}
			if event == "focus" {
				step(false, held)
				step(false, idle)
				if len(frames) != 3 {
					t.Fatal("callback while unfocused")
				}
				step(true, held)
			} else {
				step(true, sample{down: held.down})
				if !frames[3].KeyDown(KeySpace) || !frames[3].MouseDown(MouseLeft) {
					t.Fatal("disconnect interrupted keyboard or mouse")
				}
				step(true, sample{})
				if frames[4].Gamepad() != (Gamepad{}) {
					t.Fatal("repeated release")
				}
			}
			want := Gamepad{released: held.pad.down}
			want.connected = event == "focus"
			want.disconnected = event == "disconnect"
			if got := frames[3].Gamepad(); got != want {
				t.Fatal("release", got, want)
			}
			for range 3 {
				step(true, held)
				if got := frames[len(frames)-1].Gamepad(); got != (Gamepad{gamepadSample: idle.pad}) {
					t.Fatal("replayed held controls", got)
				}
			}
			step(true, idle)
			step(true, held)
			if frames[len(frames)-1].Gamepad() != press.Gamepad() || !press.Gamepad().Pressed(ButtonSouth) {
				t.Fatal("lost fresh input or changed retained snapshot")
			}
		})
	}
}

func TestGamepadIndependentControls(t *testing.T) {
	var s gamepadState
	raw := gamepadSample{connected: true, left: stick{.6, 0}, right: stick{0, -.9}, leftTrigger: .3, rightTrigger: 1,
		down: buttonBit(ButtonRightTrigger) | buttonBit(ButtonSouth)}
	s.filter(raw, false)
	raw.down = 0
	raw.rightTrigger = .4
	raw.left = stick{.03, -.02}
	raw.leftTrigger = 0
	s.filter(raw, false)
	raw.down = buttonBit(ButtonSouth) | buttonBit(ButtonLeftTrigger) | buttonBit(ButtonRightTrigger)
	raw.left = stick{.1, 0}
	raw.leftTrigger = .8
	raw.rightTrigger = 1
	p := s.filter(raw, false)
	if p.left != raw.left || p.right != (stick{}) || p.leftTrigger != .8 || p.rightTrigger != 0 ||
		!p.Pressed(ButtonSouth) || !p.Pressed(ButtonLeftTrigger) || p.Down(ButtonRightTrigger) {
		t.Fatal("blocked unrelated controls or rearmed a partial trigger", p)
	}
}

// Compare the same keyboard and mouse scan with discovery disabled, with
// no devices, and with a supplied standard pad. The last case excludes
// device I/O and measures selection and filtering of an already sampled pad.
func BenchmarkGamepad(b *testing.B) {
	for _, mode := range []string{"Skip", "NoDevice", "MappedSample"} {
		b.Run(mode, func(b *testing.B) {
			var s inputState
			size := image.Pt(640, 480)
			ids := []ebiten.GamepadID{0}
			mapped := func(ebiten.GamepadID) bool { return true }
			b.ReportAllocs()
			for b.Loop() {
				raw := readControls(false)
				switch mode {
				case "NoDevice":
					raw.pad = s.pad.read()
				case "MappedSample":
					raw.pad = gamepadSample{connected: s.pad.selectPad(ids, mapped), down: buttonBit(ButtonSouth), left: stick{.8, 0}}
				}
				_ = s.filter(raw, size)
			}
		})
	}
}

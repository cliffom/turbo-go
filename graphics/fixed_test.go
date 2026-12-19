package graphics

import (
	"errors"
	"image"
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
)

func TestAnimateFixedValidation(t *testing.T) {
	c := artCanvas(t, 2, 2)
	update, draw := func(Input) bool { return true }, func() {}
	for _, hz := range []int{math.MinInt, -1, 0, maxUpdateRate + 1, math.MaxInt} {
		if c.AnimateFixed(hz, update, draw, WindowOptions{}) == nil {
			t.Errorf("accepted %d Hz", hz)
		}
	}
	if c.AnimateFixed(60, nil, draw, WindowOptions{}) == nil ||
		c.AnimateFixed(60, update, nil, WindowOptions{}) == nil ||
		c.AnimateFixed(60, update, draw, WindowOptions{InitialScale: -1}) == nil ||
		(&Canvas{}).AnimateFixed(60, update, draw, WindowOptions{}) == nil || displayStarted.Load() {
		t.Fatal("invalid animation started the display")
	}
}

func TestFixedCadence(t *testing.T) {
	for _, hz := range []int{30, 60, 120} {
		var now time.Time
		updates, draws := 0, 0
		a := fixedAnimation{hz: 60, now: func() time.Time { return now }, draw: func() { draws++ }}
		update := func(Input) bool { updates++; return true }
		for i := 0; i <= 3*hz; i++ {
			now = time.Unix(0, int64(i)*int64(time.Second)/int64(hz))
			n, interrupted := a.steps(false)
			before := updates
			if interrupted || !a.advance(n, Input{}, update) || updates != i*60/hz || draws != min(i, i*60/hz) {
				t.Fatalf("%d Hz frame %d: %d updates (+%d), %d draws", hz, i, updates, updates-before, draws)
			}
		}
	}
}

func TestFixedClock(t *testing.T) {
	// Tolerate one nanosecond, but never add the allowance to the clock.
	now := time.Unix(0, 0)
	a := fixedAnimation{hz: 100, now: func() time.Time { return now }}
	for _, tc := range []struct {
		at   time.Duration
		want int
	}{
		{0, 0}, {10*time.Millisecond - 2, 0}, {10*time.Millisecond - 1, 1},
		{20*time.Millisecond - 2, 0}, {20 * time.Millisecond, 1},
	} {
		now = time.Unix(0, int64(tc.at))
		if n, interrupted := a.steps(false); interrupted || n != tc.want {
			t.Fatalf("at %s got %d ticks, interrupted=%t", tc.at, n, interrupted)
		}
	}

	// A truncated tick period eventually awards an extra tick. Check
	// every sample at an unrelated display rate over an hour.
	for _, hz := range []int64{1, 59, 60, maxUpdateRate} {
		a = fixedAnimation{hz: hz, now: func() time.Time { return now }}
		var ticks int64
		for i := int64(0); i <= 3600*73; i++ {
			now = time.Unix(0, i*int64(time.Second)/73)
			n, interrupted := a.steps(false)
			ticks += int64(n)
			if interrupted || ticks != i*hz/73 {
				t.Fatalf("%d Hz frame %d: %d ticks", hz, i, ticks)
			}
		}
	}
}

func TestFixedGapLimit(t *testing.T) {
	now := time.Unix(0, 0)
	a := fixedAnimation{hz: maxUpdateRate, now: func() time.Time { return now }}
	a.steps(false)
	now = now.Add(250 * time.Millisecond)
	if n, interrupted := a.steps(false); n != 60 || interrupted {
		t.Fatal(n, interrupted)
	}
	now = now.Add(250*time.Millisecond + 1)
	if n, interrupted := a.steps(false); n != 1 || !interrupted {
		t.Fatal(n, interrupted)
	}
	now = now.Add(time.Nanosecond)
	if n, interrupted := a.steps(false); n != 0 || interrupted {
		t.Fatal(n, interrupted)
	}
}

type fixedTrial struct {
	window
	now   time.Time
	ticks []Input
	draws int
}

func newFixedTrial(t *testing.T) *fixedTrial {
	f := &fixedTrial{now: time.Unix(0, 0)}
	f.canvas = *artCanvas(t, 480, 360)
	f.options = WindowOptions{IntegerScale: true, InitialScale: 2}
	f.Layout(960, 720)
	f.next = func(in Input) bool { f.ticks = append(f.ticks, in); return true }
	f.fixed = &fixedAnimation{hz: 60, now: func() time.Time { return f.now }, draw: func() { f.draws++ }}
	return f
}

func (f *fixedTrial) frame(t *testing.T, at time.Duration, raw sample) {
	t.Helper()
	f.now = time.Unix(0, int64(at))
	if err := f.advance(true, raw); err != nil {
		t.Fatal(err)
	}
}

func TestFixedTransitions(t *testing.T) {
	f := newFixedTrial(t)
	idle := sample{pad: gamepadSample{connected: true}}
	tap := sample{down: keyBit(KeySpace) | mouseBit(MouseLeft), pad: gamepadSample{connected: true, down: buttonBit(ButtonSouth)}}
	held := sample{down: keyBit(KeyRight) | mouseBit(MouseRight), x: 959, y: 719,
		pad: gamepadSample{connected: true, down: buttonBit(ButtonWest), left: stick{.7, 0}, rightTrigger: .8}}
	f.frame(t, 0, idle)
	f.frame(t, 4*time.Millisecond, tap)
	f.frame(t, 8*time.Millisecond, idle)
	f.frame(t, 50*time.Millisecond, held)
	if len(f.ticks) != 3 || f.draws != 1 {
		t.Fatal(len(f.ticks), f.draws)
	}
	for i, in := range f.ticks {
		first := i == 0
		p := in.Gamepad()
		if in.KeyPressed(KeySpace) != first || in.KeyReleased(KeySpace) != first || in.KeyDown(KeySpace) ||
			in.MousePressed(MouseLeft) != first || in.MouseReleased(MouseLeft) != first || in.MouseDown(MouseLeft) ||
			p.Pressed(ButtonSouth) != first || p.Released(ButtonSouth) != first || p.Down(ButtonSouth) {
			t.Fatalf("tap on tick %d: %+v", i, in)
		}
		x, y, ok := in.MousePosition()
		if !ok || x != 479 || y != 359 || !in.KeyDown(KeyRight) || !in.MouseDown(MouseRight) || !p.Down(ButtonWest) ||
			in.KeyPressed(KeyRight) != first || in.MousePressed(MouseRight) != first || p.Pressed(ButtonWest) != first ||
			p.left != held.pad.left || p.rightTrigger != held.pad.rightTrigger {
			t.Fatalf("held input on tick %d: %+v", i, in)
		}
	}
	f.frame(t, 58*time.Millisecond, idle)
	f.frame(t, 67*time.Millisecond, held)
	in := f.ticks[3]
	if in.pressed != held.down || in.released != held.down || !in.Gamepad().Pressed(ButtonWest) || !in.Gamepad().Released(ButtonWest) {
		t.Fatal("lost re-press", in)
	}
}

func TestFixedGamepadReconnect(t *testing.T) {
	f := newFixedTrial(t)
	idle := sample{pad: gamepadSample{connected: true}}
	held := sample{pad: gamepadSample{connected: true, down: buttonBit(ButtonEast), left: stick{1, 0}}}
	f.frame(t, 0, idle)
	f.frame(t, time.Second/60, held)
	f.frame(t, 3*time.Second/120, sample{})
	f.frame(t, 4*time.Second/120, held)
	f.frame(t, 100*time.Millisecond, held)
	if len(f.ticks) != 6 {
		t.Fatal(len(f.ticks))
	}
	for i, in := range f.ticks {
		p := in.Gamepad()
		if !p.Connected() || p.Disconnected() != (i == 1) || p.Released(ButtonEast) != (i == 1) || p.Down(ButtonEast) != (i == 0) ||
			p.Pressed(ButtonEast) != (i == 0) || (i > 0 && p.left != (stick{})) || in.Interrupted() {
			t.Fatalf("tick %d: %+v", i, in)
		}
	}
}

func TestFixedInterruption(t *testing.T) {
	for _, focusLoss := range []bool{true, false} {
		f := newFixedTrial(t)
		idle := sample{pad: gamepadSample{connected: true}}
		held := sample{down: keyBit(KeyA) | mouseBit(MouseLeft), pad: gamepadSample{connected: true, down: buttonBit(ButtonSouth)}}
		stale := sample{down: keyBit(KeyP) | mouseBit(MouseRight), pad: gamepadSample{connected: true, down: buttonBit(ButtonStart), left: stick{1, 0}}}
		f.frame(t, 0, idle)
		f.frame(t, 17*time.Millisecond, held)
		f.frame(t, 24*time.Millisecond, stale)
		at := time.Hour
		if focusLoss {
			if err := f.advance(false, sample{}); err != nil {
				t.Fatal(err)
			}
			at = 26 * time.Millisecond
		}
		f.frame(t, at, stale)
		f.frame(t, at+10*time.Millisecond, stale)
		if len(f.ticks) != 2 || f.draws != 2 {
			t.Fatal("burst or lost interruption", len(f.ticks), f.draws)
		}
		f.frame(t, at+50*time.Millisecond, stale)
		if len(f.ticks) != 5 {
			t.Fatal(len(f.ticks))
		}
		for i, in := range f.ticks[1:] {
			if in.Interrupted() != (i == 0) || in.down|in.pressed != 0 || in.pad.down|in.pad.pressed != 0 || in.pad.left != (stick{}) ||
				(i == 0 && (in.released != held.down || in.pad.released != held.pad.down)) || (i > 0 && (in.released != 0 || in.pad.released != 0)) {
				t.Fatalf("focus loss=%t, tick %d: %+v", focusLoss, i, in)
			}
		}
		f.frame(t, at+55*time.Millisecond, idle)
		f.frame(t, at+67*time.Millisecond, stale)
		if in := f.ticks[5]; in.pressed != stale.down || in.pad.pressed != stale.pad.down {
			t.Fatal("lost fresh controls", in)
		}
	}
}

func TestFixedExit(t *testing.T) {
	for _, tc := range []struct {
		at        time.Duration
		escape    bool
		wantCalls int
	}{
		{time.Millisecond, true, 0},
		{100 * time.Millisecond, false, 1},
		{time.Second, true, 0},
	} {
		f := newFixedTrial(t)
		f.frame(t, 0, sample{})
		calls := 0
		f.next = func(Input) bool { calls++; return false }
		var raw sample
		if tc.escape {
			raw.down = keyBit(keyEscape)
		}
		f.now = f.now.Add(tc.at)
		for range 2 {
			if err := f.advance(true, raw); !errors.Is(err, ebiten.Termination) || f.draws != 0 || calls != tc.wantCalls {
				t.Fatal(tc, err, calls, f.draws)
			}
		}
	}
}

func TestFixedUploads(t *testing.T) {
	f := newFixedTrial(t)
	creates, uploads := 0, 0
	present := func() {
		f.syncFrame(func(image.Image) *ebiten.Image { creates++; return new(ebiten.Image) }, func(*ebiten.Image, []byte) { uploads++ })
	}
	f.canvas.Pixel(0, 0, White)
	f.fixed.draw = func() {
		f.draws++
		if len(f.ticks) == 3 {
			f.canvas.Pixel(1, 1, Yellow)
		}
	}
	for _, ms := range []time.Duration{0, 8, 50, 58, 67, 100} {
		f.frame(t, ms*time.Millisecond, sample{})
		present()
	}
	if creates != 1 || uploads != 1 || f.draws != 3 || f.canvas.GetPixel(0, 0) != White || f.canvas.GetPixel(1, 1) != Yellow {
		t.Fatal(creates, uploads, f.draws)
	}
}

func BenchmarkFixedAnimation(b *testing.B) {
	now := time.Unix(0, 0)
	a := fixedAnimation{hz: 60, now: func() time.Time { return now }, draw: func() {}}
	in := Input{down: keyBit(KeyRight), pressed: keyBit(KeySpace)}
	update := func(Input) bool { return true }
	for b.Loop() {
		now = now.Add(time.Second / 120)
		n, _ := a.steps(false)
		a.advance(n, in, update)
	}
}

func TestFixedInitialFocus(t *testing.T) {
	// A native window can start in the background. Wait for the first
	// focused timestamp without reporting a pause or accepting the click.
	f := newFixedTrial(t)
	if err := f.advance(false, sample{}); err != nil {
		t.Fatal(err)
	}
	click := sample{down: mouseBit(MouseLeft)}
	f.frame(t, time.Second, click)
	f.frame(t, time.Second+8*time.Millisecond, click)
	if len(f.ticks) != 0 || f.draws != 0 {
		t.Fatal("initial focus advanced simulation")
	}
	f.frame(t, time.Second+17*time.Millisecond, click)
	if len(f.ticks) != 1 || f.ticks[0].Interrupted() || f.ticks[0].MouseDown(MouseLeft) {
		t.Fatal(f.ticks)
	}
}

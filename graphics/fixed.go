package graphics

import (
	"errors"
	"fmt"
	"time"
)

// Together these bound each batch to at most 60 updates.
const (
	maxUpdateRate = 240
	maxFrameGap   = 250 * time.Millisecond
)

// AnimateFixed runs update at hz ticks per second (1–240) and calls draw
// once after each batch of updates. Both callbacks are required. Paint the
// initial picture before calling AnimateFixed. The first focused frame starts
// the clock. Early frames retain the picture and buffer input for the next
// tick. Slow frames can run several updates before drawing. Returning false
// from update skips any remaining ticks and draw, then closes the window.
//
// After losing focus or a gap longer than 250 ms, one immediate update
// reports [Input.Interrupted] instead of catching up. Held controls must
// return to neutral. As with [Canvas.Animate], call once from main.
func (c *Canvas) AnimateFixed(hz int, update func(Input) bool, draw func(), options WindowOptions) error {
	if hz < 1 || hz > maxUpdateRate {
		return fmt.Errorf("graphics: AnimateFixed needs a rate from 1 to %d Hz", maxUpdateRate)
	}
	if update == nil || draw == nil {
		return errors.New("graphics: AnimateFixed needs update and draw callbacks")
	}
	return options.show(c, update, &displayStarted, func(w *window) error {
		w.fixed = &fixedAnimation{hz: int64(hz), draw: draw, now: time.Now}
		return runWindow(w)
	})
}

type fixedAnimation struct {
	hz      int64
	draw    func()
	now     func() time.Time
	last    time.Time
	credit  int64
	pending Input
	held    controls
	padHeld gamepadButtons
}

func (a *fixedAnimation) steps(resumed bool) (int, bool) {
	now := a.now()
	last := a.last
	a.last = now
	if last.IsZero() {
		return 0, false
	}
	elapsed := now.Sub(last)
	if resumed || elapsed > maxFrameGap {
		a.credit = 0
		return 1, true
	}

	// Measure fractional ticks in nanoseconds × Hz so we never round
	// the tick period. Accept a timestamp up to 1 ns early but subtract
	// the full tick, carrying even a small negative balance forward.
	const tick = int64(time.Second)
	a.credit += int64(elapsed) * a.hz
	n := (a.credit + a.hz) / tick
	a.credit -= n * tick
	return int(n), false
}

func (a *fixedAnimation) advance(n int, in Input, update func(Input) bool) bool {
	// Use the latest positions and held state. Coalesce observed edges
	// until the first tick, including a disconnect followed by reconnect.
	in.pad.disconnected = in.pad.disconnected || a.pending.pad.disconnected
	if in.interrupted {
		// Release only controls the simulation saw held. A tap abandoned
		// before its first tick must not produce a stray release.
		in.released, in.pad.released = a.held, a.padHeld
	} else {
		in.pressed |= a.pending.pressed
		in.released |= a.pending.released
		in.pad.pressed |= a.pending.pad.pressed
		in.pad.released |= a.pending.pad.released
	}
	if n == 0 {
		a.pending = in
		return true
	}
	a.pending = Input{}
	a.held, a.padHeld = in.down, in.pad.down
	for range n {
		if !update(in) {
			return false
		}
		in.pressed, in.released = 0, 0
		in.pad.pressed, in.pad.released = 0, 0
		in.interrupted, in.pad.disconnected = false, false
	}
	a.draw()
	return true
}

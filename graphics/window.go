package graphics

import (
	"errors"
	"fmt"
	"image"
	"math"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
)

// Ebitengine owns the main thread and supports only one run per process.
var displayStarted atomic.Bool

// Show displays the finished canvas until Esc or window close. Call it once
// from main, even if startup fails. Do not draw while Show is running.
func (c *Canvas) Show() error {
	return show(c, nil, &displayStarted, runWindow)
}

// Animate calls next once per focused display frame. The rate depends on
// the display and the work in next. Missed frames are never replayed.
// Draw only inside next while Animate runs. Return true to present the
// completed picture and continue. Pixels persist until overwritten or
// cleared with Clear or ClearTransparent. Return false to exit without
// presenting another frame.
//
// Losing focus pauses callbacks. On return, previously held controls report
// a release. Release held buttons and recenter deflected sticks to use them
// again. Escape, window close and returning false end normally. Call either
// Show or Animate once from main. Both report display errors.
func (c *Canvas) Animate(next func(Input) bool) error {
	if next == nil {
		return errors.New("graphics: Animate needs a frame callback")
	}
	return show(c, next, &displayStarted, runWindow)
}

func show(c *Canvas, next func(Input) bool, started *atomic.Bool, run func(*window) error) error {
	if c == nil || c.pixels == nil || c.state == nil {
		return errors.New("graphics: create a canvas with New before displaying it")
	}
	if started.Swap(true) {
		return errors.New("graphics: call Show or Animate only once per program")
	}
	if err := run(&window{canvas: *c, next: next}); err != nil {
		return fmt.Errorf("graphics: show window: %w", err)
	}
	return nil
}

type window struct {
	canvas  Canvas
	frame   *ebiten.Image
	next    func(Input) bool
	input   inputState
	stopped bool
}

func runWindow(w *window) error {
	monitor := ebiten.Monitor()
	if monitor == nil {
		return errors.New("no monitor available")
	}
	width, height := monitor.Size()
	size := initialSize(w.canvas.pixels.Bounds().Size(), width, height)
	ebiten.SetWindowTitle("Turbo Graphics")
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	ebiten.SetWindowSize(size.X, size.Y)
	// Sample focus even in the background. Sync avoids catch-up updates
	// after slow frames, debugger stops and focus changes.
	ebiten.SetRunnableOnUnfocused(true)
	ebiten.SetTPS(ebiten.SyncWithFPS)
	return ebiten.RunGame(w)
}

// Leave room for the title bar, menu and Dock. Layout keeps the original
// pixel grid even when the window needs to shrink to fit the display.
func initialSize(canvas image.Point, width, height int) image.Point {
	const displayFraction = 0.8
	scale := min(1.0, displayFraction*float64(width)/float64(canvas.X),
		displayFraction*float64(height)/float64(canvas.Y))
	return image.Pt(max(1, int(math.Round(float64(canvas.X)*scale))),
		max(1, int(math.Round(float64(canvas.Y)*scale))))
}

func (w *window) Layout(_, _ int) (int, int) {
	size := w.canvas.pixels.Bounds().Max
	return size.X, size.Y
}

func (w *window) Update() error {
	focused := ebiten.IsFocused()
	var raw sample
	if focused {
		raw = readControls(w.next == nil)
		if w.next != nil {
			raw.pad = w.input.pad.read()
			// A controller may have reconnected while updates were paused.
			if raw.pad.connected && (!w.input.pad.connected || w.input.paused) {
				configureBackButtons()
			}
		}
	}
	return w.advance(focused, raw)
}

func (w *window) advance(focused bool, raw sample) error {
	// Native resizing can force extra updates before the backend exits.
	if w.stopped {
		return ebiten.Termination
	}
	if !focused {
		w.input.paused = true
		return nil
	}
	in := w.input.filter(raw, w.canvas.pixels.Bounds().Size())
	if in.KeyDown(keyEscape) || (w.next != nil && !w.next(in)) {
		w.stopped = true
		return ebiten.Termination
	}
	return nil
}

func (w *window) Draw(screen *ebiten.Image) {
	w.syncFrame(ebiten.NewImageFromImage, (*ebiten.Image).WritePixels)
	screen.DrawImage(w.frame, nil)
}

// Update and Draw are serialized. Keep pending writes across updates until
// the retained texture has consumed the latest pixels.
func (w *window) syncFrame(create func(image.Image) *ebiten.Image, upload func(*ebiten.Image, []byte)) {
	if w.frame == nil {
		w.frame = create(w.canvas.pixels)
	} else if w.canvas.state.dirty {
		upload(w.frame, w.canvas.pixels.Pix)
	} else {
		return
	}
	w.canvas.state.dirty = false
}

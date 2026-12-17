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
// cleared with Clear. Return false to exit without presenting another frame.
//
// Losing focus pauses callbacks. On return, previously held controls report
// a release, and controls already down are ignored until released. Escape,
// window close and returning false end normally. Call either Show or Animate
// once from main. Both report display errors.
func (c *Canvas) Animate(next func(Input) bool) error {
	if next == nil {
		return errors.New("graphics: Animate needs a frame callback")
	}
	return show(c, next, &displayStarted, runWindow)
}

func show(c *Canvas, next func(Input) bool, started *atomic.Bool, run func(*window) error) error {
	if c == nil || c.pixels == nil {
		return errors.New("graphics: create a canvas with New before displaying it")
	}
	if started.Swap(true) {
		return errors.New("graphics: call Show or Animate only once per program")
	}
	if err := run(&window{pixels: c.pixels, next: next}); err != nil {
		return fmt.Errorf("graphics: show window: %w", err)
	}
	return nil
}

type window struct {
	pixels *image.RGBA
	frame  *ebiten.Image
	next   func(Input) bool
	input  inputState
	dirty  bool
}

func runWindow(w *window) error {
	monitor := ebiten.Monitor()
	if monitor == nil {
		return errors.New("no monitor available")
	}
	width, height := monitor.Size()
	size := initialSize(w.pixels.Bounds().Size(), width, height)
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
	size := w.pixels.Bounds().Max
	return size.X, size.Y
}

func (w *window) Update() error {
	focused := ebiten.IsFocused()
	var raw controls
	var x, y float64
	if focused && w.next != nil {
		raw = readControls()
		x, y = ebiten.CursorPositionF()
	} else if focused && ebiten.IsKeyPressed(ebiten.KeyEscape) {
		raw = keyBit(keyEscape)
	}
	return w.advance(focused, raw, x, y)
}

func (w *window) advance(focused bool, raw controls, x, y float64) error {
	if !focused {
		w.input.paused = true
		return nil
	}
	in := w.input.sample(raw, x, y, w.pixels.Bounds().Size())
	if in.KeyDown(keyEscape) {
		return ebiten.Termination
	}
	if w.next != nil {
		if !w.next(in) {
			return ebiten.Termination
		}
		w.dirty = true
	}
	return nil
}

func (w *window) Draw(screen *ebiten.Image) {
	// Update and Draw are serialized. Reuse the texture across frames,
	// including redraws of a paused animation or a static picture.
	if w.frame == nil {
		w.frame = ebiten.NewImageFromImage(w.pixels)
	} else if w.dirty {
		w.frame.WritePixels(w.pixels.Pix)
	}
	w.dirty = false
	screen.DrawImage(w.frame, nil)
}

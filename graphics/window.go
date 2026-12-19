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

const defaultWindowTitle = "Turbo Graphics"

// WindowOptions configures one display attempt. Its zero value matches
// [Canvas.Show] and [Canvas.Animate].
type WindowOptions struct {
	// Title sets the window title. An empty title uses "Turbo Graphics".
	Title string
	// IntegerScale centers the canvas at the largest whole-number scale
	// that fits the window, with black margins. Below 1× the entire image
	// shrinks proportionally. Drawing and input stay in canvas pixels.
	IntegerScale bool
	// InitialScale requests this many window points per canvas pixel at
	// launch. Zero means 1×. Negative values return an error. The window
	// shrinks to fit 80% of the display, in whole steps when IntegerScale
	// is set and at least 1× fits. Resizing ignores InitialScale.
	InitialScale int
}

// Show displays the finished canvas until Esc or window close. Call it once
// from main, even if startup fails. Do not draw while Show is running.
func (c *Canvas) Show() error {
	return c.ShowWithOptions(WindowOptions{})
}

// ShowWithOptions works like [Canvas.Show] with the given window settings.
func (c *Canvas) ShowWithOptions(options WindowOptions) error {
	return options.show(c, nil, &displayStarted, runWindow)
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
// again. Escape, window close and returning false end normally. Call one
// display method once from main. All report display errors.
func (c *Canvas) Animate(next func(Input) bool) error {
	return c.AnimateWithOptions(next, WindowOptions{})
}

// AnimateWithOptions works like [Canvas.Animate] with the given window settings.
func (c *Canvas) AnimateWithOptions(next func(Input) bool, options WindowOptions) error {
	if next == nil {
		return errors.New("graphics: Animate needs a frame callback")
	}
	return options.show(c, next, &displayStarted, runWindow)
}

func (options WindowOptions) show(c *Canvas, next func(Input) bool, started *atomic.Bool, run func(*window) error) error {
	if c == nil || c.pixels == nil || c.state == nil {
		return errors.New("graphics: create a canvas with New before displaying it")
	}
	if options.InitialScale < 0 {
		return errors.New("graphics: InitialScale cannot be negative")
	}
	if started.Swap(true) {
		return errors.New("graphics: display only once per program")
	}
	if options.Title == "" {
		options.Title = defaultWindowTitle
	}
	if err := run(&window{canvas: *c, next: next, options: options}); err != nil {
		return fmt.Errorf("graphics: show window: %w", err)
	}
	return nil
}

type window struct {
	options WindowOptions
	view    viewport
	canvas  Canvas
	frame   *ebiten.Image
	next    func(Input) bool
	fixed   *fixedAnimation
	input   inputState
	stopped bool
}

func runWindow(w *window) error {
	monitor := ebiten.Monitor()
	if monitor == nil {
		return errors.New("no monitor available")
	}
	width, height := monitor.Size()
	size := w.options.initialSize(w.canvas.pixels.Bounds().Size(), width, height)
	ebiten.SetWindowTitle(w.options.Title)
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
func (options WindowOptions) initialSize(canvas image.Point, width, height int) image.Point {
	const displayFraction = 0.8
	// Limit the scale before multiplying, even for a request of MaxInt.
	scale := min(float64(max(1, options.InitialScale)), displayFraction*float64(width)/float64(canvas.X),
		displayFraction*float64(height)/float64(canvas.Y))
	if options.IntegerScale && scale >= 1 {
		scale = math.Floor(scale)
	}
	return image.Pt(max(1, int(math.Round(float64(canvas.X)*scale))),
		max(1, int(math.Round(float64(canvas.Y)*scale))))
}

// Leave aspect fitting and cursor conversion to Ebitengine by default
// and whenever the window is too small for a whole-number scale.
const fitToWindowScale = 0

// Integer scaling uses window points. Ebitengine still handles Retina.
type viewport struct {
	scale  int
	offset image.Point
}

func (w *window) Layout(width, height int) (int, int) {
	size := w.canvas.pixels.Bounds().Max
	w.view = viewport{scale: fitToWindowScale}
	if w.options.IntegerScale {
		scale := min(width/size.X, height/size.Y)
		if scale >= 1 {
			w.view = viewport{scale: scale, offset: image.Pt((width-size.X*scale)/2, (height-size.Y*scale)/2)}
			return width, height
		}
	}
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
	if v := w.view; v.scale != fitToWindowScale {
		raw.x = (raw.x - float64(v.offset.X)) / float64(v.scale)
		raw.y = (raw.y - float64(v.offset.Y)) / float64(v.scale)
	}
	var steps int
	if w.fixed != nil {
		var interrupted bool
		steps, interrupted = w.fixed.steps(w.input.paused)
		// Treat a long stall like a focus change for held controls, but
		// allow Escape to close a continuously focused window immediately.
		if interrupted && !w.input.paused {
			blocked := w.input.blocked &^ raw.pressed
			if (raw.down&^blocked)&keyBit(keyEscape) != 0 {
				w.stopped = true
				return ebiten.Termination
			}
			w.input.paused = true
		}
	}
	in := w.input.filter(raw, w.canvas.pixels.Bounds().Size())
	switch {
	case in.KeyDown(keyEscape):
		w.stopped = true
	case w.fixed != nil:
		w.stopped = !w.fixed.advance(steps, in, w.next)
	case w.next != nil:
		w.stopped = !w.next(in)
	}
	if w.stopped {
		return ebiten.Termination
	}
	return nil
}

func (w *window) Draw(screen *ebiten.Image) {
	w.syncFrame(ebiten.NewImageFromImage, (*ebiten.Image).WritePixels)
	var op ebiten.DrawImageOptions
	if v := w.view; v.scale != fitToWindowScale {
		op.GeoM.Scale(float64(v.scale), float64(v.scale))
		op.GeoM.Translate(float64(v.offset.X), float64(v.offset.Y))
	}
	screen.DrawImage(w.frame, &op)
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

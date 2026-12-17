package graphics

import (
	"errors"
	"fmt"
	"image"
	"sync/atomic"

	"github.com/hajimehoshi/ebiten/v2"
)

// Ebitengine owns the main thread and supports only one run per process.
var displayStarted atomic.Bool

// Show displays the finished canvas until Esc or window close. Call it once
// from main, even if startup fails. Do not draw while Show is running.
func (c *Canvas) Show() error {
	return show(c, &displayStarted, runWindow)
}

func show(c *Canvas, started *atomic.Bool, run func(*window) error) error {
	if c == nil || c.pixels == nil {
		return errors.New("graphics: create a canvas with New before calling Show")
	}
	if started.Swap(true) {
		return errors.New("graphics: Show can only be called once per program")
	}
	if err := run(&window{pixels: c.pixels}); err != nil {
		return fmt.Errorf("graphics: show window: %w", err)
	}
	return nil
}

type window struct {
	pixels *image.RGBA
	frame  *ebiten.Image
}

func runWindow(w *window) error {
	size := w.pixels.Bounds().Max
	ebiten.SetWindowTitle("Turbo Graphics")
	ebiten.SetWindowSize(size.X, size.Y)
	return ebiten.RunGame(w)
}

func (w *window) Layout(_, _ int) (int, int) {
	size := w.pixels.Bounds().Max
	return size.X, size.Y
}

func (w *window) Update() error {
	if ebiten.IsKeyPressed(ebiten.KeyEscape) {
		return ebiten.Termination
	}
	return nil
}

func (w *window) Draw(screen *ebiten.Image) {
	// Upload once and repaint from the same image on every redraw.
	if w.frame == nil {
		w.frame = ebiten.NewImageFromImage(w.pixels)
	}
	screen.DrawImage(w.frame, nil)
}

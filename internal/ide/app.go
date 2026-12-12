// Package ide implements the single-window terminal workspace.
package ide

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
)

// The event loop is the sole owner of app and the tcell screen.
type app struct {
	priorView    string
	priorScroll  int
	screen       tcell.Screen
	buf, source  *document
	status, view string
	menu, item   int
	dialogState
	items                           []string
	selected, scroll, messageOffset int
	output                          string
	paused                          *debug.Stop
	job                             *job
	updates                         chan update
	quit                            chan struct{}
	exiting, highlight, pasting     bool
	paste                           strings.Builder
}

func create(screen tcell.Screen, path string) (*app, error) {
	b := newDocument("", project.Starter())
	if path != "" {
		var err error
		b, err = openFile(path)
		if err != nil {
			return nil, err
		}
	}
	return &app{
		screen:    screen,
		buf:       b,
		menu:      -1,
		highlight: true,
		updates:   make(chan update, 32),
		quit:      make(chan struct{}),
	}, nil
}

func (a *app) active() *document {
	if a.source != nil {
		return a.source
	}
	return a.buf
}

// Run initializes the terminal, processes events and restores the screen on exit.
func Run(ctx context.Context, s tcell.Screen, path string) error {
	a, err := create(s, path)
	if err != nil {
		return err
	}
	if err = s.Init(); err != nil {
		return err
	}
	defer s.Fini()
	s.EnablePaste()
	events := make(chan tcell.Event, 32)
	go s.ChannelEvents(events, a.quit)
	defer a.shutdown()
	for !a.exiting {
		if !a.pasting {
			a.draw()
		}
		select {
		case <-ctx.Done():
			return nil
		case u := <-a.updates:
			a.update(u)
		case ev, ok := <-events:
			if !ok {
				return nil
			}
			switch e := ev.(type) {
			case *tcell.EventError:
				return e
			case *tcell.EventResize:
				s.Sync()
			case *tcell.EventPaste:
				a.pasting = e.Start()
				if e.End() {
					if a.prompt != "" && a.prompt != "discard" {
						a.typeInput(a.paste.String())
					} else if a.editable() {
						a.buf.Insert(a.paste.String())
					}
					a.paste.Reset()
				}
			case *tcell.EventKey:
				a.key(e)
			}
		}
	}
	return nil
}

func (a *app) editable() bool { return a.prompt == "" && a.view == "" && a.menu < 0 && a.job == nil }

func (a *app) save() bool {
	if a.buf.path == "" {
		a.prompt = "save"
		return false
	}
	if err := a.buf.save(); err != nil {
		a.messages(err.Error())
		return false
	}
	a.status = "Saved " + filepath.Base(a.buf.path)
	return true
}

func (a *app) title() string {
	b := a.active()
	name := filepath.Base(b.path)
	if b.path == "" {
		name = "NONAME.GO"
	}
	if b.dirty() {
		name += " *"
	}
	if a.source != nil {
		name += " [read only]"
	}
	return fmt.Sprintf(" %s ", name)
}

// shutdown joins the worker before the terminal is restored.
func (a *app) shutdown() {
	close(a.quit)
	if a.job != nil {
		a.job.cancel()
		<-a.job.finished
	}
}

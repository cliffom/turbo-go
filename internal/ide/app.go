// Package ide implements the terminal workspace.
package ide

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
)

// The event loop is the sole owner of app and the tcell screen.
type app struct {
	priorView   string
	priorScroll int
	screen      tcell.Screen
	palette     palette
	workspace
	target           project.Target
	targetHint       string
	targetOrigin     string
	discovery        <-chan discovery
	cancelDiscovery  context.CancelFunc
	batch            *batch
	source           *document
	navigation       <-chan navigation
	cancelNavigation context.CancelFunc
	status, view     string
	menu, item       int
	dialogState
	recent                          project.History
	scans                           sync.WaitGroup
	results                         <-chan listing
	cancelScan                      context.CancelFunc
	items                           []string
	messageDir                      string
	selected, scroll, messageOffset int
	output                          string
	paused                          *debug.Stop
	job                             *job
	updates                         chan update
	quit                            chan struct{}
	exiting, highlight, pasting     bool
	paste                           strings.Builder
}

func create(screen tcell.Screen) *app {
	a := &app{
		screen:    screen,
		palette:   classicPalette(),
		menu:      -1,
		highlight: true,
		updates:   make(chan update, 32),
		quit:      make(chan struct{}),
	}
	a.reset()
	return a
}

func (a *app) active() *document {
	if a.source != nil {
		return a.source
	}
	return a.current()
}

// Run initializes the terminal, processes events and restores the screen on exit.
func Run(ctx context.Context, s tcell.Screen, path string) error {
	a := create(s)
	history, historyErr := project.LoadHistory()
	a.recent = slices.Clone(history)
	if path != "" {
		if err := a.open(path); err != nil {
			return err
		}
	}
	if err := s.Init(); err != nil {
		a.shutdown()
		return err
	}
	if historyErr != nil {
		a.status = "Recent history unavailable this session"
	} else {
		defer func() {
			if !slices.Equal(history, a.recent) {
				if err := a.recent.Save(history); err != nil {
					fmt.Fprintln(os.Stderr, "tgo: saving recent history:", err)
				}
			}
		}()
	}
	defer s.Fini()
	defer a.shutdown()
	if s.Colors() <= 16 {
		a.palette = limitedPalette()
	}
	s.EnablePaste()
	events := make(chan tcell.Event, 32)
	go s.ChannelEvents(events, a.quit)
	for !a.exiting {
		if !a.pasting {
			a.draw()
		}
		select {
		case <-ctx.Done():
			return nil
		case u := <-a.updates:
			a.update(u)
		case result := <-a.navigation:
			a.showLocation(result)
		case result := <-a.discovery:
			a.discovered(result)
		case result := <-a.results:
			a.applyListing(result)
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
					if a.prompt != "" && a.prompt != "discard" && a.prompt != "recent" && a.prompt != "target" {
						a.typeInput(a.paste.String())
						a.inputChanged()
					} else if a.editable() {
						a.current().Insert(a.paste.String())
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

func (a *app) sourceFocused() bool { return a.prompt == "" && a.view == "" && a.menu < 0 }

func (a *app) editable() bool { return a.sourceFocused() && a.job == nil && a.draft == nil }

func (a *app) title(b *document) string {
	name := a.windowName(b)
	if len(a.windows) > 1 && a.source == nil {
		name = fmt.Sprintf("%d/%d  %s", slices.Index(a.windows, b)+1, len(a.windows), name)
	}
	if a.source != nil {
		name += " [read only]"
	}
	return fmt.Sprintf(" %s ", name)
}

// shutdown joins the worker before the terminal is restored.
func (a *app) shutdown() {
	close(a.quit)
	a.stopNavigation()
	a.stopScan()
	a.stopDiscovery()
	a.scans.Wait()
	if a.job != nil {
		a.job.cancel()
		<-a.job.finished
	}
}

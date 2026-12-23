package ide

import (
	"context"
	"time"

	"github.com/cliffom/turbo-go/internal/project"
)

const preferenceWriteTimeout = 2 * time.Second

type preferenceResult struct {
	values project.Preferences
	err    error
}

// Keep one immutable write in flight and coalesce later changes by option.
type preferenceStore struct {
	enabled bool
	loading <-chan preferenceResult
	writing <-chan error
	pending project.Preferences
}

func (a *app) applyPreferences(result preferenceResult) {
	p := &a.preferences
	p.loading = nil
	// Scratch accepts commands before the startup worker has returned.
	if p.pending.TabWidth == 0 {
		a.tabWidth = result.values.TabWidth
	}
	if p.pending.LineNumbers == nil {
		a.lineNumbers = *result.values.LineNumbers
	}
	if p.pending.SyntaxColors == nil {
		a.highlight = *result.values.SyntaxColors
		if !a.highlight {
			a.parsing.stop()
		}
	}
	if p.pending.AutoIdentifiers == nil {
		a.autoIdentifiers = *result.values.AutoIdentifiers
		if !a.autoIdentifiers {
			a.identifiers.stop()
		}
	}
	if result.err != nil && a.status == "" {
		a.status = "Options unavailable • using defaults"
	}
	a.writePreferences()
}

// Reuse pending switches during bursts. Dispatch takes ownership of all
// three pointers and clears the pending set before the next command.
func pendingSwitch(slot *bool, value bool) *bool {
	if slot == nil {
		return new(value)
	}
	*slot = value
	return slot
}

func (a *app) rememberOption(id commandID) {
	p := &a.preferences
	if !p.enabled {
		return
	}
	switch id {
	case cmdTabWidth:
		p.pending.TabWidth = a.tabWidth
	case cmdNumbers:
		p.pending.LineNumbers = pendingSwitch(p.pending.LineNumbers, a.lineNumbers)
	case cmdColors:
		p.pending.SyntaxColors = pendingSwitch(p.pending.SyntaxColors, a.highlight)
	case cmdAutoIdentifiers:
		p.pending.AutoIdentifiers = pendingSwitch(p.pending.AutoIdentifiers, a.autoIdentifiers)
	}
	a.writePreferences()
}

func (a *app) writePreferences() {
	p := &a.preferences
	if p.loading != nil || p.writing != nil || p.pending == (project.Preferences{}) {
		return
	}
	values := p.pending
	done := make(chan error, 1)
	p.pending, p.writing = project.Preferences{}, done
	a.scans.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), preferenceWriteTimeout)
		defer cancel()
		done <- values.Save(ctx)
	})
}

func (a *app) preferencesWritten(err error) {
	a.preferences.writing = nil
	if err != nil {
		a.status = "Could not save Options • changes kept this session"
	}
	a.writePreferences()
}

func (a *app) flushPreferences() {
	if a.preferences.loading != nil {
		a.applyPreferences(<-a.preferences.loading)
	}
	for a.preferences.writing != nil {
		a.preferencesWritten(<-a.preferences.writing)
	}
}

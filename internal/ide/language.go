package ide

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

// language belongs to the event loop. The worker sees only immutable snapshots.
type language struct {
	exe               string
	cancel            context.CancelFunc
	done              <-chan struct{}
	inbox             chan lsp.State
	events            <-chan lsp.Event
	sent              lsp.State
	serial            int
	failed, restarted bool
	refresh           bool
	status            string
	query             lsp.Request
	version           int // Document revision for the pending query or its popup.
	automatic         bool
	popup             popup
	preview           *document
	back, forward     []visit
	problem, offset   int
}

func (a *app) startLanguage(exe string) {
	l := &a.lang
	previous := l.done
	if l.cancel != nil {
		l.cancel()
	}
	for _, d := range a.windows {
		d.problems = nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	inbox := make(chan lsp.State, 1)
	events := make(chan lsp.Event, 16)
	done := make(chan struct{})
	*l = language{exe: exe, cancel: cancel, inbox: inbox, events: events, done: done,
		serial: l.serial, preview: l.preview, back: l.back, forward: l.forward}
	a.scans.Go(func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		lsp.Run(ctx, exe, inbox, events)
	})
}

func (l *language) snapshotFile(d *document) lsp.File {
	text := d.Text()
	if d.snapshot.Version == 0 || d.snapshot.Path != d.path || d.snapshot.Text != text {
		l.serial++
		d.snapshot = lsp.File{Path: d.path, Version: l.serial, Text: text, Preview: d == l.preview}
		d.problems = nil
	}
	d.snapshot.Saved = d.path != "" && !d.dirty()
	return d.snapshot
}

// A saved manifest can change both the workspace roots and the dependency
// graph. Coalesce batch saves before reopening the latest Go buffers.
func (l *language) diskChanged(path string) {
	switch filepath.Base(path) {
	case "go.mod", "go.work":
		l.refresh = true
	}
}

func (a *app) syncLanguage() {
	l := &a.lang
	if l.inbox == nil || l.failed || a.loading || a.switching {
		return
	}
	if l.refresh {
		a.startLanguage(l.exe)
	}
	var state lsp.State
	collect := func(d *document) {
		if d.path != "" && filepath.Ext(d.path) != ".go" {
			d.snapshot = lsp.File{}
			d.problems = nil
			return
		}
		state.Files = append(state.Files, l.snapshotFile(d))
	}
	for _, d := range a.windows {
		collect(d)
	}
	if l.preview != nil {
		collect(l.preview)
	}
	// A change elsewhere in the file can leave the cursor in exactly the
	// same place while invalidating the ranges returned by gopls.
	if l.version != 0 && l.version != a.active().snapshot.Version {
		a.dismissLanguage()
	}
	state.Query = l.query
	if state.Query == l.sent.Query && slices.Equal(state.Files, l.sent.Files) {
		return
	}
	// Do not retain closed documents and their undo histories.
	closed := func(v visit) bool { return v.doc != nil && !slices.Contains(a.windows, v.doc) }
	l.back = slices.DeleteFunc(l.back, closed)
	l.forward = slices.DeleteFunc(l.forward, closed)
	l.sent = state
	// The UI is the only producer. Replace any queued snapshot instead of
	// waiting for a busy language server to consume it.
	select {
	case <-l.inbox:
	default:
	}
	l.inbox <- state
}

func (a *app) dismissLanguage() {
	a.lang.query = lsp.Request{}
	a.lang.version = 0
	a.lang.popup = popup{}
}

func (a *app) askLanguage(method string, automatic bool) {
	d, l := a.active(), &a.lang
	if l.failed || l.inbox == nil || a.job != nil || d.path != "" && filepath.Ext(d.path) != ".go" {
		if !automatic {
			a.status = "Go language tools unavailable"
		}
		return
	}
	a.dismissLanguage()
	l.version = l.snapshotFile(d).Version
	l.serial++
	l.query = lsp.Request{ID: l.serial, Method: method, Path: d.path, Position: lsp.At(d.Row(), d.Col(), d.Line(d.Row()))}
	l.automatic = automatic
	a.status = ""
}

func (a *app) languageEvent(e lsp.Event) {
	l := &a.lang
	switch {
	case e.Ready:
		l.restarted = l.status != ""
		l.status = ""
	case e.Status != "":
		l.failed, l.status, l.restarted = e.Failed, e.Status, false
		a.dismissLanguage()
		for _, d := range a.windows {
			d.problems = nil
		}
	case e.Version != 0:
		if d := a.exactPath(e.Path); d != nil && d.snapshot.Version == e.Version && d.snapshot.Text == d.Text() {
			d.problems = e.Problems
		}
	case e.ID != 0 && e.ID == l.query.ID:
		q := l.query
		l.query = lsp.Request{}
		d := a.active()
		if !a.sourceFocused() || a.job != nil || a.pasting || d.path != q.Path || d.snapshot.Version != l.version || d.snapshot.Text != d.Text() || q.Position != lsp.At(d.Row(), d.Col(), d.Line(d.Row())) {
			return
		}
		switch {
		case e.Err != nil:
			if !l.automatic {
				a.status = "gopls: " + e.Err.Error()
			}
		case len(e.Suggestions) > 0:
			l.popup = popup{items: e.Suggestions}
		case e.Documentation != "":
			l.popup = popup{doc: e.Documentation}
		case e.Definition != nil:
			a.definition(e)
		case !l.automatic:
			a.status = "No " + q.Method + " available"
		}
	}
}

func bufferPosition(d *document, p lsp.Position) (editor.Position, bool) {
	if p.Line < 0 || p.Line >= d.Len() {
		return editor.Position{}, false
	}
	col, ok := p.Column(d.Line(p.Line))
	return editor.Position{Row: p.Line, Col: col}, ok
}

func (a *app) acceptSuggestion() {
	p, version := a.lang.popup, a.lang.version
	a.dismissLanguage()
	if !a.editable() || len(p.items) == 0 {
		return
	}
	d := a.current()
	item := p.items[p.index]
	var edits []editor.Edit
	if version != d.snapshot.Version || d.snapshot.Text != d.Text() {
		a.status = "Completion expired"
		return
	}
	for _, e := range append([]lsp.Edit{*item.TextEdit}, item.AdditionalTextEdits...) {
		start, ok := bufferPosition(d, e.Range.Start)
		end, valid := bufferPosition(d, e.Range.End)
		if !ok || !valid {
			a.status = "Invalid completion"
			return
		}
		edits = append(edits, editor.Edit{Start: start, End: end, Text: strings.ReplaceAll(e.NewText, "\r\n", "\n")})
	}
	if !d.Apply(edits[0], edits[1:]) {
		a.status = "Invalid completion"
	}
}

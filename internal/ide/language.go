package ide

import (
	"cmp"
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

// language belongs to the event loop. The worker sees only immutable snapshots.
type language struct {
	exe             string
	cancel          context.CancelFunc
	done            <-chan struct{}
	inbox           chan lsp.State
	events          <-chan lsp.Event
	firstSync       bool
	sent            lsp.State
	serial          int
	restarted       bool
	offline         bool
	refresh         bool
	status          string
	query           lsp.Request
	version         int // Document revision for the pending query or its popup.
	automatic       bool
	popup           popup
	preview         *document
	back, forward   []visit
	problem, offset int
	selectedProblem problem
	uniqueProblem   bool
	problemLimit    int // Last wrapped line that can start the selected problem.
}

func (a *app) startLanguage(exe string) {
	a.identifiers.stop()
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
	*l = language{exe: exe, cancel: cancel, inbox: inbox, events: events, done: done, firstSync: true,
		serial: l.serial, preview: l.preview, back: l.back, forward: l.forward}
	a.scans.Go(func() {
		defer close(done)
		if previous != nil {
			<-previous
		}
		lsp.Run(ctx, exe, inbox, events)
	})
}

// On-disk paths are absolute. Drafts use distinct editor names so each
// one gets its own temporary module, diagnostics and navigation targets.
func (d *document) languagePath() string { return cmp.Or(d.path, d.draftName) }

func (w *workspace) languageDocument(path string) *document {
	for _, d := range w.windows {
		if d.languagePath() == path {
			return d
		}
	}
	return nil
}

func (l *language) snapshotFile(d *document) lsp.File {
	text := d.Text()
	if d.snapshot.Version == 0 || d.snapshot.Path != d.languagePath() || d.snapshot.Text != text {
		l.serial++
		d.snapshot = lsp.File{Path: d.languagePath(), Version: l.serial, Text: text, Preview: d == l.preview}
		d.problems = nil
	}
	d.snapshot.Saved = d.path != "" && !d.dirty()
	return d.snapshot
}

// A saved manifest can change both the workspace roots and the dependency
// graph. Coalesce batch saves before reopening the latest Go buffers.
func (l *language) diskChanged(path string) {
	switch strings.ToLower(filepath.Base(path)) {
	case "go.mod", "go.work":
		l.refresh = true
	}
}

func goSource(d *document) bool {
	return d.path == "" || strings.EqualFold(filepath.Ext(d.path), ".go")
}

// Before the first snapshot only a manual restart sets a server status.
// Live Problems also requests analysis without issuing an LSP query.
func (a *app) needsLanguage() bool {
	l := &a.lang
	if l.status != "" || a.view == viewProblems || l.query.ID != 0 || l.preview != nil {
		return true
	}
	return slices.ContainsFunc(a.windows, func(d *document) bool {
		return goSource(d) && (d.path != "" || d.Text() != "")
	})
}

func (a *app) syncLanguage() {
	a.checkBrowse()
	l := &a.lang
	if l.inbox == nil || a.loading || a.switching {
		return
	}
	// The worker waits for its first snapshot before running go env, starting
	// gopls or creating draft modules. Keep the inbox ready for commands.
	if l.firstSync {
		if !a.needsLanguage() {
			return
		}
		// A new server sees the latest manifests on its first read.
		l.refresh = false
	} else if l.refresh {
		a.startLanguage(l.exe)
	}
	var state lsp.State
	collect := func(d *document) {
		if !goSource(d) {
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
		if l.query.Method == lsp.OrganizeImports {
			a.status = "Import request expired"
		}
		a.dismissLanguage()
	}
	if a.identifiers.doc != nil && !a.identifierCurrent() {
		a.dismissLanguage()
	}
	state.Query = l.query
	if !l.firstSync && state.Query == l.sent.Query && slices.Equal(state.Files, l.sent.Files) {
		return
	}
	l.firstSync = false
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
	a.identifiers.stop()
	if a.browse != nil && a.lang.query.ID != 0 {
		a.problem = "Lookup interrupted • Esc to close"
	}
	a.lang.query = lsp.Request{}
	a.lang.version = 0
	a.lang.popup = popup{}
}

var languageMethods = map[commandID]lsp.Method{
	cmdHover:            lsp.Hover,
	cmdCompletion:       lsp.Completion,
	cmdDefinition:       lsp.Definition,
	cmdOrganizeImports:  lsp.OrganizeImports,
	cmdPackageSymbols:   lsp.PackageSymbols,
	cmdWorkspaceSymbols: lsp.WorkspaceSymbols,
	cmdReferences:       lsp.References,
}

func (a *app) askLanguage(method lsp.Method, automatic bool) {
	d, l := a.active(), &a.lang
	if l.inbox == nil || a.job != nil || !goSource(d) {
		if !automatic {
			a.status = "Go language tools unavailable"
		}
		return
	}
	a.dismissLanguage()
	a.beginLanguage(method, automatic)
}

func (a *app) beginLanguage(method lsp.Method, automatic bool) {
	d, l := a.active(), &a.lang
	l.version = l.snapshotFile(d).Version
	l.serial++
	l.query = lsp.Request{ID: l.serial, Method: method, Path: d.languagePath(), Position: lsp.At(d.Row(), d.Col(), d.Line(d.Row()))}
	l.automatic = automatic
	a.status = ""
}

func (a *app) languageEvent(e lsp.Event) {
	l := &a.lang
	switch {
	case e.Ready:
		l.restarted = l.status != ""
		l.offline = false
		l.status = ""
	case e.Status != "":
		l.status, l.restarted, l.offline = e.Status, false, e.Failed
		if e.Failed {
			// The worker has exhausted its retries. A manual restart creates
			// a new inbox and sends fresh snapshots of the remaining windows.
			l.inbox, l.sent = nil, lsp.State{}
		}
		a.dismissLanguage()
		for _, d := range a.windows {
			d.problems = nil
		}
	case e.Version != 0:
		if d := a.languageDocument(e.Path); d != nil && d.snapshot.Version == e.Version && d.snapshot.Text == d.Text() {
			// An empty unnamed buffer is ready for typing. Keep parser errors
			// from obscuring the startup hints until there is source to check.
			if d.path == "" && d.snapshot.Text == "" {
				e.Problems = nil
			}
			d.problems = e.Problems
			if l.popup.details && d == a.active() && l.popup.doc != d.problemDetails() {
				a.dismissLanguage()
			}
		}
	case e.ID != 0 && e.ID == l.query.ID:
		q := l.query
		l.query = lsp.Request{}
		if a.browse != nil {
			l.version = 0
			a.browseReply(q, e)
			return
		}
		refreshing := l.popup.message != ""
		l.popup.message = ""
		d := a.active()
		if !a.sourceFocused() || a.job != nil || a.pasting || d.languagePath() != q.Path || d.snapshot.Version != l.version || d.snapshot.Text != d.Text() || q.Position != lsp.At(d.Row(), d.Col(), d.Line(d.Row())) {
			if q.Method == lsp.OrganizeImports && a.editable() {
				a.status = "Import request expired"
			}
			return
		}
		switch {
		case q.Target.Label != "":
			a.docReply(q, e)
		case e.Err != nil:
			if !l.automatic {
				a.status = "gopls: " + e.Err.Error()
			}
		case q.Method == lsp.OrganizeImports:
			if a.editable() {
				a.applyImports(d, e.ImportEdits)
			}
		case a.identifiers.doc != nil:
			if a.identifierCurrent() {
				l.popup = popup{items: identifierSuggestions(e.Suggestions, a.identifiers.name)}
			}
		case len(e.Suggestions) > 0:
			l.popup = popup{items: e.Suggestions}
		case refreshing:
			l.popup.message = "No matches"
		case e.Documentation != "":
			l.popup = popup{docPage: newDocPage(e.Documentation, false)}
		case e.Definition != nil:
			a.definition(e)
		case !l.automatic:
			a.status = "No " + string(q.Method) + " available"
		}
	}
}

// Every step gets a fresh request ID and goes through the same origin,
// version and cancellation checks as the original hover.
func (a *app) docReply(q lsp.Request, e lsp.Event) {
	p := &a.lang.popup
	link := q.Target
	if e.Err != nil {
		p.notice = "Link unavailable"
		return
	}
	switch {
	case q.Method == lsp.TypeDefinition && e.Receiver != "":
		link.Path = e.Path
		link.Owner = e.Receiver + "." + link.Owner
		a.requestDoc(lsp.Resolve, link)
	case q.Method == lsp.Resolve && e.ImportPath != "":
		link.ImportPath = e.ImportPath
		a.requestDoc(lsp.Resolve, link)
	case q.Method == lsp.Resolve && e.Definition != nil:
		link.Path, link.Position = e.Path, *e.Definition
		a.requestDoc(lsp.Hover, link)
	case q.Method == lsp.Hover && link.Owner != "":
		_, links := lsp.Documentation(e.Documentation, false)
		for _, target := range links {
			if target.Label == link.Label {
				a.requestDoc(lsp.Hover, target)
				return
			}
		}
		p.notice = "Link unavailable"
	case e.Documentation != "":
		p.history = append(p.history, p.docPage)
		if len(p.history) > 32 {
			// Keep the original completion or symbol page when cycling through links.
			p.history = slices.Delete(p.history, 1, 2)
		}
		p.docPage = newDocPage(e.Documentation, false)
	default:
		p.notice = "Link unavailable"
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
	if version != d.snapshot.Version || d.snapshot.Text != d.Text() {
		a.status = "Completion expired"
		return
	}
	edits := bufferEdits(d, append([]lsp.Edit{*item.TextEdit}, item.AdditionalTextEdits...))
	if len(edits) > 0 {
		call := item.Callable()
		if call && item.FieldOrVariable() {
			call = !d.WantsFunctionValue(edits[0], item.Kind == lsp.CompletionField, item.Signature())
		}
		if d.ApplyCompletion(edits[0], edits[1:], call) {
			return
		}
	}
	a.status = "Invalid completion"
}

func (a *app) applyImports(d *document, changes []lsp.Edit) {
	before := d.Text()
	edits := bufferEdits(d, changes)
	switch {
	case len(edits) != len(changes) || !d.ApplyEdits(edits):
		a.status = "Invalid import edits"
	case d.Text() == before:
		a.status = "Imports unchanged"
	default:
		a.status = "Imports organized"
	}
}

func bufferEdits(d *document, changes []lsp.Edit) []editor.Edit {
	var edits []editor.Edit
	for _, e := range changes {
		start, ok := bufferPosition(d, e.Range.Start)
		end, valid := bufferPosition(d, e.Range.End)
		if !ok || !valid {
			return nil
		}
		edits = append(edits, editor.Edit{Start: start, End: end, Text: strings.ReplaceAll(e.NewText, "\r\n", "\n")})
	}
	return edits
}

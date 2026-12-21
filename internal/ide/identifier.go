package ide

import (
	"context"
	"go/token"
	"time"
	"unicode/utf8"
	"weak"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

const (
	identifierMinimum = 3
	identifierDelay   = 150 * time.Millisecond
)

type identifierStart struct {
	doc weak.Pointer[document]
	pos editor.Position
}

type identifierCompletion struct {
	doc              *document
	version          uint64
	cursor           editor.Position
	start, dismissed identifierStart
	name             string
	timer            *time.Timer
	checked          <-chan bool
	cancel           context.CancelFunc
	waiting          bool
	shown            time.Time
}

func (i *identifierCompletion) wakeup() <-chan time.Time {
	if i.timer == nil {
		return nil
	}
	return i.timer.C
}

func (i *identifierCompletion) stop() {
	if i.timer != nil {
		i.timer.Stop()
	}
	if i.cancel != nil {
		i.cancel()
	}
	// Keep draining the previous parse so at most one can be in flight.
	*i = identifierCompletion{checked: i.checked, dismissed: i.dismissed}
}

func (a *app) scheduleIdentifier() {
	i := &a.identifiers
	if !goSource(a.current()) {
		return
	}
	d := a.current()
	name := d.IdentifierPrefix()
	length := utf8.RuneCountInString(name)
	start := identifierStart{weak.Make(d), editor.Position{Row: d.Row(), Col: d.Col() - length}}
	if name != "" && start == i.dismissed {
		return
	}
	i.dismissed = identifierStart{}
	if length < identifierMinimum {
		return
	}
	i.doc, i.version, i.cursor, i.name, i.start = d, d.Version(), d.Anchor(), name, start
	i.timer = time.NewTimer(identifierDelay)
}

func (a *app) identifierCurrent() bool {
	i := &a.identifiers
	d := i.doc
	w, h := a.screen.Size()
	// Ctrl+P temporarily lends the menu focus until ? opens documentation.
	focused := a.editable() || a.menu >= 0 && a.menuOrigin && a.lang.popup.visible()
	return d != nil && a.autoIdentifiers && focused && !a.pasting && a.lang.inbox != nil &&
		w >= 40 && h >= 14 && d == a.active() && i.version == d.Version() && goSource(d) && !d.Selected() && i.cursor == d.Anchor()
}

// Check the immutable snapshot only after typing settles. ParseFile cannot
// be interrupted, so coalesce further checks behind the running parse.
func (a *app) checkIdentifier() {
	i := &a.identifiers
	i.timer = nil
	if !a.identifierCurrent() {
		i.stop()
		return
	}
	if i.checked != nil {
		i.waiting = true
		return
	}
	offset, ok := i.doc.IdentifierOffset(i.name)
	if !ok {
		i.stop()
		return
	}
	src := i.doc.Text()
	checked := make(chan bool, 1)
	ctx, cancel := context.WithCancel(context.Background())
	i.checked, i.cancel = checked, cancel
	a.scans.Go(func() { checked <- editor.DeclarationName(ctx, src, offset) })
}

func (a *app) finishIdentifier(declaration bool) {
	i := &a.identifiers
	i.checked = nil
	if i.waiting {
		i.waiting = false
		a.checkIdentifier()
		return
	}
	if i.cancel == nil {
		return
	}
	i.cancel()
	i.cancel = nil
	if declaration || !a.identifierCurrent() {
		i.stop()
		return
	}
	a.beginLanguage(lsp.Completion, true)
}

func identifierSuggestions(items []lsp.Suggestion, name string) []lsp.Suggestion {
	var result []lsp.Suggestion
	for _, s := range items {
		if s.TextEdit != nil && len(s.AdditionalTextEdits) == 0 && s.Label != name && s.TextEdit.NewText != name && token.IsIdentifier(s.TextEdit.NewText) {
			result = append(result, s)
		}
	}
	return result
}

package ide

import (
	"context"
	"go/token"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

const (
	identifierMinimum = 3
	identifierDelay   = 150 * time.Millisecond
)

// Follow edits within a dismissed name even if it temporarily spells a
// keyword. A different edit (including deletion of the word) expires it.
type identifierDismissal struct {
	version         uint64
	row, start, end int
}

func (a *app) editIdentifier(k *tcell.EventKey) {
	d := a.current()
	region := &d.dismissed
	col := d.Col()
	inside := region.end > region.start && region.version == d.Version() && !d.Selected() &&
		d.Row() == region.row && col >= region.start && col <= region.end
	a.editorKey(k)
	if inside && d.Col() >= region.start {
		region.end += d.Col() - col
		region.version = d.Version()
		return
	}
	i := &a.identifiers
	name := d.IdentifierPrefix()
	if utf8.RuneCountInString(name) < identifierMinimum {
		return
	}
	i.doc, i.version, i.cursor, i.name = d, d.Version(), d.Anchor(), name
	if i.timer == nil {
		i.timer = time.NewTimer(identifierDelay)
	} else {
		i.timer.Reset(identifierDelay)
	}
	i.due = i.timer.C
}

type identifierCompletion struct {
	doc     *document
	version uint64
	cursor  editor.Position
	name    string
	timer   *time.Timer
	due     <-chan time.Time
	checked <-chan bool
	cancel  context.CancelFunc
	waiting bool
	shown   time.Time
}

func (i *identifierCompletion) stop() {
	if i.due != nil {
		i.timer.Stop()
	}
	if i.cancel != nil {
		i.cancel()
	}
	// Keep draining the previous parse so at most one can be in flight.
	*i = identifierCompletion{checked: i.checked, timer: i.timer}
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
	i.due = nil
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

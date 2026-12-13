package ide

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/cliffom/turbo-go/internal/editor"
)

// A terminal paste can straddle a debugger pause or a job finishing. Never
// redirect its tail to the source window that happens to be focused later.
type pasteDestination struct {
	doc          *document
	job          *job
	view, prompt string
	row, col     int
	anchor       editor.Position
	input        bool
}

func (a *app) destination() pasteDestination {
	d := a.current()
	return pasteDestination{d, a.job, a.view, a.prompt, d.Row(), d.Col(), d.Anchor(), a.acceptingInput()}
}

type clipboard struct {
	access   func(context.Context, *string) (string, error)
	text     string
	internal bool
	writing  <-chan error
	pending  bool
	reading  <-chan clipResult
	cancel   context.CancelFunc
	dest     pasteDestination
}
type clipResult struct {
	text string
	err  error
}

func (a *app) cancelRead() {
	if a.clip.cancel != nil {
		a.clip.cancel()
		a.clip.cancel = nil
	}
	a.clip.reading = nil
	a.clip.dest = pasteDestination{}
}

func (a *app) copySelection(cut bool) {
	c := &a.clip
	a.cancelRead()
	c.text = a.current().Selection()
	c.internal = true
	if cut {
		a.current().Erase(false)
	}
	a.status = "Copied"
	// Serialize writes, coalescing rapid copies to the most recent selection.
	if c.writing != nil {
		c.pending = true
		return
	}
	a.writeClipboard()
}

func (a *app) writeClipboard() {
	c := &a.clip
	done := make(chan error, 1)
	c.writing = done
	text, access := c.text, c.access
	a.scans.Go(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_, err := access(ctx, &text)
		done <- err
	})
}

func (a *app) copied(err error) {
	c := &a.clip
	c.writing = nil
	if c.pending {
		c.pending = false
		a.writeClipboard()
		return
	}
	c.internal = err != nil
	if err != nil && a.job == nil {
		a.status = "Clipboard unavailable • internal copy"
	}
}

func (a *app) pasteClipboard() {
	a.cancelRead()
	c := &a.clip
	if c.internal {
		a.insertPaste(c.text)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	done := make(chan clipResult, 1)
	c.cancel, c.reading, c.dest = cancel, done, a.destination()
	access := c.access
	a.scans.Go(func() {
		defer cancel()
		text, err := access(ctx, nil)
		done <- clipResult{text, err}
	})
}

func (a *app) pasted(result clipResult) {
	dest := a.clip.dest
	a.cancelRead()
	if a.destination() != dest || a.menu >= 0 || a.pasting || a.switching {
		return
	}
	if result.err != nil {
		a.status = "Clipboard unavailable"
		if a.clip.text != "" {
			a.insertPaste(a.clip.text)
			a.status = "Pasted internal copy"
		}
		return
	}
	if result.text == "" || !utf8.ValidString(result.text) || strings.ContainsRune(result.text, 0) {
		a.status = "No clipboard text"
		return
	}
	a.insertPaste(strings.ReplaceAll(result.text, "\r\n", "\n"))
}

func (a *app) insertPaste(text string) {
	if a.acceptingInput() {
		a.job.line.typeInput(text)
	} else if a.editable() {
		a.current().Insert(text)
	}
}

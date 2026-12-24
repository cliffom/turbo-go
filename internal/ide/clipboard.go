package ide

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

// A terminal paste can straddle a debugger pause or a job finishing. Never
// redirect its tail to the source window that happens to be focused later.
type pasteDestination struct {
	lookup          *commandLookup
	owner           inputOwner
	prompt          promptID
	row, col        int
	anchor          editor.Position
	input           bool
	copyingGraphics bool
}

func (a *app) destination() pasteDestination {
	dest := pasteDestination{owner: a.inputOwner(), prompt: a.prompt, input: a.acceptingInput()}
	dest.copyingGraphics = a.copyingGraphics()
	// A borrowed source can finish loading mid-paste. Only the same
	// expression field, paused frame, job and workspace may receive it.
	if a.prompt == promptEvaluate || a.prompt == promptWatch {
		dest.owner.doc = nil
	}
	if a.topic != nil {
		dest.lookup = a.topic.lookup
	}
	if d := dest.owner.doc; d != nil {
		dest.row, dest.col, dest.anchor = d.Row(), d.Col(), d.Anchor()
	}
	return dest
}

type clipboard struct {
	access   func(context.Context, *string) (string, error)
	text     string
	internal bool
	writing  <-chan error
	pending  bool
	reading  <-chan clipResult
	follow   []*tcell.EventKey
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
	a.clip.follow = nil
	a.clip.dest = pasteDestination{}
}

// Preserve edit and submission order while the clipboard is being read.
// Stop, focus changes and other commands remain available immediately.
func (a *app) queueAfterPaste(k *tcell.EventKey) bool {
	switch k.Key() {
	case tcell.KeyRune:
		// A modified rune can open the window selector. Its next digit
		// belongs to the dialog even if the clipboard read fails.
		return k.Modifiers()&tcell.ModAlt == 0 && a.shortcut(k) != cmdWindowSelector
	case tcell.KeyEnter, tcell.KeyCtrlV, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyDelete, tcell.KeyTab, tcell.KeyBacktab:
		return true
	case tcell.KeyCtrlD, tcell.KeyCtrlU, tcell.KeyHome, tcell.KeyEnd, tcell.KeyLeft, tcell.KeyRight:
		return a.acceptingInput()
	}
	return false
}

// Apply edits before the interrupting key or mouse event changes focus.
func (a *app) interruptPaste() {
	follow, dest := a.clip.follow, a.clip.dest
	a.cancelRead()
	if len(follow) > 0 && dest == a.destination() {
		a.replayEdits(follow)
	}
}

// Bypass command dispatch after a canceled or failed paste. Enter edits
// source. On the User Screen keep only typing, since keys after a skipped
// Enter (such as Ctrl+U) could otherwise erase the unsent line.
func (a *app) replayEdits(keys []*tcell.EventKey) {
	for _, k := range keys {
		if a.editable() {
			a.editorKey(k)
		} else if a.acceptingInput() && k.Key() == tcell.KeyRune && k.Modifiers()&tcell.ModCtrl == 0 {
			a.job.line.edit(k)
		}
	}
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
	dest, follow := a.clip.dest, a.clip.follow
	a.cancelRead()
	if a.destination() != dest || a.menu >= 0 || a.pasting || a.switching {
		return
	}
	status := "No clipboard text"
	resume := false
	if result.err != nil {
		status = "Clipboard unavailable"
		if a.insertPaste(a.clip.text) {
			status = "Pasted internal copy"
			// A stale copy is safe to edit, but never submit it automatically.
			resume = !dest.input
		}
	} else if utf8.ValidString(result.text) && !strings.ContainsRune(result.text, 0) {
		resume = a.insertPaste(strings.ReplaceAll(result.text, "\r\n", "\n"))
	}
	if resume {
		// Another Ctrl+V starts its own read and queues the remaining keys.
		for _, k := range follow {
			a.key(k)
		}
	} else {
		a.replayEdits(follow)
	}
	if !resume || result.err != nil {
		a.status = status
	}
}

// Report whether any text survived the destination's input filtering.
func (a *app) insertPaste(text string) bool {
	if text == "" {
		return false
	}
	if a.acceptingInput() {
		before := a.job.line.caret
		a.job.line.typeInput(text)
		return a.job.line.caret != before
	}
	if a.editable() {
		a.current().Insert(text)
		return true
	}
	return false
}

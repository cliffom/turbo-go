package ide

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
)

// A document pointer is the stable identity of its window, even after Save As.
// Keep opening order for cycling and a separate back-to-front stack for focus.
type workspace struct {
	references *browseResults
	layout
	windows      []*document
	stack        []*document
	bookmarks    [10]bookmarkSlot
	nextBookmark editor.BookmarkID
	nextDraft    int
}

func (w *workspace) current() *document { return w.stack[len(w.stack)-1] }

func (w *workspace) add(d *document) {
	if d.path == "" && w.exactPath("") != nil {
		w.nextDraft++
		d.draftName = fmt.Sprintf("NONAME%d.GO", w.nextDraft+1)
	}
	w.windows = append(w.windows, d)
	w.stack = append(w.stack, d)
}

func (w *workspace) raise(d *document) {
	i := slices.Index(w.stack, d)
	copy(w.stack[i:], w.stack[i+1:])
	w.stack[len(w.stack)-1] = d
}

func (w *workspace) reset() {
	*w = workspace{layout: layout{maximized: true}}
	w.add(newDocument("", ""))
}

func (w *workspace) closeCurrent() {
	d := w.current()
	for digit, slot := range w.bookmarks {
		if slot.doc == d {
			w.clearBookmark(digit)
		}
	}
	delete(w.custom, d)
	i := slices.Index(w.windows, d)
	w.windows = slices.Delete(w.windows, i, i+1)
	w.stack = slices.Delete(w.stack, len(w.stack)-1, len(w.stack))
	if len(w.stack) == 0 {
		w.reset()
	}
}

func (a *app) open(path string) error {
	err := a.workspace.open(path)
	if errors.Is(err, project.ErrNoSource) && a.prompt != promptRecent {
		// Open a workspace root even when all its Go files are nested.
		if manifest := project.Manifest(path); manifest != "" {
			err = a.workspace.open(manifest)
		}
	}
	if err != nil {
		return err
	}
	a.pruneHistory() // Opening a file can replace the untouched scratch buffer.
	a.recent.Remember(a.current().path)
	a.current().openedFrom = path
	a.autoTarget(path)
	return nil
}

func (w *workspace) open(path string) error {
	path, err := project.SourcePath(path)
	if err != nil {
		return err
	}
	if d := w.lookup(path); d != nil {
		w.raise(d)
		return nil
	}
	src, err := project.ReadSource(path)
	if err != nil {
		return err
	}
	w.addOpened(loadedDocument(path, src))
	return nil
}

func (w *workspace) addOpened(doc *document) {
	// Replace only the untouched scratch buffer. Preserve an undone edit's redo history.
	if len(w.windows) == 1 {
		d := w.current()
		if d.path == "" && !d.dirty() && !d.CanUndo() && !d.CanRedo() && len(d.Breakpoints()) == 0 && !w.hasBookmark(d) {
			delete(w.custom, d)
			w.windows = nil
			w.stack = nil
		}
	}
	w.add(doc)
}

// exactPath is safe on the event loop after a worker has matched aliases.
func (w *workspace) exactPath(path string) *document {
	for _, d := range w.windows {
		if d.path == path {
			return d
		}
	}
	return nil
}

func (w *workspace) lookup(path string) *document {
	for _, d := range w.windows {
		if project.SamePath(d.path, path) {
			return d
		}
	}
	return nil
}

// fileDir is shared by the Open dialog, Save As and relative file creation.
// An empty base falls back to the process working directory.
func (a *app) fileDir(d *document) string {
	if d.path != "" {
		return filepath.Dir(d.path)
	}
	return cmp.Or(d.draftDir, a.workspacePath)
}

func (d *document) name() string {
	if d.path == "" {
		return cmp.Or(d.draftName, "NONAME.GO")
	}
	return filepath.Base(d.path)
}

// A batch can pause for confirmation or a scratch filename. Discard choices
// take effect only after every document passes review. Saves are per file.
type batch struct {
	action        commandID
	destination   string
	review        *document
	originalStack []*document
	remaining     []*document
}

// A job keeps its source focused even while Exit reviews other documents.
func (a *app) dialogDocument() *document {
	if d := a.navigationOwner.doc; d != nil {
		return d
	}
	if a.batch != nil {
		return a.batch.review
	}
	return a.current()
}

func (a *app) beginBatch(action commandID, destination string) {
	docs := a.windows
	if action == cmdClose {
		docs = []*document{a.current()}
	}
	a.batch = &batch{action: action, destination: destination, originalStack: slices.Clone(a.stack), remaining: docs}
	a.advanceBatch()
}

func (a *app) cancelBatch() {
	if a.batch != nil {
		a.stack = a.batch.originalStack
		a.batch = nil
	}
	a.dialogState = dialogState{}
}

func (a *app) advanceBatch() {
	b := a.batch
	for len(b.remaining) > 0 {
		d := b.remaining[0]
		b.remaining = b.remaining[1:]
		if !d.dirty() {
			continue
		}
		b.review = d
		if a.job == nil {
			a.raise(d)
		}
		if b.action != cmdSaveAll {
			a.prompt = promptDiscard
			return
		}
		if !a.save(d) {
			return
		}
	}
	a.batch = nil
	a.stack = b.originalStack
	a.view = ""
	switch b.action {
	case cmdSaveAll:
		a.status = "All changes saved"
	case cmdClose:
		last := len(a.windows) == 1
		a.rememberClosed(a.current())
		a.closeCurrent()
		a.pruneHistory()
		if last {
			a.setTarget(project.Target{})
		}
		a.status = ""
	case cmdCloseAll:
		for _, d := range a.stack {
			a.rememberClosed(d)
		}
		a.reset()
		a.pruneHistory()
		a.setTarget(project.Target{})
		a.status = ""
	case cmdOpenWorkspace, cmdCloseWorkspace:
		a.switchWorkspace(b.destination)
	case cmdExit:
		for digit := range a.bookmarks {
			a.clearBookmark(digit)
		}
		a.searchSession = searchSession{}
		a.exiting = true
	}
}

func (a *app) save(d *document) bool {
	if d.path == "" {
		a.prompt = promptSave
		return false
	}
	return a.saveWithEndings(d, d.saved.Endings)
}

func (a *app) saveWithEndings(d *document, endings project.LineEnding) bool {
	changed := d.dirty()
	if err := d.save(endings); err != nil {
		if a.batch == nil && errors.Is(err, project.ErrMixedEndings) {
			a.prompt = promptEndings
			return false
		}
		a.saveFailed(d, err)
		return false
	}
	if changed {
		a.lang.diskChanged(d.path)
	}
	a.status = "Saved " + d.name()
	return true
}

func (a *app) saveFailed(d *document, err error) {
	a.batch = nil
	if a.job == nil {
		a.raise(d)
	}
	a.status = "Save failed • " + d.name()
	a.messages(fmt.Sprintf("Cannot save %s\n%v", a.windowName(d), err))
	a.failedPath = d.path
}

func (a *app) reload() {
	d := a.current()
	a.dialogState = dialogState{}
	saved, err := project.ReadSource(d.path)
	if err != nil {
		a.messages(fmt.Sprintf("Cannot reload %s\n%v", a.windowName(d), err))
		a.failedPath = d.path
		return
	}
	a.view, a.status = "", "Reloaded "+d.name()
	digits, points := a.bookmarkDigits(d), d.BreakpointCount()
	if saved != d.saved {
		a.lang.diskChanged(d.path)
	}
	d.ReplaceText(saved.Text)
	a.replacementStatus("Reloaded", d, digits, points)
	d.acknowledged = project.DiskChange{}
	d.saved = saved
}

// Keep positions only, never a reference to discarded text or undo records.
// Closing the last window resets the desktop but stays in this workspace.
type closedLocation struct {
	path                string
	row, col, top, left int
}

func (a *app) rememberClosed(d *document) {
	if d.path == "" {
		return
	}
	const limit = 20
	if len(a.closed) == limit {
		a.closed = slices.Delete(a.closed, 0, 1)
	}
	a.closed = append(a.closed, closedLocation{d.path, d.Row(), d.Col(), d.top, d.left})
}

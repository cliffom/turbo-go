package ide

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type persistence struct {
	file            project.SessionFile
	previous, local project.History
	historyOK       bool
	workspaceName   string
	unopened        *project.Session // All saved files were unavailable.
	fallback        project.Window   // Automatically opened in their place.
}

type startup struct {
	persistence
	outgoing       persistence
	outgoingRecent project.History
	path           string
	scope          project.WorkspaceScope
	initial        *discovery
	quick          *picker
	state          project.Session
	windows        []project.RestoredWindow
	recent         project.History
	status         string
	err            error
}

func loadStartup(ctx context.Context, path string, clean bool) startup {
	if path == "" {
		return startup{}
	}
	path, err := project.Resolve(path)
	if err != nil {
		return startup{err: err}
	}
	info, err := os.Stat(path)
	if err != nil {
		return startup{err: err}
	}
	r := loadSession(ctx, path, clean)
	if !info.IsDir() {
		r.windows, r.err = r.state.RestoreSources(ctx, path)
		return r
	}
	r.windows, r.err = r.state.RestoreSources(ctx, "")
	if r.err == nil && len(r.windows) == 0 {
		r.openDirectory(ctx)
	}
	return r
}

// Only a root main.go needs command discovery before choosing the first
// input destination. Saved windows and library browsing can start without it.
func (r *startup) openDirectory(ctx context.Context) {
	if len(r.state.Windows) > 0 {
		saved := r.state
		r.unopened = &saved
	}
	if main := project.RootMain(r.path); main != "" && r.scope.Root() != "" {
		targets, entry, err := r.scope.LaunchCommands(ctx, filepath.Dir(main), runner.Go)
		selection := matchSelection(targets, err, r.state.Target)
		// Saved commands outside this scope still need their own scan.
		if r.state.Target.Dir == "" || selection.err == nil {
			r.initial = &selection
		}
		if err == nil && project.SamePath(main, entry) {
			if src, err := project.LocateSource(ctx, main, nil); err == nil {
				r.fallback = project.Window{Path: src.Path, OpenedFrom: r.path}
				r.windows = []project.RestoredWindow{{
					Window:   r.fallback,
					Revision: src.Saved, Opened: true,
				}}
				return
			}
		}
	}
	files, skipped, err := project.List(ctx, r.path, true)
	if err != nil {
		r.status = "Cannot read folder • " + pathError(err)
	} else if len(files) > 0 {
		r.quick = &picker{root: r.path, files: files, skipped: skipped}
	}
}

func loadSession(ctx context.Context, path string, clean bool) startup {
	r := startup{path: path}
	if path != "" {
		var err error
		r.scope, err = project.ResolveWorkspace(ctx, path, runner.Go)
		if err == nil {
			r.file, r.state, err = r.scope.LoadSession(ctx, clean)
		}
		if err != nil {
			r.status = "Workspace state unavailable • try --clean"
		}
		r.local = r.state.Recent
	}
	return r
}

func (r *startup) loadHistory() {
	global, err := project.LoadHistory()
	r.historyOK = err == nil
	if err != nil && r.status == "" {
		r.status = "Recent history unavailable"
	}
	r.previous = global.WithChanges(nil, r.local)
	r.recent = slices.Clone(r.previous)
	for _, w := range r.windows {
		if w.Opened {
			r.recent.Remember(w.Path)
			r.local.Remember(w.Path)
		}
	}
}

func (a *app) beginStartup(ctx context.Context, path string, clean bool) {
	ctx, cancel := context.WithCancel(ctx)
	options := make(chan project.Preferences, 1)
	a.preferences = preferenceStore{loading: options, enabled: true}
	ch := make(chan startup, 1)
	a.startup, a.cancelStartup = ch, cancel
	a.loading = path != ""
	if a.loading {
		a.status = "Opening workspace… • Ctrl+C Cancel"
	}
	a.scans.Go(func() {
		values, err := project.LoadPreferences()
		options <- values
		r := loadStartup(ctx, path, clean)
		r.loadHistory()
		if err != nil && r.status == "" {
			r.status = "Options unavailable • using defaults"
		}
		ch <- r
	})
}

func (a *app) stopStartup() {
	if a.cancelStartup != nil {
		a.cancelStartup()
	}
	a.startup, a.cancelStartup, a.loading, a.switching = nil, nil, false, false
}

// Buffer input for an explicit launch until the destination is known.
// Scratch launches accept edits immediately, even before history arrives.
func (a *app) inputEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventFocus:
		if e.Focused && !a.reviewingDiskChange() {
			a.disk.stop()
		}
		if !e.Focused {
			a.prefix = pendingPrefix{}
			a.localNav = false
			// A buffered first stroke only becomes pending during replay.
			if a.loading && len(a.queued) > 0 {
				a.queued = append(a.queued, e)
			}
		}
	case *tcell.EventPaste:
		if e.Start() && !e.When().After(a.inputInvalidated) {
			a.skippingPaste = true
			return
		}
		if !a.skippingPaste && (a.topic == nil || a.topic.lookup == nil) {
			a.prefix = pendingPrefix{}
			a.localNav = false
		}
	}
	// Ignore a paste that began during a switch or contextual help, including
	// any keys still in flight when the new workspace becomes active.
	if a.skippingPaste || a.switching || a.topic != nil && a.topic.lookup == nil && !a.pasting {
		if paste, ok := ev.(*tcell.EventPaste); ok {
			a.skippingPaste = paste.Start()
			return
		}
		if a.skippingPaste {
			return
		}
	}
	switch e := ev.(type) {
	case *tcell.EventMouse:
		a.mouseEvent(e)
		return
	case *tcell.EventFocus:
		if !e.Focused {
			if a.mouse.program {
				a.mouse.cancelProgram()
			}
			a.mouse.cancelAction()
			a.mouse.thumbOffset = 0
			a.dismissLanguage()
			a.cancelDrag()
		}
		return
	case *tcell.EventPaste:
		a.mouse.cancelAction()
		a.cancelDrag()
	}
	if a.loading {
		if key, ok := ev.(*tcell.EventKey); ok && !a.queuedPaste && key.Key() == tcell.KeyCtrlC {
			a.stopStartup()
			a.status = ""
			a.replay()
			return
		}
		if paste, ok := ev.(*tcell.EventPaste); ok {
			a.queuedPaste = paste.Start()
		}
		a.queued = append(a.queued, ev)
		return
	}
	switch e := ev.(type) {
	case *tcell.EventPaste:
		if e.Start() {
			a.interruptPaste()
			a.interruptNavigation()
			if a.browse == nil {
				a.dismissLanguage()
			}
			a.pasting = true
			a.pasteOwner = a.destination()
		} else {
			a.pasting = false
			defer func() { a.pasteOwner = pasteDestination{} }()
		}
		if e.End() {
			if a.pasteOwner.lookup != nil {
				if a.pasteOwner == a.destination() && !a.hiddenModal() {
					a.contextForm().paste(a.paste.String())
				}
				a.paste.Reset()
				return
			}
			if a.pasteOwner != a.destination() || a.menu >= 0 || a.topic != nil || a.hiddenModal() {
				a.paste.Reset()
				return
			}
			if f, ok := a.activeForm(); ok {
				f.paste(a.paste.String())
			} else if a.liveProgram() {
				p := a.job.program
				a.terminalInputError(p.screen.Paste(a.paste.String(), p.transport.SendPaste))
			} else if a.acceptingInput() {
				a.job.line.typeInput(a.paste.String())
			} else if a.editable() {
				a.current().Insert(a.paste.String())
			}
			a.paste.Reset()
		}
	case *tcell.EventKey:
		a.key(e)
	}
}

func (a *app) replay() {
	a.queuedPaste = false
	for _, ev := range a.queued {
		if a.exiting {
			break
		}
		a.inputEvent(ev)
	}
	a.queued = nil
}

func (a *app) applyStartup(r startup) error {
	// Apply before restoring horizontal scroll or replaying queued commands.
	select {
	case result := <-a.preferences.loading:
		a.applyPreferences(result)
	default:
	}
	switching := a.switching
	a.stopStartup()
	if switching {
		if a.switchCanceled || r.err != nil {
			// The user can cancel after a successful write but before
			// this event. Keep the new revision for the next attempt.
			a.persistence, a.recent = r.outgoing, r.outgoingRecent
			if a.switchCanceled {
				r.err = context.Canceled
			}
			a.status = "Workspace unchanged"
			if !errors.Is(r.err, context.Canceled) {
				a.messages("Cannot change workspace\n" + r.err.Error())
			}
			return nil
		}
		a.lang.preview, a.lang.back, a.lang.forward = nil, nil, nil
		a.lang.selectedProblem = problem{}
		if a.lang.exe != "" {
			a.startLanguage(a.lang.exe)
		}
		a.setTarget(project.Target{})
		a.reset()
		a.closed = nil
		a.stopScan()
		a.stopNavigation()
		a.workspacePath = ""
		a.searchSession = searchSession{}
		a.watches = nil
		a.arguments, a.lastExport = nil, ""
		a.recent, a.items = nil, nil
		a.useProblems, a.docked = false, false
		a.stopPreview()
		a.clearRecall()
		a.messageDir, a.failedPath, a.output, a.priorView = "", "", "", ""
		a.selected, a.scroll, a.messageOffset, a.priorScroll = 0, 0, 0, 0
		a.status = ""
	}
	if r.err != nil {
		if len(a.queued) == 0 {
			return r.err
		}
		a.status = "Cannot open workspace"
		a.replay()
		return nil
	}
	a.persistence = r.persistence
	a.recent = r.recent.WithChanges(nil, a.recent)
	if r.path == "" {
		if a.prompt == promptRecent {
			a.picker.rows, a.picker.total = a.recent, len(a.recent)
		}
		if a.status == "" {
			a.status = r.status
		}
		return nil
	}
	s := r.state
	a.status = r.status
	a.workspacePath = r.path
	if len(r.windows) > 0 {
		a.restoreWindows(r)
		// These sources were just read by the startup worker.
		a.disk.active = a.current()
	}
	a.workspaceName = filepath.Base(cmp.Or(r.scope.Root(), a.workspacePath))
	a.savedTarget = s.Target
	if r.initial != nil {
		a.targetOrigin = r.path
		a.discovered(*r.initial)
	} else {
		a.autoTarget(r.path)
	}
	if r.quick != nil {
		a.dialogState = dialogState{prompt: promptQuick, picker: r.quick}
		a.matchFiles()
	}
	a.replay()
	return nil
}

func (a *app) restoreWindows(r startup) {
	s := r.state
	a.workspace = workspace{layout: layout{tiled: s.Tiled, maximized: s.Maximized || s.Version == 0}}
	depth := make(map[*document]int)
	for _, w := range r.windows {
		// An explicitly opened file may disappear while its buffer stays open.
		if w.Opened && w.OpenedFrom == "" {
			a.workspacePath = filepath.Dir(w.Path)
		}
		d := loadedDocument(w.Path, w.Revision)
		d.openedFrom = w.OpenedFrom
		d.Move(w.Row, w.Col)
		d.top = max(0, min(w.Top, d.Row()))
		d.left = max(0, min(w.Left, a.cursorWidth(d.Line(d.Row()), d.Col())))
		a.add(d)
		depth[d] = w.Depth
		b := w.Bounds
		if b.Min.X >= 0 && b.Min.Y >= 1 && b.Max.X > b.Min.X && b.Max.Y > b.Min.Y && b.Dx() >= minWidth && b.Dy() >= minHeight {
			if a.custom == nil {
				a.custom = make(map[*document]image.Rectangle)
			}
			a.custom[d] = b
		}
	}
	slices.SortStableFunc(a.stack, func(a, b *document) int { return cmp.Compare(depth[a], depth[b]) })
}

func (a *app) snapshot() project.Session {
	s := project.Session{Tiled: a.tiled, Maximized: a.maximized, Target: a.target, Recent: a.local.WithChanges(a.previous, a.recent)}
	if s.Target.Dir == "" {
		s.Target = a.savedTarget
	}
	named := slices.DeleteFunc(slices.Clone(a.stack), func(d *document) bool { return d.path == "" })
	for _, d := range a.windows {
		if d.path == "" {
			continue
		}
		var origin string
		if d.openedFrom != d.path {
			origin = d.openedFrom
		}
		// Exit can save the workspace before finishJob restores the
		// editor positions borrowed for debugger source navigation.
		row, col, top, left := d.Row(), d.Col(), d.top, d.left
		if a.job != nil {
			for _, pos := range a.job.positions {
				if pos.doc == d {
					row, col, top, left = pos.row, pos.col, pos.top, pos.left
					break
				}
			}
		}
		s.Windows = append(s.Windows, project.Window{
			Path: d.path, OpenedFrom: origin, Row: row, Col: col, Top: top, Left: left,
			Depth: slices.Index(named, d), Bounds: a.custom[d],
		})
	}
	// Preserve an unavailable desktop if we only showed a draft or the
	// untouched root program. Opening a file or moving the cursor takes over.
	if prior := a.unopened; prior != nil {
		unchanged := len(s.Windows) == 1 && s.Windows[0] == a.fallback &&
			s.Tiled == prior.Tiled && s.Maximized == prior.Maximized
		if len(s.Windows) == 0 || unchanged {
			s.Windows, s.Tiled, s.Maximized = prior.Windows, prior.Tiled, prior.Maximized
		}
	}
	return s
}

// switchWorkspace runs only after all unsaved files have been reviewed.
// Stage the destination before committing the old layout. The UI keeps
// ownership of the old windows until the worker reports success.
func (a *app) switchWorkspace(path string) {
	pending := a.startup
	a.stopStartup()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan startup, 1)
	a.startup, a.cancelStartup = ch, cancel
	a.switching, a.switchCanceled = true, false
	a.status = "Changing workspace…"
	state, p, recent := a.snapshot(), a.persistence, slices.Clone(a.recent)
	a.scans.Go(func() {
		// Scratch accepts input before the global history is available.
		// Finish its merge even when a switch immediately follows launch.
		if pending != nil {
			initial := <-pending
			p = initial.persistence
			recent = initial.recent.WithChanges(nil, recent)
		}
		r := loadSession(ctx, path, false)
		if path != "" {
			r.windows, r.err = r.state.RestoreSources(ctx, path)
		}
		switch {
		case ctx.Err() != nil:
			r.err = ctx.Err()
		case r.err != nil:
			r.err = fmt.Errorf("opening %s: %w", path, r.err)
		case path != "" && len(r.windows) == 0:
			r.err = errors.New("no saved files available")
		case path != "" && r.file == (project.SessionFile{}):
			r.err = errors.New(r.status)
		case p.file.SameWorkspace(r.file):
			r.err = errors.New("workspace already open • use Ctrl+O to open a file")
		default:
			if err := p.saveBeforeSwitch(ctx, state, recent); err != nil {
				r.err = fmt.Errorf("saving current workspace: %w", err)
			} else {
				r.loadHistory()
			}
		}
		r.outgoing, r.outgoingRecent = p, recent
		ch <- r
	})
}

func (p *persistence) saveBeforeSwitch(ctx context.Context, state project.Session, recent project.History) error {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	// Write the mergeable history first. The versioned workspace write must
	// be last, so a failed switch can safely retry with the same revision.
	if err := p.saveHistory(ctx, recent); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return p.file.SaveAndAdvance(ctx, state)
}

func (p persistence) saveHistory(ctx context.Context, recent project.History) error {
	if p.historyOK && !slices.Equal(p.previous, recent) {
		return recent.SaveContext(ctx, p.previous)
	}
	return nil
}

func (a *app) persist(ctx context.Context) error {
	if !a.exiting {
		return nil
	}
	a.flushPreferences()
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	err := a.file.Save(ctx, a.snapshot())
	return errors.Join(err, a.saveHistory(ctx, a.recent))
}

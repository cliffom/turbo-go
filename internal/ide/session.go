package ide

import (
	"cmp"
	"context"
	"errors"
	"image"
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
}

type startup struct {
	persistence
	path    string
	state   project.Session
	windows []project.RestoredWindow
	recent  project.History
	status  string
	err     error
}

func loadStartup(ctx context.Context, path string, clean bool) startup {
	r := startup{path: path}
	global, err := project.LoadHistory()
	r.historyOK = err == nil
	if err != nil {
		r.status = "Recent history unavailable"
	}
	if path != "" {
		r.file, r.state, err = project.LoadSession(ctx, path, runner.Go, clean)
		if err != nil {
			r.status = "Workspace state unavailable • try --clean"
		}
		r.windows, r.err = r.state.RestoreSources(ctx, path)
		r.local = r.state.Recent
	}
	r.previous = global.WithChanges(nil, r.local)
	r.recent = slices.Clone(r.previous)
	for _, w := range r.windows {
		if w.Opened {
			r.recent.Remember(w.Path)
			r.local.Remember(w.Path)
		}
	}
	return r
}

func (a *app) beginStartup(ctx context.Context, path string, clean bool) {
	ctx, cancel := context.WithCancel(ctx)
	ch := make(chan startup, 1)
	a.startup, a.cancelStartup = ch, cancel
	a.loading = path != ""
	if a.loading {
		a.status = "Opening workspace… • Ctrl+C Cancel"
	}
	a.scans.Go(func() { ch <- loadStartup(ctx, path, clean) })
}

func (a *app) stopStartup() {
	if a.cancelStartup != nil {
		a.cancelStartup()
	}
	a.startup, a.cancelStartup, a.loading = nil, nil, false
}

// Buffer input for an explicit launch until the destination is known.
// Scratch launches accept edits immediately, even before history arrives.
func (a *app) inputEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventMouse:
		a.mouseEvent(e)
		return
	case *tcell.EventFocus:
		if !e.Focused {
			a.cancelDrag()
			a.mouse.held = false
		}
		return
	case *tcell.EventPaste:
		a.cancelDrag()
	}
	if a.loading {
		if key, ok := ev.(*tcell.EventKey); ok && !a.queuedPaste && (key.Key() == tcell.KeyCtrlC || (len(a.queued) == 0 && shortcut(key) == "exit")) {
			a.stopStartup()
			a.status = ""
			a.replay()
			if shortcut(key) == "exit" {
				a.execute("exit")
			}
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

func (a *app) replay() {
	for _, ev := range a.queued {
		if a.exiting {
			break
		}
		a.inputEvent(ev)
	}
	a.queued = nil
}

func (a *app) applyStartup(r startup) error {
	a.stopStartup()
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
		if a.prompt == "recent" {
			a.picker.rows, a.picker.total = a.recent, len(a.recent)
		}
		if a.status == "" {
			a.status = r.status
		}
		return nil
	}
	s := r.state
	a.status = r.status
	if len(r.windows) == 0 {
		// A temporarily unavailable volume must not erase the last layout.
		a.file = project.SessionFile{}
		a.status = "No saved files available"
		a.replay()
		return nil
	}
	a.workspace = workspace{layout: layout{tiled: s.Tiled, maximized: s.Maximized || s.Version == 0}}
	depth := make(map[*document]int)
	for _, w := range r.windows {
		d := newDocument(w.Path, w.Text)
		d.openedFrom = w.OpenedFrom
		d.Move(w.Row, w.Col)
		d.top = max(0, min(w.Top, d.Row()))
		d.left = max(0, min(w.Left, widthOf(string([]rune(d.Line(d.Row()))[:d.Col()]))))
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
	a.savedTarget = s.Target
	a.autoTarget(r.path)
	a.replay()
	return nil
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
		s.Windows = append(s.Windows, project.Window{
			Path: d.path, OpenedFrom: origin, Row: d.Row(), Col: d.Col(), Top: d.top, Left: d.left,
			Depth: slices.Index(named, d), Bounds: a.custom[d],
		})
	}
	return s
}

func (a *app) persist(ctx context.Context) error {
	if !a.exiting {
		return nil
	}
	state, p, recent := a.snapshot(), a.persistence, slices.Clone(a.recent)
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	done := make(chan error, 1)
	go func() {
		err := p.file.Save(ctx, state)
		if p.historyOK && !slices.Equal(p.previous, recent) {
			err = errors.Join(err, recent.SaveContext(ctx, p.previous))
		}
		done <- err
	}()
	return <-done
}

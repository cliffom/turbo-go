package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/cliffom/turbo-go/internal/project"
)

type location struct {
	expected      string
	jump          *jump
	path          string
	line, byteCol int
	status        string
}

type navigation struct {
	location
	file   project.Source
	recent project.History
	err    error
}

// Exact open paths need no I/O. Resolve aliases and load unfamiliar sources
// on a worker with only a snapshot of names, never live editor buffers.
func (a *app) navigate(loc location) {
	a.stopNavigation()
	paths := make([]string, 0, len(a.windows))
	for _, d := range a.windows {
		if d.path == "" {
			continue
		}
		if d.path == loc.path && (loc.expected == "" || loc.expected == loc.path) {
			a.showLocation(navigation{location: loc, file: project.Source{Path: d.path}})
			return
		}
		paths = append(paths, d.path)
	}
	if loc.path == "" || loc.line < 1 {
		a.status = "No source position for this frame"
		return
	}
	a.status = "Loading " + filepath.Base(loc.path) + "…"
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan navigation, 1)
	a.navigation, a.cancelNavigation = ch, cancel
	persistent := a.paused == nil && (loc.jump == nil || !loc.jump.preview)
	recent := slices.Clone(a.recent)
	a.scans.Go(func() {
		file, err := project.LocateSource(ctx, loc.path, paths)
		if err == nil && loc.expected != "" && !project.SamePath(file.Path, loc.expected) {
			err = errors.New("test source changed, rerun tests")
		}
		if err == nil && persistent && ctx.Err() == nil {
			recent.RememberSource(file.Path, loc.path)
		}
		ch <- navigation{location: loc, file: file, recent: recent, err: err}
	})
}

// Discard the channel as well as canceling the read. A queued result
// cannot steal focus after Escape, a step, Stop or another launch.
func (a *app) stopNavigation() {
	if a.cancelNavigation != nil {
		a.cancelNavigation()
		a.navigation, a.cancelNavigation = nil, nil
	}
}

// Editor input supersedes an outstanding jump. A debugger stop still owns
// its source request until execution resumes.
func (a *app) interruptNavigation() bool {
	if a.navigation != nil && a.paused == nil {
		a.stopNavigation()
		a.status = ""
		return true
	}
	return false
}

func (a *app) showLocation(n navigation) {
	a.stopNavigation()
	if n.err != nil {
		if j := n.jump; j != nil && j.target != nil {
			// A dependency may have disappeared since the last visit.
			a.lang.popVisit(j.forward)
			a.retrace(j.forward)
			return
		}
		a.status = fmt.Sprintf("Cannot open %s: %s", filepath.Base(n.path), pathError(n.err))
		return
	}
	d := a.exactPath(n.file.Path)
	existing := d != nil
	if !existing {
		d = loadedDocument(n.file.Path, n.file.Saved)
	}
	if !existing && project.SourceCandidate(n.path) {
		d.logical = n.path
	}
	if n.jump != nil {
		if a.job != nil || !a.land(d, n.jump) {
			return
		}
		if !existing && n.recent != nil {
			a.recent = n.recent
		}
		return
	}
	var origin visit
	if n.expected != "" {
		origin = a.bookmark()
	}
	if !d.Jump(n.line, n.byteCol) {
		a.status = fmt.Sprintf("Invalid position in %s at %d:%d", d.name(), n.line, n.byteCol)
		return
	}
	if existing && a.paused == nil && project.SourceCandidate(n.path) {
		d.logical = n.path
	}
	if n.expected != "" {
		a.lang.back = pushVisit(a.lang.back, origin)
		a.lang.forward = nil
	}
	a.status = n.status
	if a.paused != nil {
		// Borrow the document for this stop only. The focus stack stays
		// intact and an unopened dependency never enters the workspace.
		a.source = d
		a.paused.Path = d.path
	} else {
		if existing {
			a.raise(d)
		} else {
			a.add(d)
		}
		if n.recent != nil {
			a.recent = n.recent
		}
		a.view = ""
	}
	// Leave some code below a distant jump, especially when Locals
	// reduces the visible source to a handful of rows.
	rows := a.pageSize() + 1
	if d.Row() < d.top || d.Row() >= d.top+rows-2 {
		d.top = max(0, d.Row()-rows/2)
	}
}

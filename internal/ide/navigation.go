package ide

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/cliffom/turbo-go/internal/project"
)

type location struct {
	hit           *fileHit
	jump          *jump
	walk          *diagnosticWalk
	reopen        *closedLocation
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
		if d.path == loc.path {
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
		locate := project.LocateSource
		if loc.hit != nil {
			locate = project.LocateSearchResult
		}
		file, err := locate(ctx, loc.path, paths)
		if err == nil && persistent && ctx.Err() == nil {
			recent.Remember(file.Path)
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
	// A missing file should not block older entries. A cancelled request
	// never reaches this point, so the next Reopen can retry it.
	if n.reopen != nil {
		a.closed = slices.Delete(a.closed, len(a.closed)-1, len(a.closed))
	}
	if n.err != nil && (n.hit != nil || n.jump != nil && n.jump.browse != nil) {
		a.problem = "Cannot open • " + pathError(n.err)
		a.status = ""
		return
	}
	if n.err != nil {
		if n.walk != nil {
			a.stepMessage(*n.walk)
			return
		}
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
	if n.hit != nil {
		a.revealFileHit(n, d, existing)
		return
	}
	if v := n.reopen; v != nil {
		if existing {
			a.raise(d)
		} else {
			a.addOpened(d)
			a.pruneHistory()
			a.recent = n.recent
		}
		d.Move(v.row, v.col)
		d.top, d.left = v.top, v.left
		a.view, a.status = "", ""
		return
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
	if !d.Jump(n.line, n.byteCol) {
		if n.walk != nil {
			a.stepMessage(*n.walk)
			return
		}
		a.status = fmt.Sprintf("Invalid position in %s at %d:%d", d.name(), n.line, n.byteCol)
		return
	}
	a.finishLocation(n, d, existing)
}

func (a *app) finishLocation(n navigation, d *document, existing bool) {
	if n.walk != nil {
		a.selected, a.messageOffset = n.walk.index, 0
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

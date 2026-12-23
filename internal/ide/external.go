package ide

import (
	"context"
	"time"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
)

// Repeated window navigation should read just the window the user stops on.
const activationQuiet = 25 * time.Millisecond

// Only one check can run. Keep the latest activation on the UI thread
// while a superseded worker drains, even if its result is already buffered.
type diskMonitor struct {
	active  *document
	timer   *time.Timer
	due     <-chan time.Time
	pending bool
	request diskRequest
	cancel  context.CancelFunc
	done    <-chan diskResult
}

type diskRequest struct {
	doc             *document
	buffer          *editor.Buffer
	path, workspace string
	version         uint64
	saved           project.Revision
}

type diskResult struct {
	change project.DiskChange
	err    error
}

func (a *app) diskRequest() diskRequest {
	d := a.current()
	return diskRequest{d, d.Buffer, d.path, a.workspacePath, d.Version(), d.saved}
}

func (m *diskMonitor) stop() {
	if m.cancel != nil {
		m.cancel()
	}
	if m.due != nil {
		m.timer.Stop()
	}
	*m = diskMonitor{done: m.done, timer: m.timer}
}

// Focus during a nested copy or reload decision must not reopen it on Esc.
func (a *app) reviewingDiskChange() bool {
	for dialog := &a.dialogState; dialog != nil; dialog = dialog.parent {
		if dialog.prompt == promptExternal {
			return true
		}
	}
	return false
}

func (a *app) canCheckDisk() bool {
	return a.editable() && !a.pasting && !a.mouse.held && a.prefix.first == 0 &&
		a.clip.reading == nil && a.navigation == nil && !a.lang.popup.visible()
}

func (a *app) scheduleDiskCheck() {
	m := &a.disk
	if a.loading || a.switching || a.sourceReadOnly() || a.view != "" {
		m.stop()
		// Messages already offers recovery. Esc should return to the editor.
		if a.view == viewMessages && a.failedPath != "" && a.failedPath == a.current().path {
			m.active = a.current()
		}
		return
	}
	if d := a.current(); m.active != d {
		switching := m.active != nil
		m.stop()
		m.active, m.pending = d, d.path != ""
		if m.pending {
			m.request = a.diskRequest()
		}
		if switching && m.pending {
			if m.timer == nil {
				m.timer = time.NewTimer(activationQuiet)
			} else {
				m.timer.Reset(activationQuiet)
			}
			m.due = m.timer.C
		}
	}
	if m.request.doc != nil && m.request != a.diskRequest() {
		// Typing wins. Never restart on every keystroke.
		m.stop()
		m.active = a.current()
	}
	if !m.pending || m.due != nil || m.done != nil || !a.canCheckDisk() {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan diskResult, 1)
	req := m.request
	m.pending, m.cancel, m.done = false, cancel, done
	a.scans.Go(func() {
		change, err := project.CheckDisk(ctx, req.path, req.saved)
		done <- diskResult{change, err}
	})
}

// finishDiskCheck returns whether the result needs a redraw.
func (a *app) finishDiskCheck(result diskResult) bool {
	m := &a.disk
	m.done = nil
	if m.cancel == nil {
		return false
	}
	m.cancel()
	req := m.request
	m.request, m.cancel = diskRequest{}, nil
	if req != a.diskRequest() {
		return false
	}
	if !a.canCheckDisk() {
		m.pending, m.request = true, req
		return false
	}
	if result.err != nil {
		a.status = "Cannot check " + req.doc.name() + " • " + pathError(result.err)
		return true
	}
	d := req.doc
	if result.change == d.acknowledged {
		return false
	}
	d.acknowledged = project.DiskChange{}
	if result.change == (project.DiskChange{}) {
		return false
	}
	a.invalidateInput()
	a.dialogState = dialogState{prompt: promptExternal, change: result.change}
	return true
}

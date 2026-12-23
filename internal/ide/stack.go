package ide

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
)

func (c cursorState) restore() {
	c.doc.Move(c.row, c.col)
	if c.anchor.Row != c.row || c.anchor.Col != c.col {
		c.doc.SelectFrom(c.anchor)
	}
	c.doc.top, c.doc.left = c.top, c.left
}

func (a *app) inspectingCaller() bool {
	p := a.paused
	return p != nil && len(p.Frames) > 0 && p.Selected != p.Frames[0].ID
}

func (a *app) stackForm() form {
	_, h := a.screen.Size()
	p := a.paused
	count := len(p.Frames)
	if p.More {
		count++
	}
	open := func() {
		if a.localIndex == len(p.Frames) {
			if !a.job.paging {
				a.requestInspection(true)
			}
			return
		}
		a.chooseFrame(a.localIndex)
	}
	f := form{formState: &a.formState, title: commandByID(cmdStack).label, width: 82,
		buttons: []formButton{{markedLabel("&Inspect"), open}, a.cancelButton(), a.helpButton()},
		detail:  "▶ Execution   ◆ Caller   Enter opens frame"}
	if p.Problem != "" {
		f.notice = p.Problem
	}
	f.list = &formList{title: fmt.Sprintf("Goroutine %d", p.Thread), index: &a.localIndex, count: count, page: listPage(h, 0, count), open: open,
		row: func(i, w int) string {
			if i == len(p.Frames) {
				if a.job.paging {
					return "Loading…"
				}
				return "More frames…"
			}
			frame := p.Frames[i]
			mark := " "
			if i == 0 {
				mark = "▶"
			} else if frame.ID == p.Selected {
				mark = "◆"
			}
			file := "no source"
			if frame.Path != "" && frame.Line > 0 {
				line := fmt.Sprintf(":%d", frame.Line)
				base, _ := localRow(filepath.Base(frame.Path), 0, max(1, (w-3-widthOf(line))/2))
				file = base + line
			}
			name, _ := localRow(frame.Function, 0, max(1, w-widthOf(file)-3))
			return mark + " " + name + " " + file
		}}
	return f
}

func (a *app) chooseFrame(index int) {
	a.dialogState = dialogState{}
	p := *a.paused
	frame := p.Frames[index]
	if frame.ID == p.Selected {
		return
	}
	j := a.job
	if !a.inspectingCaller() && a.source != nil {
		j.execution = a.bookmark().cursorState
	}
	a.stopNavigation()
	p.Selected = frame.ID
	p.Path, p.Line = frame.Path, frame.Line
	p.Scope, p.Locals, p.Problem = debug.Scope{}, []string{"Loading locals…"}, ""
	a.paused = &p
	a.source = nil
	a.view = ""
	reason := "Caller"
	if index == 0 {
		reason = p.Reason
	}
	status := fmt.Sprintf("%s  %s:%d", reason, filepath.Base(p.Path), p.Line)
	if index == 0 && j.execution.doc != nil {
		j.execution.restore()
		a.source = j.execution.doc
		p.Path = a.source.path
		a.status = status
	} else {
		a.navigate(location{path: project.LocationPath(j.dir, p.Path), line: p.Line, byteCol: 1, status: status})
	}
	a.requestInspection(false)
	a.validateInput()
}

// Keep only the newest intent while the worker completes its current request.
func (a *app) requestInspection(more bool) {
	j, p := a.job, a.paused
	p.Revision++
	j.loading, j.paging = true, more
	q := debug.Inspection{Pause: p.Pause, Frame: p.Selected, Revision: p.Revision, More: more}
	p.Results = nil
	q.Expressions = slices.Clone(a.watches)
	if a.prompt == promptResult {
		q.Expressions = append(q.Expressions, a.evaluated)
	}
	select {
	case <-j.inspect:
	default:
	}
	j.inspect <- q
}

func (a *app) inspected(r *debug.Stop) {
	p := a.paused
	if p == nil || p.Pause != r.Pause || p.Selected != r.Selected || p.Revision != r.Revision {
		return
	}
	a.job.loading, a.job.paging = r.Evaluating, false
	count := min(len(a.watches), len(r.Results))
	p.Results = slices.Clone(r.Results[:count])
	if a.prompt == promptResult && len(r.Results) > count {
		v := r.Results[count]
		a.evaluated = v.Name + " = " + v.Text
	}
	stackChanged := p.More != r.More || len(p.Frames) != len(r.Frames)
	p.Frames, p.More, p.Scope, p.Locals, p.Problem = r.Frames, r.More, r.Scope, r.Locals, r.Problem
	if a.prompt == promptStack && stackChanged {
		a.mouse.cancelAction()
		if !p.More {
			a.localIndex = min(a.localIndex, len(p.Frames)-1)
		}
	}
	if a.prompt == promptLocals {
		a.localIndex = min(a.localIndex, max(0, len(p.Locals)-1))
	}
}

package ide

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type job struct {
	program                            *programScreen
	input                              chan string
	line                               textField
	running, eof                       bool
	positions                          []cursorState
	cancel                             context.CancelFunc
	commands                           chan debug.Command
	inspect                            chan debug.Inspection
	execution                          cursorState
	loading, paging                    bool
	finished                           chan struct{}
	action                             commandID
	priorStatus, dir                   string
	preparing, stopping, exitAfterStop bool
}

type update struct {
	owner     *job
	builtPath string
	runner.Event
	prepared *preparation
	done     bool
	err      error
}

type preparation struct {
	target       project.Target
	choices, all []project.Target
	project.Preparation
}

func prepare(ctx context.Context, target, saved project.Target, path string, sources []project.Source) (preparation, error) {
	p := preparation{target: target}
	if target.Dir == "" {
		result := discoverSelection(ctx, path, saved, sources)
		if result.err != nil || len(result.targets) != 1 {
			return preparation{choices: result.targets}, result.err
		}
		target = result.targets[0]
		p.target, p.all = target, result.all
	}
	var err error
	p.Preparation, err = target.Prepare(ctx, sources, runner.Go)
	return p, err
}

func (a *app) buildSources() []project.Source {
	var sources []project.Source
	for _, d := range a.windows {
		if project.SourceCandidate(d.path) {
			sources = append(sources, project.Source{Path: d.path, Text: d.Text(), Saved: d.saved})
		}
	}
	return sources
}

// Freeze source text while the worker resolves imports and saves. Even Stop
// must deliver the list of completed writes before editing can resume.
func (a *app) start(action commandID, dest *project.Destination) {
	fullScreen := action.terminalLaunch()
	a.stopNavigation()
	a.stopDiscovery()
	target, saved, origin := a.target, a.savedTarget, a.targetOrigin
	if origin == "" {
		origin = a.current().discoveryPath()
	}
	sources := a.buildSources()
	ctx, fail := context.WithCancelCause(context.Background())
	cancel := func() { fail(context.Canceled) }
	j := &job{
		cancel:      cancel,
		inspect:     make(chan debug.Inspection, 1),
		finished:    make(chan struct{}),
		action:      action,
		preparing:   true,
		priorStatus: a.status,
	}
	launch := fullScreen || action == cmdRun || action == cmdDebug
	if launch {
		a.clearRecall()
		if fullScreen {
			w, h := a.screen.Size()
			j.program = newProgramScreen(w, h, fail)
		} else {
			j.input = make(chan string, 16)
		}
		for _, d := range a.windows {
			j.positions = append(j.positions, cursorState{d, d.Row(), d.Col(), d.top, d.left, d.Anchor()})
		}
	}
	a.job = j
	a.status = "Checking target…"
	req := runner.Request{BuildOnly: !launch, Debug: action == cmdDebug || action == cmdDebugTerminal, Inspect: j.inspect, Input: j.input}
	if j.program != nil {
		req.Terminal = j.program.transport
	}
	// Snapshot on the UI goroutine. The worker matches these copies to the
	// selected build after resolving unsaved imports and build constraints.
	var arguments map[project.Target]programArguments
	points := make(map[string][]int)
	if !req.BuildOnly {
		// Run can beat discovery. Match immutable argument lists only
		// after preparation resolves the actual command.
		arguments = maps.Clone(a.arguments)
	}
	if req.Debug {
		for _, d := range a.windows {
			if lines := d.Breakpoints(); len(lines) > 0 {
				points[d.path] = lines
			}
		}
	}
	go func() {
		defer close(j.finished)
		defer cancel()
		p, err := prepare(ctx, target, saved, origin, sources)
		if ctx.Err() != nil {
			err = context.Cause(ctx)
		}
		done := err != nil || len(p.choices) > 0
		select {
		case a.updates <- update{owner: j, prepared: &p, done: done, err: err}:
		case <-a.quit:
			return
		}
		if done {
			return
		}
		req.Dir, req.Env = p.target.Dir, p.target.Env()
		req.Args = arguments[p.target].values
		for _, src := range sources {
			if path, lines := p.Compiled[src.Path], points[src.Path]; path != "" && len(lines) > 0 {
				req.Breakpoints = append(req.Breakpoints, debug.Breakpoints{Path: path, Lines: lines})
			}
		}
		emit := func(e runner.Event) {
			if p := j.program; p != nil {
				if e.Data != "" {
					p.feed(e.Data)
					return
				}
				if e.Paused != nil {
					p.freeze(e.Paused.Pause)
				}
			}
			select {
			case a.updates <- update{owner: j, Event: e}:
			case <-ctx.Done():
			}
		}
		var builtPath string
		if dest != nil {
			err = dest.Export(ctx, p.target, p.Preparation, runner.Export)
			if err == nil {
				builtPath = dest.Path
			}
		} else {
			err = req.Run(ctx, emit)
		}
		if ctx.Err() != nil && builtPath == "" {
			err = context.Cause(ctx)
		}
		select {
		case a.updates <- update{owner: j, done: true, err: err, builtPath: builtPath}:
		case <-a.quit:
		}
	}()
}

func (a *app) update(u update) {
	if a.job == nil || u.owner != nil && u.owner != a.job {
		return
	}
	defer a.validateInput()
	// A late Stop cannot undo an executable already published.
	if a.job.stopping && u.builtPath == "" {
		u.err = context.Canceled
	}
	if p := u.prepared; p != nil {
		a.job.preparing = false
		a.job.dir = p.target.Dir
		for _, path := range p.Saved {
			d := a.exactPath(path)
			d.acknowledged = project.DiskChange{}
			d.saved.Text = d.Text()
		}
		if p.target.Dir != "" && !errors.Is(u.err, context.Canceled) {
			a.setTarget(p.target)
			if p.all != nil {
				a.targetList = p.all
			}
		} else if a.target.Dir == "" {
			a.targetHint = scanHint(u.err)
		}
		if len(p.choices) == 0 && !errors.Is(u.err, context.Canceled) {
			a.view = ""
			if a.job.input != nil || a.job.program != nil {
				a.output, a.scroll = "", 0
			}
			a.status = "Building…"
		}
	}
	// Stop must not reopen a view or navigate to a queued pause. Retain
	// output already sent by the worker so User Screen can still show it.
	if u.Output != "" {
		if p := a.job.program; p != nil {
			p.diagnostics = boundedOutput(p.diagnostics, u.Output)
		} else {
			a.appendOutput(u.Output)
		}
	}
	if a.job.stopping && !u.done {
		return
	}
	if u.Started && a.paused == nil && (a.job.program == nil || !a.job.running) {
		if a.job.program != nil {
			a.leaveProgram()
		}
		a.job.running = true
		a.status = "Running"
		a.view = viewUserScreen
		a.scroll = 0
	}
	if a.paused != nil && u.Retired != (debug.PauseID{}) && u.Retired == a.paused.Pause {
		a.stopNavigation()
		a.source, a.paused = nil, nil
		a.job.execution = cursorState{}
		a.job.commands = nil
		a.job.loading, a.job.paging = false, false
		a.status = "Waiting for debugger…"
	}
	if r := u.Inspected; r != nil {
		a.inspected(r)
	}
	if p := u.Paused; p != nil {
		if p.Commands != nil {
			a.job.commands = p.Commands
		}
		a.job.execution = cursorState{}
		a.job.loading, a.job.paging = false, false
		if a.job.program != nil {
			a.leaveProgram()
		}
		a.cancelRead()
		a.job.running = false
		a.paused = p
		if len(a.watches) > 0 && p.Selected != 0 {
			a.requestInspection(false)
		}
		a.source = nil
		a.view = ""
		a.navigate(location{path: project.LocationPath(a.job.dir, p.Path), line: p.Line, byteCol: 1,
			status: fmt.Sprintf("%s  %s:%d", p.Reason, filepath.Base(p.Path), p.Line)})
	}
	if u.done {
		a.finishJob(u)
	}
}

func (a *app) finishJob(u update) {
	// A target picker or exit review may replace the dialog below.
	a.invalidateNavigationDialog()
	j := a.job
	a.cancelRead()
	if j.finished != nil {
		<-j.finished
	}
	a.stopNavigation()
	for _, c := range j.positions {
		c.restore()
	}
	if j.program != nil {
		a.leaveProgram()
		a.view = ""
		if !j.exitAfterStop && (j.running || a.paused != nil || j.program.received) {
			a.recall = j.program.screen.Recall()
		}
	}
	j.program.close()
	a.job = nil
	a.paused = nil
	a.source = nil
	switch {
	case j.exitAfterStop:
		a.beginBatch(cmdExit, "")
	case errors.Is(u.err, context.Canceled):
		a.status = "Stopped"
		a.view = ""
	case u.prepared != nil && u.prepared.Conflict != "":
		a.saveFailed(a.exactPath(u.prepared.Conflict), u.err)
	case u.err != nil:
		a.status = "Failed"
		var fallback string
		if p := u.prepared; p != nil {
			if p.target.Dir == "" {
				fallback = scanAdvice()
			} else {
				fallback = setupRoute(cmdTarget)
			}
		}
		message := setupMessage(u.err, fallback)
		if j.program != nil && j.program.diagnostics != "" {
			message += "\n" + j.program.diagnostics
		}
		a.messages(message)
		if j.dir != "" {
			a.messageDir = j.dir
		}
	case u.prepared != nil:
		a.targetHint = noTarget
		a.status = j.priorStatus
		a.dialogState = dialogState{prompt: promptTarget, pending: j.action, picker: &picker{}}
		a.showTargets(u.prepared.choices)
	case u.builtPath != "":
		a.lastExport = u.builtPath
		a.status = "Built " + u.builtPath
	case j.action == cmdBuild:
		a.status = "Build successful"
	default:
		a.status = "Program finished"
		if j.program == nil {
			a.view = viewUserScreen
		}
	}
}

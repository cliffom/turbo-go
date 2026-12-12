package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type job struct {
	cancel                             context.CancelFunc
	commands                           chan debug.Command
	finished                           chan struct{}
	action, priorStatus                string
	preparing, stopping, exitAfterStop bool
}

type update struct {
	runner.Event
	prepared *preparation
	done     bool
	err      error
}

type preparation struct {
	target   project.Target
	choices  []project.Target
	saved    []string
	conflict string
}

func prepare(ctx context.Context, target project.Target, path string, sources []project.Source) (preparation, error) {
	if target.Dir == "" {
		targets, err := project.Discover(ctx, path, runner.Go, sources...)
		if err != nil || len(targets) != 1 {
			return preparation{choices: targets}, err
		}
		target = targets[0]
	}
	p := preparation{target: target}
	var err error
	p.saved, p.conflict, err = target.Prepare(ctx, sources, runner.Go)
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
func (a *app) start(action string) {
	a.stopDiscovery()
	target, origin := a.target, a.targetOrigin
	if origin == "" {
		origin = a.current().discoveryPath()
	}
	sources := a.buildSources()
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{
		cancel:      cancel,
		commands:    make(chan debug.Command, 1),
		finished:    make(chan struct{}),
		action:      action,
		preparing:   true,
		priorStatus: a.status,
	}
	a.job = j
	a.status = "Checking target…"
	req := runner.Request{File: a.current().path, BuildOnly: action == "build", Commands: j.commands}
	if !req.BuildOnly {
		req.Breakpoints = a.current().Breakpoints()
	}
	go func() {
		defer close(j.finished)
		defer cancel()
		p, err := prepare(ctx, target, origin, sources)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		done := err != nil || len(p.choices) > 0
		select {
		case a.updates <- update{prepared: &p, done: done, err: err}:
		case <-a.quit:
			return
		}
		if done {
			return
		}
		req.Dir, req.Env = p.target.Dir, p.target.Env()
		emit := func(e runner.Event) {
			select {
			case a.updates <- update{Event: e}:
			case <-ctx.Done():
			}
		}
		err = req.Run(ctx, emit)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		select {
		case a.updates <- update{done: true, err: err}:
		case <-a.quit:
		}
	}()
}

func (a *app) update(u update) {
	if a.job.stopping {
		u.err = context.Canceled
	}
	if p := u.prepared; p != nil {
		a.job.preparing = false
		for _, path := range p.saved {
			d := a.lookup(path)
			d.saved = d.Text()
		}
		if p.target.Dir != "" && !errors.Is(u.err, context.Canceled) {
			a.setTarget(p.target)
		}
		if len(p.choices) == 0 && !errors.Is(u.err, context.Canceled) {
			a.view = ""
			if a.job.action != "build" {
				a.output, a.scroll = "", 0
			}
			a.status = "Building…"
		}
	}
	if u.Started {
		a.status = "Running"
	}
	if u.Output != "" {
		first := a.output == ""
		a.output += u.Output
		if len(a.output) > 64*1024 {
			a.output = a.output[len(a.output)-64*1024:]
		}
		if first && a.paused == nil && a.view == "" {
			a.view = "User Screen"
		}
		a.status = "Running"
	}
	if p := u.Paused; p != nil {
		a.paused = p
		a.view = ""
		a.status = fmt.Sprintf("%s  %s:%d", p.Reason, filepath.Base(p.Path), p.Line)
		a.source = nil
		if p.Path != a.current().path {
			var err error
			a.source, err = openFile(p.Path)
			if err != nil {
				a.status = "Source unavailable: " + p.Path
				return
			}
		}
		a.active().Jump(p.Line, 1)
	}
	if u.done {
		a.finishJob(u)
	}
}

func (a *app) finishJob(u update) {
	j := a.job
	if j.finished != nil {
		<-j.finished
	}
	a.job = nil
	a.paused = nil
	a.source = nil
	switch {
	case j.exitAfterStop:
		a.beginBatch("exit")
	case errors.Is(u.err, context.Canceled):
		a.status = "Stopped"
		a.view = ""
	case u.prepared != nil && u.prepared.conflict != "":
		d := a.lookup(u.prepared.conflict)
		a.raise(d)
		a.status = "Save failed • " + d.name()
		a.messages(fmt.Sprintf("Cannot save %s\n%v", a.windowName(d), u.err))
	case u.err != nil:
		a.status = "Failed"
		a.messages(u.err.Error())
		if a.target.Dir != "" {
			a.messageDir = a.target.Dir
		}
		if u.prepared != nil {
			a.items = append(a.items, commandByID("target").shortcut()+" Select Target")
		}
	case u.prepared != nil:
		a.targetHint = "Choose target"
		a.status = j.priorStatus
		a.dialogState = dialogState{prompt: "target", pending: j.action, picker: &picker{}}
		a.showTargets(u.prepared.choices)
	case j.action == "build":
		a.status = "Build successful"
	default:
		a.status = "Program finished"
		a.view = "User Screen"
	}
}

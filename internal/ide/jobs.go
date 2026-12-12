package ide

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
)

type job struct {
	cancel   context.CancelFunc
	commands chan debug.Command
	finished chan struct{}
	action   string
}

type update struct {
	runner.Event
	done bool
	err  error
}

// Only the event loop touches editor state. Each job gets its own fresh binary.
func (a *app) start(action string) {
	req := runner.Request{File: a.current().path, BuildOnly: action == "build"}
	if !req.BuildOnly {
		req.Breakpoints = a.current().Breakpoints()
	}
	// Stop and shutdown both cancel this job. The UI stays alive to drain
	// output until it receives the final update.
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{
		cancel:   cancel,
		commands: make(chan debug.Command, 1),
		finished: make(chan struct{}),
		action:   action,
	}
	req.Commands = j.commands
	a.job = j
	a.view = ""
	a.status = "Building " + filepath.Base(filepath.Dir(req.File)) + "..."
	if action != "build" {
		a.output = ""
		a.scroll = 0
	}
	go func() {
		defer close(j.finished)
		defer cancel()
		emit := func(e runner.Event) {
			select {
			case a.updates <- update{Event: e}:
			case <-ctx.Done():
			}
		}
		err := req.Run(ctx, emit)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		// Completion must be delivered even when Stop canceled this job.
		select {
		case a.updates <- update{done: true, err: err}:
		case <-a.quit:
		}
	}()
}

func (a *app) update(u update) {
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
	if !u.done {
		return
	}
	action := a.job.action
	a.job = nil
	a.paused = nil
	a.source = nil
	switch {
	case errors.Is(u.err, context.Canceled):
		a.status = "Stopped"
		a.view = ""
	case u.err != nil:
		a.status = "Failed"
		a.messages(u.err.Error())
	case action == "build":
		a.status = "Build successful"
	default:
		a.status = "Program finished"
		a.view = "User Screen"
	}
}

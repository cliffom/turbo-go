package ide

import (
	"cmp"
	"context"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type discovery struct {
	targets []project.Target
	err     error
}

// The initial scan never takes focus. A new selection invalidates the old
// result channel, even if its worker has already sent an answer.
func (a *app) autoTarget(path string) {
	if a.target.Dir != "" || a.targetOrigin != "" {
		return
	}
	a.targetOrigin = path
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan discovery, 1)
	a.discovery, a.cancelDiscovery = results, cancel
	a.scans.Go(func() {
		targets, err := project.Discover(ctx, path, runner.Go)
		results <- discovery{targets, err}
	})
}

func (a *app) stopDiscovery() {
	if a.cancelDiscovery != nil {
		a.cancelDiscovery()
	}
	a.discovery, a.cancelDiscovery = nil, nil
}

func (a *app) discovered(result discovery) {
	a.stopDiscovery()
	switch {
	case result.err != nil:
		a.targetOrigin = ""
		a.targetHint = "No target"
	case len(result.targets) == 1:
		a.setTarget(result.targets[0])
	default:
		a.targetHint = "Choose target"
	}
}

func (a *app) setTarget(t project.Target) {
	a.stopDiscovery()
	a.target, a.targetHint, a.targetOrigin = t, "", ""
}

func (a *app) targetStatus() string {
	if a.target.Dir != "" {
		return "Target " + a.target.Label()
	}
	if a.discovery != nil {
		return "Finding targets… • " + commandByID("stop").shortcut() + " Stop"
	}
	if a.targetHint != "" {
		return a.targetHint + " • " + commandByID("target").shortcut()
	}
	return ""
}

func (d *document) discoveryPath() string {
	return cmp.Or(d.openedFrom, d.path)
}

func (a *app) selectTarget() {
	a.stopDiscovery()
	path := a.current().discoveryPath()
	sources := a.buildSources()
	a.dialogState = dialogState{prompt: "target", picker: &picker{root: filepath.Dir(path)}}
	a.scan(func(ctx context.Context) listing {
		targets, err := project.Discover(ctx, path, runner.Go, sources...)
		return listing{targets: targets, err: err}
	})
}

func (a *app) showTargets(targets []project.Target) {
	p := a.picker
	p.root, p.targets, p.total = targets[0].Root, targets, len(targets)
	for i, target := range targets {
		p.rows = append(p.rows, project.Item{Path: target.Label()})
		if target == a.target {
			p.index = i
		}
	}
}

func (a *app) chooseTarget() {
	action := a.pending
	a.setTarget(a.picker.targets[a.picker.index])
	a.dialogState = dialogState{}
	a.status = ""
	if action != "" {
		a.start(action)
	}
}

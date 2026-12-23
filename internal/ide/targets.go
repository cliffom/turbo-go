package ide

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

var errMissing = errors.New("saved target unavailable")

type discovery struct {
	all     []project.Target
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
	saved := a.savedTarget
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan discovery, 1)
	a.discovery, a.cancelDiscovery = results, cancel
	a.scans.Go(func() {
		results <- discoverSelection(ctx, path, saved, nil)
	})
}

func (a *app) stopDiscovery() {
	if a.discovery != nil {
		// Only Copy and the footer change ownership. Keep navigation and
		// presses on unchanged commands alive across the background scan.
		a.discoveryEnded = time.Now()
	}
	if a.cancelDiscovery != nil {
		a.cancelDiscovery()
	}
	a.discovery, a.cancelDiscovery = nil, nil
}

func (a *app) discovered(result discovery) {
	a.stopDiscovery()
	if result.err == nil && len(result.targets) == 1 {
		a.setTarget(result.targets[0])
		a.targetList = result.all
		return
	}
	a.targetHint = scanHint(result.err)
	if result.err != nil && a.savedTarget.Dir == "" {
		// A failed scan must not pin future opens to this directory.
		a.targetOrigin = ""
	}
}

const (
	scanStopped    = "Scan stopped"
	scanFailed     = "Scan failed"
	noTarget       = "No target"
	noCommand      = "No command"
	findingTargets = "Finding…"
)

func scanHint(err error) string {
	switch {
	case err == nil:
		return noTarget
	case errors.Is(err, context.Canceled):
		return scanStopped
	case errors.Is(err, errMissing):
		return "Missing"
	case errors.Is(err, project.ErrNoCommand):
		return noCommand
	default:
		return scanFailed
	}
}

func (a *app) setTarget(t project.Target) {
	a.stopDiscovery()
	if t != a.target || t.Dir == "" {
		a.targetList = nil
	}
	a.targetLabels = targetLabels{}
	a.savedTarget = project.Target{}
	a.target, a.targetHint, a.targetOrigin = t, "", ""
}

func (a *app) targetText() string {
	if a.target.Dir == "" {
		if a.discovery != nil || a.job != nil && a.job.preparing || a.prompt == promptTarget && a.results != nil {
			return findingTargets
		}
		return cmp.Or(a.targetHint, "Scratch")
	}
	return a.target.Label()
}

func (a *app) targetStatus(limit int) string {
	return a.fitTarget(a.targetText(), limit)
}

// Keep both widths used when the caret moves on and off a diagnostic.
// A resize can replace the least recently used width without growing the cache.
type targetLabels [2]struct {
	width int
	text  string
}

func (a *app) fitTarget(label string, limit int) string {
	if displayCells(label) <= limit {
		return label
	}
	if a.target.Dir == "" {
		switch label {
		case scanStopped:
			return "Stopped"
		case scanFailed:
			return "Failed"
		case noCommand:
			return "No cmd"
		case findingTargets:
			return "Scan…"
		}
	}
	cache := &a.targetLabels
	if cache[0].width != limit {
		cache[0], cache[1] = cache[1], cache[0]
		if cache[0].width != limit {
			cache[0].width = limit
			cache[0].text = a.shortTarget(limit)
		}
	}
	return cache[0].text
}

// Each command needs its own first distinguishing directory byte. In sorted
// order, one of its two neighbours shares the longest prefix. Keep the
// original indices for the discovery numbers shown on collisions.
func targetOffsets(targets []project.Target) []int {
	type entry struct {
		dir   string
		index int
	}
	groups := make(map[string][]entry)
	for i, t := range targets {
		base := filepath.Base(t.Dir)
		groups[base] = append(groups[base], entry{filepath.Dir(t.Label()), i})
	}
	offsets := make([]int, len(targets))
	for _, group := range groups {
		slices.SortFunc(group, func(a, b entry) int { return cmp.Compare(a.dir, b.dir) })
		for i := 1; i < len(group); i++ {
			prev, next := group[i-1], group[i]
			at := commonStart(prev.dir, next.dir)
			offsets[prev.index] = max(offsets[prev.index], at)
			offsets[next.index] = at
		}
	}
	return offsets
}

func (a *app) shortTarget(limit int) string {
	index := slices.Index(a.targetList, a.target)
	if index < 0 {
		return compactTarget(a.target, limit, 0)
	}
	offsets := targetOffsets(a.targetList)
	short := compactTarget(a.target, limit, offsets[index])
	for i, t := range a.targetList {
		if i != index && compactTarget(t, limit, offsets[i]) == short {
			suffix := fmt.Sprintf(" #%d", index+1)
			return prefixCells(filepath.Base(a.target.Dir), limit-1-len(suffix)) + "…" + suffix
		}
	}
	return short
}

func compactTarget(t project.Target, n, at int) string {
	label := t.Label()
	if displayCells(label) <= n {
		return label
	}
	path := strings.TrimPrefix(label, "./")
	if displayCells(path) <= n {
		return path
	}
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		base := path[i+1:]
		if left := n - displayCells(base) - 2; left > 0 {
			dir := path[:i]
			if at > 0 {
				return excerpt(dir, at, left+1, false) + "/" + base
			}
			return prefixCells(dir, left) + "…/" + base
		}
		return middleName(base, n)
	}
	return middleName(path, n)
}

func (a *app) targetHelp() string {
	t, heading := a.target, "Selected package"
	if t.Dir == "" {
		t, heading = a.savedTarget, a.targetStatus(12)+" • Last saved package"
		if t.Dir == "" {
			switch a.targetHint {
			case noCommand:
				return "No main package. Open a workspace with a command or create a new project.\n" + setupRoute(cmdOpenWorkspace) + "\n" + setupRoute(cmdNew)
			case noTarget:
				return "Choose a command for Build, Run and Debug. Esc keeps the current selection.\n" + setupRoute(cmdTarget)
			case scanFailed:
				return "Scan failed. Retry Select Target to read the Go error in Messages. Press E for details.\n" + setupRoute(cmdTarget)
			default:
				return a.targetStatus(12) + " • Open a project file or create a new project."
			}
		}
	}
	root := t.Root
	if t.Mod != "" {
		root = filepath.Dir(t.Mod)
	}
	return heading + "\n" + t.Dir + "\nModule root\n" + root
}

func (d *document) discoveryPath() string {
	return cmp.Or(d.openedFrom, d.path)
}

func (a *app) selectTarget() {
	a.stopDiscovery()
	// Keep the last discovery outcome until a new target is confirmed.
	path := cmp.Or(a.current().discoveryPath(), a.workspacePath)
	sources := a.buildSources()
	a.dialogState = dialogState{prompt: promptTarget, picker: &picker{root: filepath.Dir(path)}}
	a.scan(func(ctx context.Context) listing {
		targets, err := project.Discover(ctx, path, runner.Go, sources...)
		return listing{targets: targets, err: err}
	})
}

func (a *app) showTargets(targets []project.Target) {
	if a.target.Dir == "" && a.targetHint == "" {
		a.targetHint = noTarget
	}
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
	a.targetList = a.picker.targets
	a.dialogState = dialogState{}
	a.status = ""
	if action != "" {
		a.execute(action)
	}
}

// Only a freshly discovered match can satisfy a saved selection. Even a
// single replacement needs explicit confirmation in the target picker.
func discoverSelection(ctx context.Context, path string, saved project.Target, sources []project.Source) discovery {
	// New Project and Select Target can deliberately leave the launch
	// module. Rediscover in the command's own scope and compare all fields.
	if saved.Dir != "" {
		path = cmp.Or(saved.Work, saved.Mod, saved.Dir)
	}
	targets, err := project.Discover(ctx, path, runner.Go, sources...)
	return matchSelection(targets, err, saved)
}

func matchSelection(targets []project.Target, err error, saved project.Target) discovery {
	if err != nil || saved.Dir == "" {
		if saved.Dir != "" && errors.Is(err, project.ErrNoCommand) {
			err = errMissing
		}
		return discovery{all: targets, targets: targets, err: err}
	}
	for _, t := range targets {
		if t.Matches(saved) {
			return discovery{all: targets, targets: []project.Target{t}}
		}
	}
	return discovery{err: fmt.Errorf("%w: %s", errMissing, saved.Label())}
}

package ide

import (
	"context"
	"path/filepath"

	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) copyingGraphics() bool {
	return a.prompt == promptNewGraphics && a.results != nil
}

func (a *app) startGraphics(dir string) {
	open := make([]string, 0, len(a.windows))
	for _, d := range a.windows {
		if d.path != "" {
			open = append(open, d.path)
		}
	}
	bundle := a.graphicsBundle
	a.stopScan()
	a.formState = formState{}
	a.problem = ""
	ctx, cancel := context.WithCancel(context.Background())
	// Unlike a directory scan, an abandoned result needs cleanup. Hand
	// ownership to the UI only when it actually receives this result.
	ch := make(chan listing)
	a.results, a.cancelScan = ch, cancel
	a.scans.Go(func() {
		p, err := project.StageGraphics(ctx, bundle, dir, open)
		select {
		case ch <- listing{graphics: p, err: err}:
		case <-ctx.Done():
			if p != nil {
				p.Discard()
			}
		}
	})
}

func (a *app) finishGraphics(result listing) {
	p := result.graphics
	if a.prompt != promptNewGraphics {
		if p != nil {
			a.scans.Go(p.Discard)
		}
		return
	}
	a.invalidateInput()
	a.formState = formState{}
	if result.err != nil {
		a.problem = result.err.Error()
		return
	}
	if err := p.Publish(); err != nil {
		a.scans.Go(p.Discard)
		a.problem = pathError(err)
		return
	}
	path := filepath.Join(p.Target.Dir, "main.go")
	d := loadedDocument(path, p.Main)
	d.openedFrom = path
	a.addOpened(d)
	a.pruneHistory()
	a.recent.Remember(path)
	a.setTarget(p.Target)
	a.dialogState = dialogState{}
	a.view, a.status = "", ""
}

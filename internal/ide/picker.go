package ide

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

type picker struct {
	targets               []project.Target
	root                  string
	files                 []project.Item // immutable once the quick-open scan completes
	rows                  []project.Item
	index, total, skipped int
	accept                bool
	useRow                bool
	navigating            bool
	queuedIndex           int
	queuedMoves           []tcell.Key
}

type listing struct {
	targets        []project.Target
	dir            string
	typed          string
	rows           []project.Item
	total, skipped int
	err            error
}

func (a *app) startPicker(id string) {
	p := &picker{}
	a.dialogState = dialogState{prompt: id, picker: p}
	if id == "recent" {
		p.rows = a.recent
		p.total = len(p.rows)
		return
	}
	dir := filepath.Dir(a.current().sourcePath())
	if a.current().path == "" {
		var err error
		dir, err = os.Getwd()
		if err != nil {
			a.problem = err.Error()
			return
		}
	}
	if id == "quick" {
		if root := project.ModuleRoot(dir); root != "" {
			dir = root
		}
	}
	p.root = dir
	a.listDir(dir)
}

// Every request gets its own result channel. Dropping it on cancellation
// prevents an old directory or query from winning a race with the next one.
func (a *app) scan(work func(context.Context) listing) {
	a.stopScan()
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan listing, 1)
	a.results, a.cancelScan = ch, cancel
	a.scans.Go(func() { ch <- work(ctx) })
}

func (a *app) stopScan() {
	if a.cancelScan != nil {
		a.cancelScan()
		a.cancelScan = nil
		a.results = nil
	}
}

func (a *app) listDir(dir string) {
	recursive := a.prompt == "quick"
	typed := string(a.input)
	p := a.picker
	p.navigating = dir != p.root || typed != ""
	p.accept, p.useRow, p.queuedIndex = false, false, 0
	a.input, a.caret = nil, 0
	a.problem = ""
	a.scan(func(ctx context.Context) listing {
		rows, skipped, err := project.List(ctx, dir, recursive)
		return listing{dir: dir, typed: typed, rows: rows, total: len(rows), skipped: skipped, err: err}
	})
}

func (a *app) matchFiles() {
	files, query := a.picker.files, string(a.input)
	a.scan(func(ctx context.Context) listing {
		rows, n := project.Match(ctx, files, query, 100)
		return listing{rows: rows, total: n}
	})
}

func (a *app) applyListing(result listing) {
	a.stopScan()
	p := a.picker
	p.navigating = false
	if a.prompt == "target" {
		if result.err != nil {
			a.dialogState = dialogState{}
			a.messages("Cannot find targets\n" + result.err.Error())
			return
		}
		a.showTargets(result.targets)
		for _, key := range p.queuedMoves {
			a.moveTarget(key)
		}
		p.queuedMoves = nil
		if p.accept {
			a.chooseTarget()
		}
		return
	}
	if result.err != nil {
		p.accept = false
		if len(a.input) == 0 {
			a.input = []rune(result.typed)
			a.caret = len(a.input)
		}
		a.problem = "Cannot read • " + pathError(result.err)
		return
	}
	if result.dir != "" {
		p.root, p.skipped = result.dir, result.skipped
		if a.prompt == "quick" {
			p.files = result.rows
			a.matchFiles()
			return
		}
	}
	p.rows, p.total = result.rows, result.total
	p.index = max(0, min(p.queuedIndex, len(p.rows)-1))
	p.queuedIndex = 0
	if p.accept {
		p.accept = false
		a.pick()
	}
}

func pathError(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

func (a *app) inputChanged() {
	if a.picker == nil {
		return
	}
	a.picker.accept = false
	a.picker.useRow = false
	a.picker.queuedIndex = 0
	if a.prompt == "quick" && a.picker.files != nil {
		a.matchFiles()
	}
}

func (a *app) moveTarget(key tcell.Key) {
	p := a.picker
	_, h := a.screen.Size()
	switch key {
	case tcell.KeyHome:
		p.index = 0
	case tcell.KeyEnd:
		p.index = len(p.rows) - 1
	case tcell.KeyUp:
		p.index--
	case tcell.KeyDown:
		p.index++
	case tcell.KeyPgUp:
		p.index -= pickerRows(h)
	case tcell.KeyPgDn:
		p.index += pickerRows(h)
	}
	p.index = max(0, min(p.index, len(p.rows)-1))
}

func (a *app) pickerKey(k *tcell.EventKey) bool {
	p := a.picker
	_, h := a.screen.Size()
	page := pickerRows(h)
	if a.prompt == "target" {
		switch k.Key() {
		case tcell.KeyEnter:
			if a.results != nil {
				p.accept = true
			} else {
				a.chooseTarget()
			}
		case tcell.KeyUp, tcell.KeyDown, tcell.KeyHome, tcell.KeyEnd, tcell.KeyPgUp, tcell.KeyPgDn:
			p.accept = false
			if a.results != nil {
				p.queuedMoves = append(p.queuedMoves, k.Key())
			} else {
				a.moveTarget(k.Key())
			}
		}
		return true
	}
	delta := 0
	switch k.Key() {
	case tcell.KeyEnter:
		a.pick()
		return true
	case tcell.KeyUp:
		delta = -1
	case tcell.KeyDown:
		delta = 1
	case tcell.KeyPgUp:
		delta = -page
	case tcell.KeyPgDn:
		delta = page
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.prompt == "open" && len(a.input) == 0 {
			a.listDir(filepath.Dir(p.root))
			return true
		}
		return a.prompt == "recent"
	case tcell.KeyTab:
		if a.prompt == "open" && len(a.input) > 0 {
			path, err := a.typedPath()
			if err != nil {
				a.problem = pathError(err)
				return true
			}
			a.listDir(path)
		}
		return true
	case tcell.KeyDelete:
		if a.prompt != "recent" {
			return false
		}
		if len(p.rows) > 0 {
			a.recent = slices.Delete(a.recent, p.index, p.index+1)
			p.rows, p.total = a.recent, len(a.recent)
		}
	default:
		return a.prompt == "recent"
	}
	p.accept = false
	if a.prompt == "open" && len(a.input) > 0 && !p.useRow {
		p.useRow = true
		return true
	}
	if a.results != nil {
		// Apply navigation to incoming results, never to the previous query.
		p.queuedIndex = max(0, p.queuedIndex+delta)
	} else {
		p.index = max(0, min(len(p.rows)-1, p.index+delta))
	}
	a.problem = ""
	return true
}

func (a *app) typedPath() (string, error) {
	s := string(a.input)
	if !filepath.IsAbs(s) && !strings.HasPrefix(s, "~/") {
		s = filepath.Join(a.picker.root, s)
	}
	return project.Resolve(s)
}

func (a *app) pick() {
	p := a.picker
	if p.navigating {
		p.accept = true
		return
	}
	var path string
	if a.prompt == "open" && len(a.input) > 0 && !p.useRow {
		var err error
		path, err = a.typedPath()
		if err != nil {
			a.problem = pathError(err)
			return
		}
	} else {
		if a.results != nil {
			p.accept = true
			return
		}
		if len(p.rows) == 0 {
			return
		}
		item := p.rows[p.index]
		path = item.Path
		if a.prompt == "recent" && !item.Dir && filepath.IsAbs(item.Logical) {
			if _, err := project.VerifySourcePath(path, item.Logical); err != nil {
				a.problem = "Missing path or changed link • Del removes it"
				return
			}
			path = item.Logical
		}
		if a.prompt != "recent" {
			path = filepath.Join(p.root, path)
			if item.Dir {
				a.listDir(path)
				return
			}
		}
	}
	if err := a.open(path); err != nil {
		if a.prompt == "recent" && errors.Is(err, project.ErrNoSource) {
			a.dialogState = dialogState{prompt: "open", picker: &picker{root: path}}
			a.listDir(path)
			return
		}
		if a.prompt == "recent" && errors.Is(err, os.ErrNotExist) {
			a.problem = "Missing path • Del removes it"
		} else {
			a.problem = "Cannot open • " + pathError(err)
		}
		return
	}
	a.stopScan()
	a.dialogState = dialogState{}
	a.view, a.status = "", ""
}

package ide

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

type picker struct {
	labels                pathLabels
	info                  fileInfo
	pendingInfo           <-chan fileInfo
	targets               []project.Target
	root                  string
	files                 []project.Item // immutable once the quick-open scan completes
	rows                  []project.Item
	index, total, skipped int
	accept                bool
	useRow                bool
	navigating            bool

	queuedMoves []tcell.Key
}

type fileInfo struct {
	path, details string
}

func (a *app) selectedOpenPath() string {
	p := a.picker
	if a.prompt != "open" || p == nil || a.results != nil || len(p.rows) == 0 || len(a.input) > 0 && !p.useRow {
		return ""
	}
	return filepath.Join(p.root, p.rows[p.index].Path)
}

// Keep at most one lookup in flight per browser. Rapid navigation skips
// intermediate rows. Closing the browser drops its private buffered reply.
func (a *app) nextFileInfo() <-chan fileInfo {
	p := a.picker
	if p == nil || a.prompt != "open" {
		return nil
	}
	if p.pendingInfo != nil {
		return p.pendingInfo
	}
	path := a.selectedOpenPath()
	if path == "" || path == p.info.path {
		return nil
	}
	ch := make(chan fileInfo, 1)
	p.pendingInfo = ch
	a.scans.Go(func() {
		result := fileInfo{path: path}
		if info, err := os.Stat(path); err == nil {
			var size string
			switch {
			case info.IsDir():
				size = "Folder"
			case info.Size() == 1:
				size = "1 byte"
			default:
				size = fmt.Sprintf("%d bytes", info.Size())
			}
			result.details = size + "  " + info.ModTime().Format("2006-01-02 15:04")
		}
		ch <- result
	})
	return ch
}

func (a *app) applyFileInfo(info fileInfo) {
	a.picker.pendingInfo = nil
	if info.path == a.selectedOpenPath() {
		a.picker.info = info
	}
}

type listing struct {
	area           project.SearchArea
	files          *fileResults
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
	dir := filepath.Dir(a.current().path)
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
	p.info = fileInfo{}
	p.navigating = dir != p.root || typed != ""
	p.accept, p.useRow, p.queuedMoves = false, false, nil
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
	// A refresh invalidates rows, but an unchanged button can still receive
	// its release. Never transfer a press to a replacement dialog.
	prompt, p := a.prompt, a.picker
	a.mouse.lastClick = actionTarget{}
	if strings.HasPrefix(a.mouse.pressed.name, "row:") {
		a.mouse.cancelAction()
	}
	defer func() {
		if a.prompt != prompt || a.picker != p {
			a.mouse.cancelAction()
		}
	}()
	if a.prompt == "findFiles" || a.prompt == "scanning" {
		a.fileListing(result)
		return
	}
	p.navigating = false
	if a.prompt == "target" {
		if result.err != nil {
			a.dialogState = dialogState{}
			a.messages("Cannot find targets\n" + result.err.Error())
			return
		}
		a.showTargets(result.targets)
		a.applyMoves()
		if p.accept {
			a.chooseTarget()
		}
		return
	}
	if result.err != nil {
		a.focus = 0
		p.queuedMoves = nil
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
	p.labels = pathLabels{}
	p.rows, p.total = result.rows, result.total
	if len(p.rows) == 0 {
		p.useRow = false
	}
	p.index = 0
	if len(p.rows) == 0 && a.focus == a.pickerForm().buttonStart() {
		a.focus = 0
	}
	a.applyMoves()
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
	a.picker.accept = false
	a.picker.useRow = false
	if a.prompt == "open" {
		a.picker.index = 0
	}
	a.picker.queuedMoves = nil
	if a.prompt == "quick" && a.picker.files != nil {
		a.matchFiles()
	}
}

func (a *app) applyMoves() {
	p := a.picker
	page := a.pickerPage()
	for _, key := range p.queuedMoves {
		p.index = listIndex(key, p.index, page, len(p.rows))
	}
	p.queuedMoves = nil
}

func (a *app) pickerMove(key tcell.Key) bool {
	p := a.picker
	p.accept = false
	a.problem = ""
	if a.prompt == "open" && len(a.input) > 0 && !p.useRow {
		if a.results == nil && len(p.rows) == 0 {
			return true
		}
		p.useRow = true
		if key == tcell.KeyUp || key == tcell.KeyDown {
			return true
		}
	}
	if a.results != nil {
		// Navigate the incoming query, never rows from superseded work.
		p.queuedMoves = append(p.queuedMoves, key)
		return true
	}
	return false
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
	if a.prompt == "open" && len(a.input) > 0 && (!p.useRow || len(p.rows) == 0 && a.results == nil) {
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
		if a.prompt != "recent" {
			path = filepath.Join(p.root, path)
			if item.Dir {
				a.focus = 0
				a.listDir(path)
				return
			}
		}
	}
	if err := a.open(path); err != nil {
		a.focus = 0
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

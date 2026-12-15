package ide

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type fileHit struct {
	path, relative, excerpt string
	start, end              editor.Position
	digest                  [sha256.Size]byte
}

type fileResults struct {
	root, query  string
	hits         []fileHit
	files, index int
	stats        project.ScanStats
}

func (a *app) startFileSearch() {
	a.dialogState = dialogState{prompt: "findFiles", searchOptions: a.defaults}
	a.resolveSearch()
}

func (a *app) resolveSearch() {
	path := cmp.Or(a.workspacePath, a.target.Root, a.targetOrigin, a.current().discoveryPath(), ".")
	a.scan(func(ctx context.Context) listing {
		area, err := project.ResolveSearchArea(ctx, path, runner.Go)
		return listing{area: area, err: err}
	})
}

func (a *app) fileSearchKey(k *tcell.EventKey) bool {
	if k.Key() == tcell.KeyF5 {
		if a.files == nil {
			a.problem = "No previous results"
			return true
		}
		a.stopScan()
		a.dialogState = dialogState{prompt: "fileResults"}
		return true
	}
	switch k.Key() {
	case tcell.KeyEnter:
		if len(a.input) == 0 {
			a.problem = "Enter text to find"
			return true
		}
		if a.results != nil {
			a.pending = "findFiles"
			return true
		}
		if a.area.Root == "" {
			a.problem = ""
			a.pending = "findFiles"
			a.resolveSearch()
			return true
		}
		a.scanFiles()
		return true
	case tcell.KeyTab, tcell.KeyF4:
		return true
	}
	return false
}

func (a *app) scanFiles() {
	a.prompt = "scanning"
	a.pending = ""
	a.searchOptions.query = string(a.input)
	area, s := a.area, a.searchOptions
	var open []project.Source
	for _, d := range a.windows {
		if d.path != "" {
			open = append(open, project.Source{Path: d.path, Text: d.Text()})
		}
	}
	a.scan(func(ctx context.Context) listing {
		result, err := searchFiles(ctx, area, s, open)
		return listing{files: result, err: err}
	})
}

func searchFiles(ctx context.Context, area project.SearchArea, s search, open []project.Source) (*fileResults, error) {
	result := &fileResults{root: area.Root, query: s.query}
	matcher := editor.Literal(s.query, s.fold, s.whole)
	stats, err := area.ScanText(ctx, open, func(path, relative, text string) bool {
		found := false
		row := 0
		for line := range strings.SplitSeq(text, "\n") {
			if ctx.Err() != nil {
				return false
			}
			var digest [sha256.Size]byte
			var runes []rune
			for hit := range matcher.Matches(row, line) {
				if ctx.Err() != nil {
					return false
				}
				if len(result.hits) >= 1000 {
					return false
				}
				if !found {
					result.files++
					found = true
				}
				if runes == nil {
					runes = []rune(line)
					digest = sha256.Sum256([]byte(line))
				}
				excerpt := string(runes[max(0, hit.Start.Col-10):min(len(runes), hit.Start.Col+96)])
				result.hits = append(result.hits, fileHit{path, relative, excerpt, hit.Start, hit.End, digest})
			}
			row++
		}
		return true
	})
	slices.SortStableFunc(result.hits, func(x, y fileHit) int { return cmp.Compare(x.relative, y.relative) })
	result.stats = stats
	return result, err
}

func (a *app) fileListing(result listing) {
	if result.err != nil {
		a.pending = ""
		a.prompt = "findFiles"
		a.problem = pathError(result.err)
		return
	}
	if result.files == nil {
		a.area = result.area
		if a.pending == "findFiles" {
			a.scanFiles()
		}
		return
	}
	a.files = result.files
	a.rememberSearch(false)
	a.dialogState = dialogState{prompt: "fileResults", topic: a.topic}
}

func (a *app) fileResultsKey(k *tcell.EventKey) {
	r := a.files
	_, h := a.screen.Size()
	if k.Key() == tcell.KeyF11 {
		a.startFileSearch()
		return
	}
	if len(r.hits) == 0 {
		return
	}
	switch k.Key() {
	case tcell.KeyHome:
		r.index = 0
	case tcell.KeyEnd:
		r.index = len(r.hits) - 1
	case tcell.KeyUp:
		r.index--
	case tcell.KeyDown:
		r.index++
	case tcell.KeyPgUp:
		r.index -= h - 10
	case tcell.KeyPgDn:
		r.index += h - 10
	case tcell.KeyEnter:
		hit := &r.hits[r.index]
		a.problem = "Opening…"
		a.navigate(location{path: hit.path, line: hit.start.Row + 1, hit: hit})
		return
	}
	r.index = max(0, min(r.index, len(r.hits)-1))
	a.problem = ""
}

func (a *app) revealFileHit(n navigation, d *document, existing bool) {
	hit := n.hit
	if hit.start.Row >= d.Len() || sha256.Sum256([]byte(d.Line(hit.start.Row))) != hit.digest {
		a.problem = "Match changed • F11 to search again"
		a.status = ""
		return
	}
	if existing {
		a.raise(d)
	} else {
		a.addOpened(d)
		a.pruneHistory()
		a.recent = n.recent
	}
	d.ShowMatch(editor.Match{Start: hit.start, End: hit.end})
	a.dialogState = dialogState{}
	a.status = "F11 then F5 returns to results"
	a.view = ""
}

func (a *app) drawFileResults(w, h int) {
	r := a.files
	a.screen.HideCursor()
	st := a.palette[dialogText]
	width, rows := w-8, h-10
	a.box(2, 1, w-4, h-3, " Find in Files ", st, raisedFrame)
	a.put(4, 2, width, "Root: "+shortName(r.root, width-6), st)
	summary := fmt.Sprintf("%s • %d skipped", searchCount(len(r.hits), r.files, "match", "matches"), r.stats.Skipped)
	if r.stats.Truncated {
		summary = "Truncated • " + summary
	}
	a.put(4, 3, width, summary, st.Bold(true))
	a.put(4, 4, width, fmt.Sprintf("Find: %q", r.query), st)
	top := max(0, min(r.index-rows/2, len(r.hits)-rows))
	for i, hit := range r.hits[top:min(len(r.hits), top+rows)] {
		style, prefix := st, "  "
		if i+top == r.index {
			style, prefix = a.palette[selection], "› "
		}
		y := 5 + i
		a.fill(4, y, width, style)
		loc := fmt.Sprintf(":%d:%d", hit.start.Row+1, hit.start.Col+1)
		col := width / 2
		a.put(4, y, col, prefix+shortName(hit.relative, max(2, col-len(loc)-2))+loc, style)
		a.put(5+col, y, width-col-1, hit.excerpt, style)
		a.control(4, y, width, func() { a.interruptNavigation(); r.index = i + top; a.problem = "" })
	}
	a.put(4, h-4, width, a.problem, a.palette[diagnosticText].Bold(true))
}

package ide

import (
	"cmp"
	"context"
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

type fileHit struct {
	path, relative       string
	before, match, after string
	start, end           editor.Position
	digest               [sha256.Size]byte
}

type fileResults struct {
	labels       pathLabels
	root, query  string
	hits         []fileHit
	files, index int
	stats        project.ScanStats
}

func (a *app) startFileSearch() {
	// Mouse buttons can start another search before a result finishes loading.
	a.interruptNavigation()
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

func (a *app) previousResults() {
	a.stopScan()
	a.dialogState = dialogState{prompt: "fileResults"}
}

func (a *app) submitFileSearch() {
	a.formState = formState{}
	if len(a.input) == 0 {
		a.problem = "Enter text to find"
		return
	}
	if a.area.Root == "" || a.results != nil {
		a.pending = "findFiles"
		if a.results == nil {
			a.resolveSearch()
		}
		return
	}
	a.scanFiles()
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
	progress := make(chan int, 1)
	a.progress, a.scanned = progress, 0
	a.scan(func(ctx context.Context) listing {
		result, err := searchFiles(ctx, area, s, open, progress)
		return listing{files: result, err: err}
	})
}

func searchFiles(ctx context.Context, area project.SearchArea, s search, open []project.Source, progress chan<- int) (*fileResults, error) {
	result := &fileResults{root: area.Root, query: s.query}
	matcher := editor.Literal(s.query, s.fold, s.whole)
	last := time.Now()
	visited := 0
	stats, err := area.ScanText(ctx, open, func(path, relative, text string) bool {
		visited++
		if time.Since(last) >= 100*time.Millisecond {
			select {
			case progress <- visited:
			default:
			}
			last = time.Now()
		}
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
				start, end := hit.Start.Col, hit.End.Col
				match := string(runes[start:min(end, start+96)])
				if end-start > 96 {
					match += "…"
				}
				result.hits = append(result.hits, fileHit{
					path: path, relative: relative, start: hit.Start, end: hit.End, digest: digest,
					before: string(runes[max(0, start-10):start]), match: match,
					after: string(runes[end:min(len(runes), end+48)]),
				})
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
	a.progress = nil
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

func (a *app) resultsForm() form {
	r := a.files
	w, h := a.screen.Size()
	width := floatingWidth(w, 108)
	inner := formContent(width)
	summary := fmt.Sprintf("%s • %d skipped", searchCount(len(r.hits), r.files, "match", "matches"), r.stats.Skipped)
	if r.stats.Truncated {
		summary = "Truncated • " + summary
	}
	notice := a.problem
	if a.navigation != nil {
		notice = "Opening…"
	}
	f := form{formState: &a.formState, title: "Find in Files", width: width, notice: notice,
		lines: []string{"Root: " + shortName(r.root, inner-6), summary, queryLine(r.query, inner)}}
	f.list = &formList{index: &r.index, count: len(r.hits), page: listPage(h, 3, max(4, len(r.hits))), title: "Matches", empty: "No matches",
		selectRow: func(i int) { a.interruptNavigation(); a.focus, r.index, a.problem = 0, i, "" },
		row: func(i, width int) string {
			hit := r.hits[i]
			label := r.labels.label(i, len(r.hits), width/2, func(j int) (string, string, string) {
				h := r.hits[j]
				return "", h.relative, fmt.Sprintf(":%d:%d", h.start.Row+1, h.start.Col+1)
			})
			label += strings.Repeat(" ", max(1, width/2+1-widthOf(label)))
			return label + matchExcerpt(hit.before, hit.match, hit.after, width-widthOf(label))
		}}
	open := formButton{markedLabel("&Open"), func() {
		hit := &r.hits[r.index]
		a.problem = ""
		a.navigate(location{path: hit.path, line: hit.start.Row + 1, hit: hit})
	}}
	if len(r.hits) == 0 {
		open.run = nil
	}
	f.list.open = open.run
	f.buttons = []formButton{open, {markedLabel("New &search"), a.startFileSearch}, a.cancelButton()}
	f.extra = []hint{keyHint(tcell.KeyF11, "F11", "New search")}
	f.shortcut = func(key tcell.Key) bool {
		if key == tcell.KeyF11 {
			a.startFileSearch()
			return true
		}
		return false
	}
	return f
}

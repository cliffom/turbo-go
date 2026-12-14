package ide

import (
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

const testResults = "Test Results"

type testSelection struct {
	paths          project.TestPaths
	target         project.Target
	name, physical string
}

type testWindow struct {
	last                     testSelection
	result                   runner.TestResult
	progress                 string
	selected, offset, scroll int
	log                      bool
}

func (w *testWindow) current() runner.TestCase {
	if w.selected < 0 || w.selected >= len(w.result.Cases) {
		return runner.TestCase{}
	}
	return w.result.Cases[w.selected]
}

func (a *app) testDisabled(id string) string {
	switch id {
	case "results":
		if a.tests.result.Outcome == "" {
			return "Run tests first"
		}
	case "rerun":
		if a.tests.last.target.Dir == "" {
			return "Run tests first"
		}
	case "testCurrent", "testPackage":
		if id == "testCurrent" && a.view == testResults {
			if a.tests.log || a.tests.current().Name == "" {
				return "Select a named test result"
			}
			// A slash can be part of a single t.Run name. Go will
			// also execute rows matching a shorter path prefix.
			name := a.tests.current().Name
			if strings.Contains(name, "/") {
				if a.tests.result.CasesOmitted {
					return "Incomplete results, run the parent from source"
				}
				for i, c := range a.tests.result.Cases {
					if i == a.tests.selected || !strings.Contains(c.Name, "/") {
						continue
					}
					// One execution can have both assertion and panic rows.
					if strings.HasPrefix(c.Name, name+"/") || strings.HasPrefix(name, c.Name+"/") {
						return "ambiguous subtest path, run the parent"
					}
				}
			}
			return ""
		}
		path := a.current().sourcePath()
		if !project.SourceCandidate(path) {
			return "Open a named Go file first"
		}
		if id == "testCurrent" && !strings.HasSuffix(strings.ToLower(path), "_test.go") {
			return "Select a result or open a _test.go file"
		}
	}
	return ""
}

// All input for a run is frozen on the event loop. A result selection
// refers to the tested package even after a jump into another package.
type testPlan struct {
	testSelection
	path, origin, text string
	line               int
	sources            []project.Source
}

func (a *app) planTests(id string) testPlan {
	d := a.current()
	p := testPlan{sources: a.sourceSnapshots(true)}
	switch {
	case id == "rerun":
		p.testSelection = a.tests.last
	case id == "testCurrent" && a.view == testResults:
		p.testSelection = a.tests.last
		p.name = a.tests.current().Name
	default:
		p.path, p.origin = d.path, d.logical
		if id == "testCurrent" {
			p.text, p.line = d.Text(), d.Row()+1
		}
	}
	return p
}

func (p *testPlan) prepare(ctx context.Context) (preparation, error) {
	path := p.path
	// A logical path chooses the package. Guard both the original
	// document and subsequent selections against redirected links.
	if p.target.Dir != "" {
		dir, err := filepath.EvalSymlinks(p.target.Dir)
		if err != nil || dir != p.physical {
			return preparation{}, errors.New("test package changed, select it again")
		}
		if err := p.paths.Check(ctx); err != nil {
			return preparation{}, err
		}
	} else {
		var err error
		path, err = project.VerifySourcePath(p.path, p.origin)
		if err != nil {
			return preparation{}, err
		}
	}
	if p.line > 0 {
		name, err := project.TestAt(path, p.text, p.line)
		if err != nil {
			return preparation{}, err
		}
		p.name = name
	}
	t, saved, err := project.PrepareTests(ctx, path, p.target, p.sources, runner.Go)
	// The same document may also be compiled into a dependency under
	// a non-test filename. Only the selected package determines eligibility.
	entry := filepath.Join(t.Dir, filepath.Base(path))
	if err == nil && p.line > 0 && !slices.ContainsFunc(saved.TestFiles, func(file string) bool { return project.SamePath(file, entry) }) {
		err = errors.New("test file excluded from this package or build")
	}
	if err == nil && p.name != "" {
		err = saved.CheckTestName(ctx, p.name)
	}
	if err == nil {
		p.paths = saved.TestPaths
		p.target = t
		p.physical, err = filepath.EvalSymlinks(t.Dir)
	}
	return preparation{target: t, Preparation: saved}, err
}

type testUpdate struct {
	owner     *job
	selection testSelection
	progress  string
	result    runner.TestResult
}

func (a *app) startTests(id string) {
	plan := a.planTests(id)
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{action: "tests", cancel: cancel, finished: make(chan struct{}), preparing: true}
	a.job = j
	a.tests = testWindow{last: plan.testSelection, progress: "Preparing package…"}
	a.view, a.status = testResults, "Checking test package…"
	send := func(u update) {
		u.tests.owner = j
		select {
		case a.updates <- u:
		case <-a.quit:
		}
	}
	go func() {
		defer close(j.finished)
		defer cancel()
		prep, err := plan.prepare(ctx)
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		selection := plan.testSelection
		send(update{prepared: &prep, err: err, done: err != nil, tests: &testUpdate{selection: selection}})
		if err != nil {
			return
		}
		req := runner.TestRequest{Dir: prep.target.Dir, Env: prep.target.Env(), Name: plan.name, Single: plan.name != ""}
		var next time.Time
		result := req.Run(ctx, func(e runner.TestEvent) {
			if e.Action != "run" || time.Now().Before(next) {
				return
			}
			next = time.Now().Add(80 * time.Millisecond)
			select {
			case a.updates <- update{tests: &testUpdate{owner: j, progress: e.Test}}:
			default:
			}
		})
		send(update{done: true, tests: &testUpdate{result: result}})
	}()
}

func (a *app) testUpdate(u update) {
	j := a.job
	if j == nil || j != u.tests.owner {
		return
	}
	w := &a.tests
	if p := u.prepared; p != nil {
		j.preparing = false
		for _, path := range p.Saved {
			if d := a.exactPath(path); d != nil {
				d.saved.Text = d.Text()
				a.lang.diskChanged(path)
			}
		}
		if u.err == nil && !j.stopping {
			w.last = u.tests.selection
			w.progress = "Testing " + p.target.Label()
			a.status = "Running tests…"
		}
	}
	if !u.done {
		if !j.stopping && u.tests.progress != "" {
			w.progress = u.tests.progress
		}
		return
	}
	<-j.finished
	a.job = nil
	w.progress = ""
	w.result = u.tests.result
	switch {
	case j.stopping || errors.Is(u.err, context.Canceled):
		w.result.Outcome = runner.Canceled
	case u.err != nil:
		w.result = runner.TestResult{Outcome: runner.RunnerFailed, Problem: u.err.Error()}
	}
	for i, c := range w.result.Cases {
		if c.Outcome != runner.Passed && c.Outcome != runner.Skipped {
			w.selected = i
			break
		}
	}
	a.status = "Tests • " + string(w.result.Outcome)
	if j.exitAfterStop {
		a.beginBatch("exit", "")
		return
	}
	if p := u.prepared; p != nil && p.Conflict != "" && w.result.Outcome != runner.Canceled {
		w.result.Problem = fmt.Sprintf("Cannot save %s\n%s\nUse File to reload, save a copy or Save As.", filepath.Base(p.Conflict), w.result.Problem)
	}
}

func (a *app) gotoTest() {
	c := a.tests.current()
	if c.File == "" || c.Line < 1 {
		a.status = "No source location for this result"
		return
	}
	path := project.LocationPath(a.tests.last.target.Dir, c.File)
	// A directory or file link may have changed since the run. Refuse
	// navigation if the same name now leads to a different document.
	expected := a.tests.last.paths.Destination(path)
	a.navigate(location{path: path, expected: expected, line: c.Line, byteCol: max(1, c.Column), status: fmt.Sprintf("%s • %s:%d", c.Name, filepath.Base(path), c.Line)})
}

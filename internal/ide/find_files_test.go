package ide

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func waitFileSearch(t *testing.T, a *app) {
	t.Helper()
	for a.results != nil {
		select {
		case r := <-a.results:
			a.applyListing(r)
		case <-time.After(10 * time.Second):
			t.Fatal("search timed out")
		}
	}
}

func TestFindFiles(t *testing.T) {
	isolateState(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "go.work", "go 1.22\nuse (\n ./a\n ./b\n)\n")
	for _, name := range []string{"a", "b"} {
		writeFixture(t, root, name+"/go.mod", "module test.local/"+name+"\ngo 1.22\n")
	}
	one := writeFixture(t, root, "a/main.go", "nothing")
	two := writeFixture(t, root, "b/main.go", "\t東京 K\r\n")
	three := writeFixture(t, root, "a/notes.txt", "k")
	writeFixture(t, root, ".gitignore", "/a/output/\n*.log\n/b/main.go\n")
	writeFixture(t, root, "b/.gitignore", "!main.go\n")
	output := writeFixture(t, root, "a/output/main.go", "k")
	writeFixture(t, root, "b/debug.log", "k")
	writeFixture(t, root, "a/bin", "\x00k")
	writeFixture(t, root, "a/vendor/hide", "k")
	writeFixture(t, root, "a/.private", "k")
	writeFixture(t, root, "ignored", "k")
	if err := os.Symlink(root, filepath.Join(root, "a/loop")); err != nil {
		t.Fatal(err)
	}
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		a.workspacePath = root
		a.target = project.Target{Dir: filepath.Dir(one)}
		target := a.target
		a.items = []string{"build"}
		a.useProblems = true
		a.add(newDocument(output, "k edited"))
		d := newDocument(one, "nothing")
		d.Insert("k ko ")
		a.add(d)
		hidden := newDocument(three, "k")
		hidden.ReplaceText("gone")
		a.add(hidden)
		press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
		typeText(a, "i")
		waitFileSearch(t, a)
		if !strings.Contains(screenText(a), "Root:") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "ow", tcell.KeyCtrlP, "t")
		typeText(a, "k")
		press(a, tcell.KeyEnter)
		late := a.results
		press(a, tcell.KeyEsc)
		if late == nil || a.results != nil || a.files != nil {
			t.Fatal("scan not cancelled")
		}
		press(a, tcell.KeyCtrlQ, "i", tcell.KeyCtrlP, "oc", tcell.KeyCtrlP, "t", tcell.KeyCtrlP, "ow", tcell.KeyCtrlP, "t")
		typeText(a, "k")
		press(a, tcell.KeyEnter)
		waitFileSearch(t, a)
		<-late
		if s := screenText(a); !strings.Contains(s, "2 matches in 2 files • 1 skipped") || !strings.Contains(s, "a/main.go:1:1") || !strings.Contains(s, "b/main.go:1:5") {
			t.Fatal(s)
		}
		press(a, tcell.KeyCtrlP, "?", tcell.KeyEsc, tcell.KeyEnter)
		if a.current() != d || d.Col() != 0 || !d.dirty() {
			t.Fatal(screenText(a))
		}
		d.Insert("new")
		press(a, tcell.KeyCtrlQ, "i", tcell.KeyTab, "p", tcell.KeyEnter)
		if !strings.Contains(a.problem, "changed") || a.current() != d {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyDown, tcell.KeyEnter)
		select {
		case n := <-a.navigation:
			a.showLocation(n)
		case <-time.After(5 * time.Second):
			t.Fatal("open timed out")
		}
		if a.current().path != two || a.current().Col() != 4 || a.target != target || !a.useProblems || a.items[0] != "build" || a.current().saved.Endings != project.CRLF {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlQ, "i", tcell.KeyTab, "p")
		if a.files.index != 1 {
			t.Fatal("lost result selection")
		}
		press(a, tcell.KeyEsc)
		checkFile(t, one, "nothing")
		checkFile(t, three, "k")
	}
}

func TestFindFileLimits(t *testing.T) {
	isolateState(t)
	for _, module := range []bool{false, true} {
		root, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		if module {
			writeFixture(t, root, "go.mod", "module test.local/app\ngo 1.22\n")
		}
		path := writeFixture(t, root, "test.txt", strings.Repeat("x", 1001))
		area, err := project.ResolveSearchArea(t.Context(), path, runner.Go)
		if err != nil || area.Root != root {
			t.Fatal(area, err)
		}
		r, err := searchFiles(t.Context(), area, search{query: "x"}, nil, nil)
		if err != nil || len(r.hits) != 1000 || !r.stats.Truncated {
			t.Fatal(len(r.hits), r.stats, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := searchFiles(ctx, area, search{query: "x"}, nil, nil); err == nil {
			t.Fatal("ignored cancel")
		}
	}
}

func TestFindFilesSingular(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.files = &fileResults{root: "module", query: "count", hits: []fileHit{{relative: "main.go", match: "count"}}, files: 1}
	a.prompt = "fileResults"
	if s := screenText(a); !strings.Contains(s, "1 match in 1 file • 0 skipped") {
		t.Fatal(s)
	}
}

func TestFindFilesChangedPath(t *testing.T) {
	for _, change := range []string{"symlink", "oversize"} {
		t.Run(change, func(t *testing.T) {
			isolateState(t)
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			path := writeFixture(t, root, "file", "match\n")
			a := setup(t, 80, 25)
			a.workspacePath = root
			d := newDocument("other", "draft")
			a.add(d)
			press(a, tcell.KeyCtrlQ, "i")
			typeText(a, "match")
			press(a, tcell.KeyEnter)
			waitFileSearch(t, a)
			if a.files == nil || len(a.files.hits) != 1 {
				t.Fatal(screenText(a))
			}
			if change == "symlink" {
				dest := writeFixture(t, t.TempDir(), "other", "match\n")
				if err := os.Rename(path, path+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(dest, path); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFixture(t, root, "file", "match\n"+strings.Repeat("x", 2<<20))
			}
			press(a, tcell.KeyEnter)
			select {
			case n := <-a.navigation:
				a.showLocation(n)
			case <-time.After(5 * time.Second):
				t.Fatal("open timed out")
			}
			if a.current() != d || a.prompt != "fileResults" || a.problem == "" {
				t.Fatalf("opened %q, prompt %q, problem %q", a.current().path, a.prompt, a.problem)
			}
		})
	}
}

func TestFindFilesRemovedLaunchFile(t *testing.T) {
	isolateState(t)
	path := writeFixture(t, t.TempDir(), "main.go", "package main\n")
	a := setup(t, 80, 25)
	if err := a.applyStartup(loadStartup(t.Context(), path, true)); err != nil {
		t.Fatal(err)
	}
	a.stopDiscovery()
	d := a.current()
	d.Insert("// unsaved\n")
	if err := os.Rename(path, path+".old"); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlQ, "i")
	typeText(a, "unsaved")
	press(a, tcell.KeyEnter)
	waitFileSearch(t, a)
	if a.files == nil || len(a.files.hits) != 1 || a.files.hits[0].path != d.path {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	if a.current() != d || !d.dirty() || d.Col() != 3 {
		t.Fatal(screenText(a))
	}
}

func TestFindFilesHelpDuringScan(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.workspacePath = t.TempDir()
	writeFixture(t, a.workspacePath, "file", "needle")
	press(a, tcell.KeyCtrlQ, "i")
	waitFileSearch(t, a)
	typeText(a, "needle")
	press(a, tcell.KeyEnter, tcell.KeyCtrlP, "?")
	waitFileSearch(t, a)
	if a.topic == nil {
		t.Fatal("scan closed help")
	}
	press(a, tcell.KeyEsc, tcell.KeyEnter)
	if a.navigation == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?")
	if a.topic == nil || a.navigation != nil || a.problem != "" {
		t.Fatal("opening a result can interrupt help")
	}
	press(a, tcell.KeyEsc)
	if a.prompt != "fileResults" {
		t.Fatal(screenText(a))
	}
}

func TestNewSearchSupersedesOpeningMatch(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/test\ngo 1.22\n")
	writeFixture(t, root, "a.txt", "demo demo")
	for _, mouseFirst := range []bool{true, false} {
		a := setup(t, 80, 25)
		a.workspacePath = root
		press(a, tcell.KeyCtrlQ, "i")
		typeText(a, "demo")
		press(a, tcell.KeyEnter)
		waitFileSearch(t, a)
		if s := screenText(a); !strings.Contains(s, "[demo] demo") || !strings.Contains(s, "demo [demo]") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEnter)
		old := a.navigation
		if old == nil {
			t.Fatal(screenText(a))
		}
		if !mouseFirst {
			<-old
		}
		clickModalText(t, a, "New search")
		if a.prompt != "findFiles" || a.navigation != nil {
			t.Fatal("old load can still replace the new search")
		}
		if mouseFirst {
			<-old
		}
		waitFileSearch(t, a)
		if a.prompt != "findFiles" || a.area.Root == "" {
			t.Fatal(screenText(a))
		}
	}
}

func TestFindFilesExternalIgnore(t *testing.T) {
	isolateState(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	workspace := filepath.Join(root, "workspace")
	writeFixture(t, workspace, "go.work", "go 1.22\nuse ../member\n")
	writeFixture(t, workspace, ".gitignore", "*.go\n")
	writeFixture(t, root, "member/go.mod", "module test.local/member\ngo 1.22\n")
	writeFixture(t, root, "member/.gitignore", "*.log\n")
	want := writeFixture(t, root, "member/main.go", "needle")
	ignored := writeFixture(t, root, "member/debug.log", "needle")
	area, err := project.ResolveSearchArea(t.Context(), workspace, runner.Go)
	if err != nil {
		t.Fatal(err)
	}
	results, err := searchFiles(t.Context(), area, search{query: "needle"}, []project.Source{{Path: ignored, Text: "needle edited"}}, nil)
	if err != nil || len(results.hits) != 1 || results.hits[0].path != want {
		t.Fatal(results, err)
	}
}

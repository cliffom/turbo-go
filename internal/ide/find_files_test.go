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
		d := newDocument(one, "nothing")
		d.Insert("k ko ")
		a.add(d)
		hidden := newDocument(three, "k")
		hidden.ReplaceText("gone")
		a.add(hidden)
		press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight)
		typeText(a, "i")
		waitFileSearch(t, a)
		if !strings.Contains(screenText(a), "Root:") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyF2, tcell.KeyF3)
		typeText(a, "k")
		press(a, tcell.KeyEnter)
		late := a.results
		press(a, tcell.KeyEsc)
		if late == nil || a.results != nil || a.files != nil {
			t.Fatal("scan not cancelled")
		}
		press(a, tcell.KeyF11, tcell.KeyF2, tcell.KeyF3)
		typeText(a, "k")
		press(a, tcell.KeyEnter)
		waitFileSearch(t, a)
		<-late
		if s := screenText(a); !strings.Contains(s, "2 matches in 2 files • 1 skipped") || !strings.Contains(s, "a/main.go:1:1") || !strings.Contains(s, "b/main.go:1:5") {
			t.Fatal(s)
		}
		press(a, tcell.KeyF1, tcell.KeyEsc, tcell.KeyEnter)
		if a.current() != d || d.Col() != 0 || !d.dirty() {
			t.Fatal(screenText(a))
		}
		d.Insert("new")
		press(a, tcell.KeyF11, tcell.KeyF5, tcell.KeyEnter)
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
		press(a, tcell.KeyF11, tcell.KeyF5)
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
		r, err := searchFiles(t.Context(), area, search{query: "x"}, nil)
		if err != nil || len(r.hits) != 1000 || !r.stats.Truncated {
			t.Fatal(len(r.hits), r.stats, err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if _, err := searchFiles(ctx, area, search{query: "x"}, nil); err == nil {
			t.Fatal("ignored cancel")
		}
	}
}

func TestFindFilesSingular(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.files = &fileResults{root: "module", query: "count", hits: []fileHit{{relative: "main.go", excerpt: "count"}}, files: 1}
	a.prompt = "fileResults"
	if s := screenText(a); !strings.Contains(s, "1 match in 1 file • 0 skipped") {
		t.Fatal(s)
	}
}

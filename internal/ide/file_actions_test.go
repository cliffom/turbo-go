package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func submitName(a *app, key any, name string) {
	if path, ok := key.(string); ok {
		press(a, tcell.KeyCtrlP, path)
	} else {
		press(a, key)
	}
	typeText(a, name)
	press(a, tcell.KeyEnter)
}

func checkFile(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("%s: got %q, %v, want %q", path, data, err, want)
	}
}

func TestNewFileDrafts(t *testing.T) {
	isolateState(t)
	dir := t.TempDir()
	t.Chdir(dir)
	a := setup(t, 80, 25)
	press(a, "first", tcell.KeyCtrlN)
	if a.prompt != "" || len(a.windows) != 2 || a.current().path != "" || a.current().dirty() || a.current().Text() != "" {
		t.Fatal(screenText(a))
	}
	first, second := a.windows[0], a.current()
	if first.Text() != "first" || first.name() == second.name() {
		t.Fatal(screenText(a))
	}
	press(a, "second", tcell.KeyCtrlS, "wrong.go", tcell.KeyEsc)
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	press(a, tcell.KeyCtrlP, "fl")
	if a.prompt != "save" || a.dialogDocument() != first {
		t.Fatal(screenText(a))
	}
	press(a, "one.go", tcell.KeyEnter)
	if a.prompt != "save" || a.dialogDocument() != second || len(a.input) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, "two.go", tcell.KeyEnter)
	checkFile(t, filepath.Join(dir, "one.go"), "first")
	checkFile(t, filepath.Join(dir, "two.go"), "second")
	if first.dirty() || second.dirty() || a.current() != second {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fn")
	if a.prompt != "new" || !strings.Contains(screenText(a), "New Project") {
		t.Fatal(screenText(a))
	}
}

func TestSaveDirectoryDraft(t *testing.T) {
	isolateState(t)
	t.Chdir(t.TempDir())
	dir := filepath.Join(t.TempDir(), "empty")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	a := launch(t, dir, false, 132, 43)
	requireBlankEditor(t, a)
	const draft = "package greeting"
	press(a, draft)
	clickHint(t, a, "Ctrl+S Save")
	if a.prompt != "save" || len(a.input) != 0 || !strings.Contains(screenText(a), "Choose a file name") {
		t.Fatal(screenText(a))
	}
	press(a, "wrong.go", tcell.KeyEsc)
	if !a.current().dirty() || a.current().Text() != draft {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlS, "greeting.go", tcell.KeyEnter)
	if a.prompt != "" || a.current().name() != "greeting.go" || a.current().dirty() {
		t.Fatal(screenText(a))
	}
	checkFile(t, filepath.Join(dir, "greeting.go"), draft)
	press(a, "s", tcell.KeyCtrlS)
	checkFile(t, filepath.Join(dir, "greeting.go"), draft+"s")
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestNewFileAndSaveAs(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/sibling\n")
	writeFixture(t, root, "main.go", "package main\nfunc main(){ println(value) }\n")
	a := launch(t, filepath.Join(root, "main.go"), false, 80, 25)
	waitDiscovery(t, a)
	main, target := a.current(), a.target
	press(a, tcell.KeyCtrlP, "ff")
	if a.prompt != "" || a.current().path != "" || len(a.windows) != 2 || target.Dir == "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlS, "wrong.go", tcell.KeyEsc, tcell.KeyCtrlW)
	if a.current() != main || len(a.windows) != 1 || a.target != target {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlN)
	submitName(a, tcell.KeyCtrlS, "helper.go")
	d := a.current()
	if d == main || d.Text() != "" || d.dirty() || len(a.windows) != 2 || d.path != filepath.Join(filepath.Dir(main.path), "helper.go") {
		t.Fatal(screenText(a))
	}
	typeText(a, "package main")
	press(a, tcell.KeyEnter)
	typeText(a, "const value = 42")
	src := d.Text()
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "42\n" || a.current() != d || d.dirty() {
		t.Fatal(screenText(a), a.items)
	}
	original := d.path
	press(a, tcell.KeyEsc, tcell.KeyCtrlK, "t")
	typeText(a, "0")
	col := d.Col()
	for _, name := range []string{"go.mod", "main.go", "missing/name.go"} {
		submitName(a, "fa", name)
		if a.prompt != "save" || a.problem == "" || !d.dirty() || d.path != original {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	_, caseErr := os.Stat(filepath.Join(root, "MAIN.GO"))
	if err := os.Remove(main.path); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"fa", "fc"} {
		submitName(a, key, "main.go")
		if !strings.Contains(a.problem, "already open") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	if caseErr == nil {
		submitName(a, "fa", "MAIN.GO")
		if _, err := os.Stat(main.path); !os.IsNotExist(err) || !strings.Contains(a.problem, "already open") || d.path != original {
			t.Fatal(screenText(a), err)
		}
		press(a, tcell.KeyEsc)
	}
	submitName(a, "fa", "backup.txt")
	if d != a.current() || d.name() != "backup.txt" || d.dirty() || !d.Marked(2) || d.Col() != col || a.target != target || a.windows[0] != main {
		t.Fatal(screenText(a))
	}
	checkFile(t, original, src)
	checkFile(t, filepath.Join(root, "backup.txt"), src+"0")
	press(a, tcell.KeyCtrlZ)
	if !d.dirty() || d.Text() != src || !d.Marked(2) {
		t.Fatal(screenText(a))
	}
}

func TestRecoverConflict(t *testing.T) {
	for _, key := range []any{tcell.KeyCtrlS, "fl", tcell.KeyCtrlB, tcell.KeyCtrlR} {
		t.Run(fmt.Sprint(key), func(t *testing.T) {
			isolateState(t)
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/conflict\n")
			path := writeFixture(t, root, "main.go", "package main\nfunc main(){}\n")
			a := launch(t, path, false, 80, 25)
			waitDiscovery(t, a)
			d, target := a.current(), a.target
			other := openPath(t, a, fixture(t, root, "other.go"))
			a.setBookmark(2)
			press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyEsc, tcell.KeyDown, tcell.KeyCtrlK, "t", tcell.KeyEnd)
			a.setBookmark(7)
			press(a, tcell.KeyCtrlP, "fd")
			checkSlot(t, a, 7, d, 2)
			typeText(a, " // draft")
			draft := d.Text()
			const external = "package main"
			writeFixture(t, root, "main.go", external)
			if key != tcell.KeyCtrlS {
				press(a, tcell.KeyCtrlQ, tcell.KeyDown)
			}
			if path, ok := key.(string); ok {
				press(a, tcell.KeyCtrlP, path)
			} else {
				press(a, key)
			}
			wait(t, a)
			if a.current() != d || a.failedPath != d.path || !strings.Contains(screenText(a), "Save a Copy") || !strings.Contains(screenText(a), "changed on disk") {
				t.Fatal(screenText(a), a.items)
			}
			press(a, tcell.KeyCtrlP, "fd", tcell.KeyEsc)
			checkSlot(t, a, 7, d, 2)
			if a.view != "Messages" || d.Text() != draft || !d.dirty() {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "fd")
			typeText(a, "cother.go")
			press(a, tcell.KeyEnter)
			if a.prompt != "copy" || a.problem == "" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlU)
			typeText(a, "copy.txt")
			press(a, tcell.KeyEnter)
			checkFile(t, filepath.Join(root, "copy.txt"), draft)
			checkFile(t, path, external)
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			press(a, tcell.KeyCtrlP, "fd")
			typeText(a, "r")
			if !strings.Contains(screenText(a), "Cannot reload") || d.Text() != draft || !d.dirty() || !d.Marked(2) {
				t.Fatal(screenText(a))
			}
			checkSlot(t, a, 7, d, 2)
			if err := os.Symlink(other.path, path); err != nil {
				t.Fatal(err)
			}
			press(a, tcell.KeyCtrlP, "fd")
			typeText(a, "r")
			if !strings.Contains(screenText(a), "regular file") || d.Text() != draft || !d.dirty() {
				t.Fatal(screenText(a))
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			writeFixture(t, root, "main.go", external)
			press(a, tcell.KeyCtrlP, "fd")
			typeText(a, "r")
			checkSlot(t, a, 7, nil, 0)
			checkSlot(t, a, 2, other, 1)
			if !strings.Contains(screenText(a), "Reloaded • bookmark 7 cleared • breakpoints cleared") {
				t.Fatal(screenText(a))
			}
			if d.Text() != external || d.dirty() || d.Row() != 0 || len(d.Breakpoints()) != 0 || a.current() != d || a.windows[1] != other || other.dirty() || a.target != target || a.job != nil || a.batch != nil || a.output != "" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlZ)
			checkSlot(t, a, 7, d, 2)
			if d.Text() != draft || !d.dirty() || !d.Marked(2) {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlY)
			checkSlot(t, a, 7, nil, 0)
			checkSlot(t, a, 2, other, 1)
			writeFixture(t, root, "main.go", draft)
			press(a, tcell.KeyCtrlP, "fd")
			if d.Text() != draft || d.dirty() || a.prompt != "" {
				t.Fatal(screenText(a))
			}
		})
	}
}

func finishSwitch(t *testing.T, a *app) {
	t.Helper()
	if !a.switching {
		t.Fatal(screenText(a))
	}
	select {
	case r := <-a.startup:
		if err := a.applyStartup(r); err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("workspace switch timed out")
	}
}

func TestSwitchWorkspaces(t *testing.T) {
	isolateState(t)
	root, other := commandsFixture(t), t.TempDir()
	writeFixture(t, other, "go.mod", "module example.org/other\n")
	writeFixture(t, other, "main.go", "package main\nfunc main(){ println(123) }\n")
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	d := openPath(t, a, filepath.Join(root, "shared/value.go"))
	press(a, tcell.KeyCtrlP, "wt", tcell.KeyDown)
	a.output = "previous"
	a.messages("old error")
	submitName(a, "fw", other)
	a.inputEvent(tcell.NewEventPaste(true))
	finishSwitch(t, a)
	a.inputEvent(tcell.NewEventKey(tcell.KeyCtrlQ, 0, 0))
	a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'z', 0))
	a.inputEvent(tcell.NewEventPaste(false))
	waitDiscovery(t, a)
	if a.exiting || a.current().dirty() || len(a.windows) != 1 || a.current().name() != "main.go" || a.tiled || len(a.items) != 0 || a.output != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR, tcell.KeyCtrlP, "fw", tcell.KeyCtrlP, "fp")
	wait(t, a)
	if a.output != "123\n" || a.switching || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyEnd)
	col := a.current().Col()
	submitName(a, "fw", root)
	finishSwitch(t, a)
	waitDiscovery(t, a)
	if len(a.windows) != 2 || a.current().path != d.path || a.current().Row() != 1 || !a.tiled || a.target.Label() != "./cmd/two" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "two 42\n" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fp")
	finishSwitch(t, a)
	if a.current().path != "" || a.target.Dir != "" || a.discovery != nil || a.output != "" || a.view != "" || len(a.windows) != 1 {
		t.Fatal(screenText(a))
	}
	exitSession(t, a)
	b := restoreWorkspace(t, other, 40, 14)
	if b.current().Col() != col || b.tiled || len(b.windows) != 1 {
		t.Fatal(screenText(b))
	}
	press(b, tcell.KeyCtrlP, tcell.KeyEnter, tcell.KeyEnd)
	click(b, 5, 9)
	if b.prompt != "openWorkspace" {
		t.Fatal(screenText(b))
	}
	typeText(b, root)
	press(b, tcell.KeyEnter)
	finishSwitch(t, b)
	waitDiscovery(t, b)
	if !b.tiled || b.current().path != d.path || b.target.Label() != "./cmd/two" {
		t.Fatal(screenText(b))
	}
}

func TestSwitchKeepsDraftsOnFailure(t *testing.T) {
	isolateState(t)
	root, other := commandsFixture(t), commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	first := a.current()
	first.Insert("draft")
	last := openPath(t, a, filepath.Join(root, "shared/value.go"))
	last.Insert("second")
	checkDrafts := func() {
		t.Helper()
		if a.current() != last || !first.dirty() || !last.dirty() || a.switching || a.batch != nil || a.prompt != "" {
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyCtrlP, "fp")
	typeText(a, "d")
	press(a, tcell.KeyEsc)
	checkDrafts()
	for _, path := range []string{filepath.Join(root, "missing"), root} {
		submitName(a, "fw", path)
		typeText(a, "dd")
		finishSwitch(t, a)
		checkDrafts()
		if a.view != "Messages" {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	writeFixture(t, root, "shared/value.go", "external")
	submitName(a, "fw", other)
	typeText(a, "ds")
	checkDrafts()
	if a.failedPath != last.path {
		t.Fatal(screenText(a))
	}
	concurrent := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, concurrent)
	exitSession(t, concurrent)
	submitName(a, "fw", other)
	typeText(a, "dd")
	finishSwitch(t, a)
	checkDrafts()
	if !strings.Contains(screenText(a), "another instance") {
		t.Fatal(screenText(a))
	}
}

func TestSwitchCancelAfterSave(t *testing.T) {
	isolateState(t)
	root, other := commandsFixture(t), commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	d := a.current()
	typeText(a, "draft")
	submitName(a, "fw", other)
	typeText(a, "d")
	select {
	case r := <-a.startup:
		if r.err != nil {
			t.Fatal(r.err)
		}
		// Deliver Esc after the worker finishes but before the result is applied.
		press(a, tcell.KeyEsc)
		if err := a.applyStartup(r); err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("switch timed out")
	}
	if a.current() != d || !d.dirty() || a.switching || a.view != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyEnd)
	submitName(a, "fw", other)
	typeText(a, "d")
	finishSwitch(t, a)
	if a.view != "" || a.current() == d {
		t.Fatal(screenText(a))
	}
}

func TestSwitchDuringScratchStartup(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	a.beginStartup(t.Context(), "", false)
	d := openPath(t, a, fixture(t, t.TempDir(), "early.go"))
	submitName(a, "fw", root)
	finishSwitch(t, a)
	if a.view != "" {
		t.Fatal(screenText(a))
	}
	b := launch(t, "", false, 80, 25)
	for _, item := range b.recent {
		if item.Path == d.path {
			return
		}
	}
	t.Fatal("lost scratch history", b.recent)
}

// Block the second package's commit after the first document is saved.
// A worker must report completed writes even when it is stopped in the lock wait.
func TestContendedBuildSave(t *testing.T) {
	for _, tc := range []struct {
		name           string
		key, interrupt tcell.Key
	}{
		{"build conflict", tcell.KeyCtrlB, 0},
		{"run conflict", tcell.KeyCtrlR, 0},
		{"permissions", tcell.KeyCtrlR, 0},
		{"stop", tcell.KeyCtrlR, tcell.KeyCtrlC},
		{"exit", tcell.KeyCtrlR, tcell.KeyCtrlQ},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			// Open a known file so the bracket tests staging, independent of entry discovery.
			root := filepath.Join(t.TempDir(), "demo[")
			writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
			entry := writeFixture(t, root, "main.go", "package main\nimport \"example.org/demo/lib\"\nfunc main(){println(lib.N)}\n")
			const base = "package lib\nconst N = 1\n"
			path := writeFixture(t, root, "lib/value.go", base)
			a := launch(t, entry, false, 80, 25)
			waitDiscovery(t, a)
			main := a.current()
			main.Insert("// first\n")
			lib := openPath(t, a, path)
			lib.Insert("// second\n")
			draft := lib.Text()
			lock, err := os.Open(filepath.Dir(path))
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = lock.Close() }()
			if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
				t.Fatal(err)
			}
			press(a, tc.key)
			deadline := time.Now().Add(10 * time.Second)
			for {
				files, err := os.ReadDir(filepath.Dir(path))
				if err != nil || time.Now().After(deadline) {
					t.Fatal("second save never staged", err, screenText(a))
				}
				if slices.ContainsFunc(files, func(file os.DirEntry) bool {
					return strings.HasPrefix(file.Name(), ".tgo-")
				}) {
					break
				}
				time.Sleep(time.Millisecond)
			}
			want, reason := base, "changed on disk"
			if tc.interrupt != 0 {
				press(a, tc.interrupt)
				if tc.interrupt == tcell.KeyCtrlQ {
					typeText(a, "q")
				}
			} else {
				if tc.name == "permissions" {
					reason = "read-only"
					if err := os.Chmod(path, 0444); err != nil {
						t.Fatal(err)
					}
				} else {
					want = "package lib\nconst N = 2\n"
					writeFixture(t, root, "lib/value.go", want)
				}
				if err := lock.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if tc.interrupt != 0 {
				select {
				case <-a.job.finished:
				case <-time.After(time.Second):
					t.Fatal("canceled save waited for the lock timeout")
				}
			}
			wait(t, a)
			checkFile(t, main.path, main.Text())
			checkFile(t, path, want)
			if main.dirty() || !lib.dirty() || lib.Text() != draft || !lib.CanUndo() || a.job != nil || a.output != "" {
				t.Fatal(screenText(a))
			}
			if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
				t.Fatal("staging file left behind", files, err)
			}
			switch tc.interrupt {
			case tcell.KeyCtrlQ:
				if a.prompt != "discard" || a.dialogDocument() != lib {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc)
			case tcell.KeyCtrlC:
				if a.status != "Stopped" || !a.editable() {
					t.Fatal(screenText(a))
				}
			default:
				if a.failedPath != lib.path || !strings.Contains(screenText(a), reason) {
					t.Fatal(screenText(a), a.items)
				}
				return
			}
			if err := lock.Close(); err != nil {
				t.Fatal(err)
			}
			press(a, tcell.KeyCtrlS)
			checkFile(t, path, draft)
			if lib.dirty() {
				t.Fatal(screenText(a))
			}
		})
	}
}

func TestLiteralPathSpaces(t *testing.T) {
	for _, route := range []string{"fc", "fa", "ff"} {
		t.Run(route, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			dir := t.TempDir()
			openPath(t, a, fixture(t, dir, "sibling.go"))
			openPath(t, a, fixture(t, dir, "main.go"))
			existing := fixture(t, dir, "copy.go")
			for _, name := range []string{" copy.go", filepath.Join(dir, "copy.go ")} {
				path := name
				if !filepath.IsAbs(path) {
					path = filepath.Join(dir, name)
				}
				want := a.current().Text()
				if route == "ff" {
					want = ""
				}
				press(a, tcell.KeyCtrlP, route)
				if route == "ff" {
					press(a, tcell.KeyCtrlS)
				}
				a.inputEvent(tcell.NewEventPaste(true))
				typeText(a, name)
				a.inputEvent(tcell.NewEventPaste(false))
				press(a, tcell.KeyEnter)
				checkFile(t, path, want)
				if route != "fc" {
					press(a, tcell.KeyCtrlW)
				}
				if d := openPath(t, a, name); d.name() != filepath.Base(path) || d.Text() != want {
					t.Fatal(screenText(a))
				}
				checkFile(t, existing, "package main\n")
				if route == "ff" {
					press(a, tcell.KeyCtrlN)
					submitName(a, tcell.KeyCtrlS, name)
				} else {
					submitName(a, route, name)
				}
				if a.problem == "" || string(a.input) != name {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc)
			}
		})
	}
}

func TestProgramPathSpaces(t *testing.T) {
	isolateState(t)
	dir := t.TempDir()
	for _, cmd := range []commandID{cmdNew, cmdBuild} {
		a := setup(t, 80, 25)
		a.execute(cmd)
		press(a, tcell.KeyEnter)
		if a.problem == "" {
			t.Fatal("accepted empty path")
		}
		name := string(cmd) + " "
		path := filepath.Join(dir, name)
		press(a, path, tcell.KeyEnter)
		wait(t, a)
		checkFile(t, filepath.Join(path, "main.go"), a.current().Text())
		b := setup(t, 80, 25)
		submitName(b, "fw", path)
		finishSwitch(t, b)
		if got := filepath.Base(filepath.Dir(b.current().path)); got != name {
			t.Fatal(screenText(b))
		}
	}
}

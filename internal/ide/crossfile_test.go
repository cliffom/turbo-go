package ide

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func waitSource(t *testing.T, a *app) {
	t.Helper()
	if a.navigation != nil {
		select {
		case result := <-a.navigation:
			a.showLocation(result)
		case <-time.After(5 * time.Second):
			t.Fatal("source timeout", screenText(a))
		}
	}
}

func TestCrossFileWorkflow(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	root := filepath.Join(t.TempDir(), "go demo")
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	main := writeFixture(t, root, "cmd/app/main.go", `package main
import "example.org/demo/shared"
func main() {
	n := 40
	n = shared.Add(n)
	println(n)
}
`)
	lib := writeFixture(t, root, "shared/add.go", `package shared
func Add(x int) int {
	y := x + 1
	return y + 1
}
`)
	unrelated := writeFixture(t, root, "cmd/other/main.go", "package main\nfunc main(){}\n")
	excluded := writeFixture(t, root, "cmd/app/skip.go", "//go:build ignore\n\npackage main\n")
	a := setup(t, 80, 25)
	caller := openPath(t, a, main)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyHome, tcell.KeyEnter)
	waitPicker(t, a)
	target := a.target
	if target.Label() != "./cmd/app" {
		t.Fatal(screenText(a))
	}
	helper := openPath(t, a, lib)
	helper.Move(3, 8)
	typeText(a, "z")
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlB)
	wait(t, a)
	if a.current() != caller || !strings.Contains(screenText(a), "undefined: zy") {
		t.Fatal(screenText(a), a.items)
	}
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != helper || helper.Row() != 3 || helper.Col() != 8 || a.target != target {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyDelete, tcell.KeyCtrlB)
	wait(t, a)
	if a.status != "Build successful" || helper.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlQ, tcell.KeyDown)
	caller.Move(4, 0)
	press(a, tcell.KeyCtrlK)
	typeText(a, "t")
	other := openPath(t, a, unrelated)
	other.Insert("// unsaved\n")
	press(a, tcell.KeyCtrlK, "t")
	skip := openPath(t, a, excluded)
	press(a, tcell.KeyCtrlK, "t")
	launch := openPath(t, a, writeFixture(t, root, "notes.txt", "notes"))
	launch.Insert("draft ")
	checkLaunch := func() {
		t.Helper()
		if a.target != target || a.current() != launch || !other.dirty() || !other.Marked(2) || !skip.Marked(1) || !caller.Marked(5) || launch.Text() != "draft notes" || !launch.dirty() || launch.Col() != 6 {
			t.Fatal("lost workspace", screenText(a))
		}
	}
	stopAt := func(key tcell.Key, doc *document, line int, local string) {
		t.Helper()
		press(a, key)
		wait(t, a)
		waitSource(t, a)
		checkLaunch()
		if a.paused == nil || a.active() != doc || a.active().Row() != line-1 || !strings.Contains(screenText(a), local) {
			t.Fatal(screenText(a), a.items, a.paused)
		}
	}
	stopAt(tcell.KeyCtrlR, caller, 5, "n = 40")
	press(a, tcell.KeyCtrlF, "println", tcell.KeyEnter, tcell.KeyCtrlJ, "3", tcell.KeyEnter, tcell.KeyEnd, tcell.KeyCtrlRightSq)
	if caller.Row() != 6 || a.paused.Line != 5 || !strings.Contains(screenText(a), "▶●") || a.disabled("findNext") != "" {
		t.Fatal(screenText(a))
	}
	checkLaunch()
	press(a, "i")
	wait(t, a)
	waitSource(t, a)
	if a.active() != helper || a.paused == nil || !strings.Contains(screenText(a), "x = 40") {
		t.Fatal(screenText(a))
	}
	if a.disabled("findNext") == "" {
		t.Fatal("step reused caller search")
	}
	execution := a.paused.Line
	press(a, tcell.KeyCtrlQ, "f", "return", tcell.KeyEnter)
	if helper.Row() != 3 || a.paused.Line != execution {
		t.Fatal(screenText(a))
	}
	stopAt(tcell.KeyCtrlR, helper, 4, "y = 41")
	if a.disabled("findNext") == "" {
		t.Fatal("continued into stale search")
	}
	for _, size := range [][2]int{{132, 43}, {80, 25}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		s := screenText(a)
		if !strings.Contains(s, "▶●  ") || !strings.Contains(s, "Locals") || !strings.Contains(s, "y = 41") || !strings.Contains(s, "│./cmd/app") {
			t.Fatal(s)
		}
	}
	press(a, tcell.KeyCtrlC)
	wait(t, a)
	checkLaunch()
	if !a.editable() || a.status != "Stopped" || a.source != nil || a.paused != nil {
		t.Fatal(screenText(a))
	}
	typeText(a, "x")
	press(a, tcell.KeyCtrlZ)
	stopAt(tcell.KeyCtrlR, caller, 5, "n = 40")
	stopAt(tcell.KeyCtrlR, helper, 4, "y = 41")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.status != "Program finished" || !strings.Contains(a.output, "42") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	checkLaunch()

	// Reject an additional non-executable breakpoint, then navigate to it.
	a.raise(helper)
	helper.Move(0, 0)
	press(a, tcell.KeyCtrlK, "t")
	a.raise(launch)
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.view != "Messages" || !strings.Contains(strings.Join(a.items, "\n"), "add.go:1: unverified breakpoint") {
		t.Fatal(screenText(a), a.items)
	}
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != helper || helper.Row() != 0 || !a.editable() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlW)
	a.raise(launch)
	count := len(a.windows)
	stopAt(tcell.KeyCtrlR, caller, 5, "n = 40")
	press(a, "i")
	wait(t, a)
	waitSource(t, a)
	if a.source == nil || a.source == helper || a.source.path != helper.path || len(a.windows) != count || !strings.Contains(screenText(a), "[read only]") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlC)
	wait(t, a)
	checkLaunch()
	if !a.editable() || a.source != nil || len(a.windows) != count {
		t.Fatal(screenText(a))
	}
}

func TestDiagnosticLocations(t *testing.T) {
	root := t.TempDir()
	cmd := writeFixture(t, root, "cmd/main.go", "package main\nfunc main(){}\n")
	const prefix = "\t/*界é*/\t"
	file := writeFixture(t, root, "some dir/b.go", "package lib\n"+prefix+"bad()\n")
	writeFixture(t, root, "other/c.go", "package other\nvar c = bad\n")
	if err := os.Symlink(file, filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	original := openPath(t, a, cmd)
	a.setTarget(project.NewProgramTarget(original.path))
	original.Insert(strings.Repeat("// comment\n", 50) + strings.Repeat("界", 80))
	original.ToggleBreakpoint()
	a.draw()
	top, left := original.top, original.left
	d := openPath(t, a, file)
	d.Move(2, 0)
	d.Insert("// draft")
	d.ToggleBreakpoint()
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	a.messages(fmt.Sprintf("../link.go:2:%d: bad name\n../other/c.go:2:9: missing\n../some dir/b.go:1: package", len(prefix)+1))
	a.setTarget(project.Target{Dir: root, Root: root})
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != d || d.Row() != 1 || d.Col() != 8 || !d.dirty() || !d.Marked(3) || len(a.windows) != 2 {
		t.Fatal(screenText(a))
	}
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		s := a.screen.(tcell.SimulationScreen)
		s.SetSize(size[0], size[1])
		a.draw()
		x, y, ok := s.GetCursor()
		if x != defaultSourceX+12 || y != 3 || !ok {
			t.Fatal(x, y, screenText(a))
		}
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "cm")
	press(a, tcell.KeyDown, tcell.KeyEnter)
	waitSource(t, a)
	if a.current().name() != "c.go" || a.current().Col() != 8 || len(a.windows) != 3 || a.target.Dir != root {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "cm")
	press(a, tcell.KeyDown, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != d || d.Row() != 0 || d.Col() != 0 || original.top != top || original.left != left || !original.Marked(51) || original.Col() != 80 || !original.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ)
	if d.dirty() || !d.CanRedo() {
		t.Fatal("lost undo")
	}
}

func TestInvalidLocationsAndCancellation(t *testing.T) {
	root := t.TempDir()
	file := writeFixture(t, root, "main.go", "界x\n")
	writeFixture(t, root, "invalid.go", "\x00")
	writeFixture(t, root, "folder.go/main.go", "hello")
	a := setup(t, 80, 25)
	d := openPath(t, a, file)
	d.Move(0, 1)
	for _, msg := range []string{"main.go:1:2: inside rune", "main.go:0: missing", "main.go:1:0: zero", "main.go:1:-3: negative", "main.go:9999999999999999999999: overflow", "main.go:999: moved", "gone.go:1: missing", "invalid.go:1: binary", "folder.go:1: directory", "not a position"} {
		a.messages(msg)
		press(a, tcell.KeyEnter)
		waitSource(t, a)
		if a.view != "Messages" || a.current() != d || len(a.windows) != 1 || d.Col() != 1 || a.status == "" {
			t.Fatal(msg, screenText(a))
		}
	}
	writeFixture(t, root, "new.go", "name")
	a.messages("new.go:1: name")
	press(a, tcell.KeyEnter)
	stale := a.navigation
	press(a, tcell.KeyEsc)
	select {
	case <-stale:
	case <-time.After(time.Second):
		t.Fatal("read still running")
	}
	if a.navigation != nil || a.current() != d || !a.editable() {
		t.Fatal(screenText(a))
	}
}

func TestUnavailableDebugSource(t *testing.T) {
	a := setup(t, 80, 25)
	a.job = &job{action: "run", dir: a.target.Dir, commands: make(chan debug.Command, 1)}
	defer func() { a.job = nil }()
	a.job.dir = t.TempDir()
	a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: "gone.go", Line: 3, Locals: []string{"x = 3"}}}})
	waitSource(t, a)
	if strings.Contains(screenText(a), "package main") || !strings.Contains(screenText(a), "Cannot open gone.go") || !strings.Contains(screenText(a), "x = 3") {
		t.Fatal(screenText(a))
	}
	press(a, "o")
	if a.paused != nil || <-a.job.commands != debug.StepOver {
		t.Fatal(screenText(a))
	}
}

func TestStepIntoStandardLibrary(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	file, err := project.Create(filepath.Join(t.TempDir(), "library"), `package main
import "strings"
func main() {
	text := "hello"
	text = strings.ToUpper(text)
	println(text)
}
`)
	if err != nil {
		t.Fatal(err)
	}
	isolateState(t)
	a := launch(t, file, false, 80, 25)
	main := a.current()
	main.Move(4, 0)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlR)
	wait(t, a)
	if a.active() != main || a.paused == nil {
		t.Fatal(screenText(a))
	}
	target := a.target
	recent := len(a.recent)
	press(a, "i")
	wait(t, a)
	waitSource(t, a)
	if a.source == nil || a.source.name() != "strings.go" || !strings.Contains(screenText(a), "▶") || len(a.windows) != 1 || len(a.recent) != recent {
		t.Fatal(screenText(a), a.items)
	}
	frame := a.source
	row, top, text := frame.Row(), frame.top, frame.Text()
	click(a, 20, 3)
	mouse(a, 20, 3, tcell.WheelDown)
	typeText(a, "x")
	if frame.Row() != row || frame.top != top || frame.Text() != text || a.current() != main {
		t.Fatal("input leaked through paused source", screenText(a))
	}
	if state := a.snapshot(); len(state.Windows) != 1 || state.Windows[0].Path != main.path {
		t.Fatal(state)
	}
	press(a, tcell.KeyCtrlF, "func ToUpper(", tcell.KeyEnter, tcell.KeyCtrlQ, ".", tcell.KeyEsc)
	if a.prompt != "" || !strings.HasPrefix(frame.Line(frame.Row()), "func ToUpper(") || a.paused.Line != row+1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlJ, "1", tcell.KeyEnter)
	if frame.Row() != 0 || frame.Text() != text || a.paused.Line != row+1 || main.Row() != 4 || len(a.windows) != 1 {
		t.Fatal(screenText(a))
	}
	footer := strings.Split(screenText(a), "\n")[24]
	x := strings.Index(footer, "Continue")
	if x < 0 {
		t.Fatal(footer)
	}
	click(a, x, 24)
	wait(t, a)
	press(a, tcell.KeyEsc)
	if !a.editable() || a.active() != main || !strings.Contains(a.output, "HELLO") || a.target != target {
		t.Fatal(screenText(a))
	}
	exitSession(t, a)
	reopened := launch(t, filepath.Dir(file), false, 80, 25)
	if len(reopened.windows) != 1 || reopened.current().path != main.path || reopened.source != nil || reopened.paused != nil || reopened.output != "" || len(reopened.recent) != recent {
		t.Fatal(screenText(reopened))
	}
}

func TestCaseAliasLocations(t *testing.T) {
	root := t.TempDir()
	path := writeFixture(t, root, "value.go", "package main\nfunc main(){}\n")
	if _, err := os.Stat(filepath.Join(root, "VALUE.GO")); os.IsNotExist(err) {
		t.Skip("case-sensitive filesystem")
	}
	a := setup(t, 80, 25)
	d := openPath(t, a, path)
	d.Insert("// draft\n")
	d.ToggleBreakpoint()
	d.Move(0, 1)
	a.messages("VALUE.GO:2:1: location")
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != d || d.Col() != 0 || d.Row() != 1 || a.view != "" || !d.dirty() || len(a.windows) != 1 {
		t.Fatal(screenText(a))
	}
	a.target.Dir = filepath.Dir(d.path)
	a.job = &job{action: "run", dir: a.target.Dir, commands: make(chan debug.Command, 1)}
	defer func() { a.job = nil }()
	a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: "VALUE.GO", Line: 2}}})
	waitSource(t, a)
	if a.source != d || !strings.Contains(screenText(a), "▶●") {
		t.Fatal(screenText(a))
	}
}

func TestStepSupersedesPendingSource(t *testing.T) {
	a := setup(t, 80, 25)
	root := t.TempDir()
	d := openPath(t, a, writeFixture(t, root, "main.go", "package main\nfunc main(){}\n"))
	writeFixture(t, root, "late.go", "package main\n")
	a.target.Dir = filepath.Dir(d.path)
	a.job = &job{action: "run", dir: a.target.Dir, commands: make(chan debug.Command, 1)}
	defer func() { a.job = nil }()
	pause := func(path string, line int) {
		a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: path, Line: line}}})
	}
	pause("late.go", 1)
	stale := a.navigation
	press(a, "i")
	pause("main.go", 2)
	select {
	case <-stale:
	case <-time.After(time.Second):
		t.Fatal("source worker did not exit")
	}
	if a.navigation != nil || a.source != d || d.Row() != 1 || a.paused.Path != d.path {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true, err: fmt.Errorf("lost debugger")})
	press(a, tcell.KeyEsc)
	if a.source != nil || a.paused != nil || !a.editable() || a.current() != d {
		t.Fatal(screenText(a))
	}
}

func TestRunSelectedTargetFromScratch(t *testing.T) {
	for _, discovered := range []bool{false, true} {
		a := setup(t, 80, 25)
		scratch := a.current()
		scratch.Insert("// unsaved\n")
		scratch.ToggleBreakpoint()
		file, err := project.New(filepath.Join(t.TempDir(), "hello"))
		if err != nil {
			t.Fatal(err)
		}
		openPath(t, a, file)
		if discovered {
			waitDiscovery(t, a)
		}
		target := a.target
		press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlR)
		wait(t, a)
		if a.current() != scratch || !scratch.dirty() || !scratch.Marked(2) || a.target.Dir == "" || (discovered && a.target != target) || !strings.Contains(a.output, "Hello, Turbo Go! 42") {
			t.Fatal(discovered, screenText(a), a.items)
		}
	}
}

func TestDebugLinkedSource(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	main := writeFixture(t, root, "app/main.go", "package main\nfunc main(){println(value())}\n")
	file := writeFixture(t, root, "testdata/actual.go", "package main\nfunc value() int {\n n := 4\n return n\n}\n")
	link := filepath.Join(root, "app", "linked.go")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	caller := openPath(t, a, main)
	waitDiscovery(t, a)
	linked := openPath(t, a, link)
	linked.Move(2, 7)
	linked.Insert("2")
	linked.Move(3, 0)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlR)
	wait(t, a)
	waitSource(t, a)
	if a.source != linked || linked.dirty() || !strings.Contains(screenText(a), "n = 42") || a.current() != caller {
		t.Fatal(screenText(a), a.items)
	}
	press(a, tcell.KeyCtrlC)
	wait(t, a)
	if _, err := os.Readlink(link); err != nil {
		t.Fatal("save replaced source link", err)
	}
}

func TestStopDrainsQueuedOutput(t *testing.T) {
	a := setup(t, 80, 25)
	a.job = &job{action: "run", cancel: func() {}}
	defer func() { a.job = nil }()
	press(a, tcell.KeyCtrlC)
	a.update(update{Event: runner.Event{Output: "last line\n"}})
	a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: "late.go", Line: 1}}})
	if a.view != "" || a.paused != nil || a.navigation != nil || a.status != "Stopping..." {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true})
	press(a, tcell.KeyCtrlQ, "u")
	if !strings.Contains(screenText(a), "last line") {
		t.Fatal(screenText(a))
	}
}

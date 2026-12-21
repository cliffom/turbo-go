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

	"github.com/cliffom/turbo-go/internal/project"
)

func setup(t testing.TB, w, h int) *app {
	t.Helper()
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	s.SetSize(w, h)
	a := create(s)
	t.Cleanup(func() {
		a.shutdown()
		s.Fini()
	})
	return a
}

// setupWithProgram supplies a clean, multi-line Go fixture for source interactions.
func setupWithProgram(t testing.TB, w, h int) *app {
	t.Helper()
	a := setup(t, w, h)
	a.addOpened(newDocument("", project.Starter()))
	return a
}

func press(a *app, keys ...any) {
	for _, event := range keys {
		if s, ok := event.(string); ok {
			typeText(a, s)
			continue
		}
		k := event.(tcell.Key)
		a.key(tcell.NewEventKey(k, 0, 0))
	}
}

func typeText(a *app, s string) {
	for _, r := range s {
		a.key(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
}

func screenText(a *app) string {
	a.draw()
	cells, w, _ := a.screen.(tcell.SimulationScreen).GetContents()
	var buf strings.Builder
	for i, c := range cells {
		buf.Write(c.Bytes)
		if (i+1)%w == 0 {
			buf.WriteByte('\n')
		}
	}
	return buf.String()
}

func wait(t *testing.T, a *app) {
	t.Helper()
	timeout := time.After(90 * time.Second)
	for a.job != nil && a.paused == nil {
		select {
		case u := <-a.updates:
			a.update(u)
		case <-timeout:
			t.Fatal("job timeout", screenText(a))
		}
	}
}

func TestKeyboard(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := setup(t, size[0], size[1])
			if s := screenText(a); !strings.Contains(s, "NONAME.GO") || !strings.Contains(s, "Ctrl+P Menu") {
				t.Fatal(s)
			}
			press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyLeft, tcell.KeyEnter)
			if s := screenText(a); !strings.Contains(s, "New Project") {
				t.Fatal(s)
			}
			press(a, tcell.KeyEnter)
			dir := filepath.Join(t.TempDir(), "hello world")
			typeText(a, dir)
			press(a, tcell.KeyEnter)
			if want, err := filepath.EvalSymlinks(filepath.Join(dir, "main.go")); err != nil || a.current().path != want {
				t.Fatal(screenText(a))
			}
			typeText(a, "//世界")
			press(a, tcell.KeyEnter, tcell.KeyCtrlZ, tcell.KeyCtrlY, tcell.KeyCtrlS)
			data, err := os.ReadFile(a.current().path)
			if err != nil || !strings.HasPrefix(string(data), "//世界\npackage main") {
				t.Fatal(err, string(data))
			}
			typeText(a, "z")
			press(a, tcell.KeyCtrlO, tcell.KeyEsc)
			if !a.current().dirty() || a.prompt != "" {
				t.Fatal("lost edits or focus")
			}
			press(a, tcell.KeyCtrlZ, tcell.KeyCtrlO)
			typeText(a, dir)
			press(a, tcell.KeyEnter)
			if a.current().Row() != 1 || a.current().dirty() {
				t.Fatal("open failed")
			}
			a.current().Insert(strings.Repeat("line\n", 100) + strings.Repeat("界", 100))
			a.draw()
			x, y, ok := a.screen.(tcell.SimulationScreen).GetCursor()
			if !ok || x >= size[0]-1 || y >= size[1]-2 || a.current().top == 0 || a.current().left == 0 {
				t.Fatal(x, y, ok)
			}
		})
	}
}

func TestBuildRunAndError(t *testing.T) {
	a := setup(t, 80, 25)
	dir := filepath.Join(t.TempDir(), "demo")
	_, err := project.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sibling.go"), []byte("package main\nconst start = 40\n"), 0644); err != nil {
		t.Fatal(err)
	}
	err = a.open(dir)
	if err != nil {
		t.Fatal(err)
	}
	a.current().Move(5, 11)
	a.current().Erase(false)
	a.current().Erase(false)
	a.current().Insert("start")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if s := screenText(a); !strings.Contains(s, "Hello, Turbo Go! 42") {
		t.Fatal(s, a.items)
	}
	press(a, tcell.KeyEsc)
	a.current().Move(5, 11)
	typeText(a, "x")
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if s := screenText(a); !strings.Contains(s, "undefined: xstart") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEnter)
	if a.current().Row() != 5 || a.current().Col() != 11 {
		t.Fatal(a.current().Row(), a.current().Col())
	}
	a.execute("run")
	wait(t, a)
	if a.view != "Messages" || a.output != "" {
		t.Fatal("stale binary ran")
	}
	press(a, tcell.KeyEnter, tcell.KeyDelete, tcell.KeyCtrlB)
	wait(t, a)
	if a.status != "Build successful" {
		t.Fatal(a.status, a.items)
	}
}

func TestEditorDelve(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	a := setup(t, 80, 25)
	dir := filepath.Join(t.TempDir(), "demo")
	press(a, tcell.KeyCtrlP, "fn")
	typeText(a, dir)
	press(a, tcell.KeyEnter)
	for range 6 {
		press(a, tcell.KeyDown)
	}
	press(a, tcell.KeyCtrlK, "t")
	for attempt := 0; attempt < 2; attempt++ {
		if attempt == 0 {
			clickHint(t, a, "Ctrl+P, R, D Debug")
		} else {
			press(a, tcell.KeyCtrlP, "rd")
		}
		wait(t, a)
		if s := screenText(a); !strings.Contains(s, "answer = 40") || !strings.Contains(s, "▶") || !strings.Contains(s, "Locals") {
			t.Fatal(s, a.items)
		}
		if attempt == 0 {
			press(a, tcell.KeyCtrlC)
			for a.job != nil {
				select {
				case u := <-a.updates:
					a.update(u)
				case <-time.After(10 * time.Second):
					t.Fatal("stop timeout")
				}
			}
			continue
		}
		press(a, "o")
		wait(t, a)
		if s := screenText(a); !strings.Contains(s, "answer = 42") || a.current().Row() != 7 {
			t.Fatal(s)
		}
		a.execute("run")
		wait(t, a)
		if !strings.Contains(a.output, "Hello, Turbo Go! 42") {
			t.Fatal(screenText(a))
		}
	}
}

func TestFirstDiagnostic(t *testing.T) {
	a := setupWithProgram(t, 80, 25)
	a.current().path = "/tmp/main.go"
	a.messages("# example.com/hello\n./main.go:3:8: \"fmt\" imported and not used\n./main.go:8:2: undefined: fmtt")
	press(a, tcell.KeyEnter)
	if a.current().Row() != 7 || a.current().Col() != 1 {
		t.Fatal(a.current().Row(), a.current().Col())
	}
}

func TestScratchRun(t *testing.T) {
	a := setup(t, 80, 25)
	a.current().Insert("//scratch\n" + project.Starter())
	a.execute("run")
	if a.prompt != "project" {
		t.Fatal(a.prompt)
	}
	typeText(a, filepath.Join(t.TempDir(), "scratch"))
	press(a, tcell.KeyEnter)
	wait(t, a)
	if !strings.HasPrefix(a.current().Text(), "//scratch\n") || !strings.Contains(a.output, "Hello, Turbo Go! 42") {
		t.Fatal(screenText(a))
	}
}

func TestDebuggerFailure(t *testing.T) {
	a := setup(t, 80, 25)
	a.current().Insert("// retained\n")
	a.execute("break")
	a.job = &job{action: "run"}
	a.update(update{done: true, err: fmt.Errorf("lost debugger")})
	press(a, tcell.KeyEsc)
	if !a.editable() || !a.current().dirty() || !a.current().Marked(2) || a.current().Line(0) != "// retained" {
		t.Fatal(screenText(a))
	}
}

func TestProgramExitStatus(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "exit"), `package main
import "os"
func main() {
	println("before exit")
	os.Exit(7)
}
`)
	if err != nil {
		t.Fatal(err)
	}
	a := launch(t, file, false, 80, 25)
	a.current().Move(3, 0)
	run := func(debugging bool) {
		t.Helper()
		if debugging {
			press(a, tcell.KeyCtrlP, "rd")
		} else {
			press(a, tcell.KeyCtrlR)
		}
		wait(t, a)
		if debugging {
			if a.paused == nil || a.paused.Line != 4 {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlR)
			wait(t, a)
		}
	}
	for _, debugging := range []bool{false, true} {
		if debugging {
			press(a, tcell.KeyCtrlK, "t")
		}
		run(debugging)
		if a.view != "Messages" || a.status != "Failed" || !strings.Contains(screenText(a), "exit status 7") {
			t.Fatalf("debug=%v: %s", debugging, screenText(a))
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlQ, "u")
		if !strings.Contains(screenText(a), "before exit") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}

	// Reuse the breakpoint after a fix. The previous status must not leak.
	a.current().Move(4, len("\tos.Exit("))
	press(a, tcell.KeyDelete, "0")
	for _, debugging := range []bool{true, false} {
		run(debugging)
		if a.view != "User Screen" || a.status != "Program finished" || !strings.Contains(a.output, "before exit") {
			t.Fatalf("debug=%v: %s", debugging, screenText(a))
		}
		press(a, tcell.KeyEsc)
		if debugging {
			a.current().Move(3, 0)
			press(a, tcell.KeyCtrlK, "t")
		}
	}
}

func TestDebugEntry(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.New(filepath.Join(t.TempDir(), "entry"))
	if err != nil {
		t.Fatal(err)
	}
	a := launch(t, file, false, 80, 25)
	press(a, tcell.KeyCtrlP, "rd")
	wait(t, a)
	if a.paused == nil || a.paused.Line != 6 || a.current().HasBreakpoints() {
		t.Fatal(screenText(a), a.items)
	}
	press(a, "o")
	wait(t, a)
	if a.paused == nil || a.paused.Line != 7 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if !strings.Contains(a.output, "Hello, Turbo Go! 42") {
		t.Fatal(screenText(a))
	}
}

func TestRunWithBreakpoints(t *testing.T) {
	isolateState(t)
	file, err := project.New(filepath.Join(t.TempDir(), "plain"))
	if err != nil {
		t.Fatal(err)
	}
	a := launch(t, file, false, 80, 25)
	a.current().Move(6, 0)
	press(a, tcell.KeyCtrlK, "t")
	if !strings.Contains(screenText(a), "Breakpoint set • Ctrl+P, R, D to debug") {
		t.Fatal(a.status)
	}
	for _, size := range [][2]int{{80, 25}, {40, 14}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if size[0] == 40 {
			press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlK, "t")
			if !strings.Contains(screenText(a), "Breakpoint set ═") {
				t.Fatal(screenText(a))
			}
		}
		if !strings.Contains(footerText(a), "Ctrl+P, R, D Debug") {
			t.Fatal(screenText(a))
		}
		clickHint(t, a, "Ctrl+R Run")
		wait(t, a)
		if a.paused != nil || !strings.Contains(a.output, "Hello, Turbo Go! 42") || !a.current().Marked(7) {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyCtrlK, "t")
	if strings.Contains(screenText(a), "Ctrl+P, R, D Debug") {
		t.Fatal(screenText(a))
	}
}

func TestDebugOneLineMain(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "one"), "package main\nfunc main(){ println(\"one-line-output\") }\n")
	if err != nil {
		t.Fatal(err)
	}
	a := launch(t, file, false, 80, 25)
	press(a, tcell.KeyCtrlQ, "/debug", tcell.KeyEnter)
	wait(t, a)
	if a.paused == nil || a.paused.Line != 2 || strings.Contains(a.output, "one-line-output") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if !strings.Contains(a.output, "one-line-output") {
		t.Fatal(screenText(a))
	}
}

func TestDebugAfterInitStop(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "initstop"), `package main
import "runtime"
func init() { runtime.Breakpoint() }
func main() {
 println("ready")
}
`)
	if err != nil {
		t.Fatal(err)
	}
	a := launch(t, file, false, 80, 25)
	press(a, tcell.KeyCtrlP, "rd")
	wait(t, a)
	if a.paused == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.paused == nil || a.paused.Line != 5 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if !strings.Contains(a.output, "ready") {
		t.Fatal(screenText(a))
	}
}

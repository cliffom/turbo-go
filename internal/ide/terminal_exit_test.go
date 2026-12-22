package ide

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestTerminalExit(t *testing.T) {
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "exit"), `package main
import("fmt";"os")
func main(){
 fmt.Print("\x1b[?1049hPLAY")
 os.Stdin.Read(make([]byte,1))
 fmt.Print("\x1b[?1049lFINAL")
 switch os.Args[1]{
 case "fail":os.Exit(7)
 case "panic":panic("child crashed")
 }
}`)
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	target := project.NewProgramTarget(a.current().path)
	a.setTarget(target)
	a.current().Move(2, 2)
	var old *job
	for _, mode := range []string{"menu", "help", "hidden", "fail", "panic", "live"} {
		a.arguments = map[project.Target]programArguments{target: {values: []string{mode}}}
		press(a, tcell.KeyCtrlP, "rt")
		if a.recall.Final != nil {
			t.Fatal("old recall survived")
		}
		if old != nil {
			a.update(update{owner: old, done: true})
			if a.job == nil || old.program.screen.Snapshot() != nil || old.program.transport.Send("x") == nil {
				t.Fatal("stale owner")
			}
		}
		old = a.job
		awaitProgram(t, a, "PLAY")
		switch mode {
		case "menu", "help":
			press(a, tcell.KeyCtrlP, "r")
			for i, c := range a.activeMenu().commands {
				if c.id == cmdSendCtrlP {
					a.selectMenuItem(i)
					break
				}
			}
			if mode == "help" {
				press(a, "?")
			}
		case "hidden":
			press(a, tcell.KeyCtrlP, "u")
		}
		stale := tcell.NewEventKey(tcell.KeyRune, 'p', 0)
		if err := old.program.transport.Send("\r"); err != nil {
			t.Fatal(err)
		}
		wait(t, a)
		a.inputEvent(stale)
		if a.menu >= 0 || a.topic != nil || a.current().dirty() || a.current().Row() != 2 || a.current().Col() != 2 || a.target != target || a.output != "" {
			t.Fatal(mode, screenText(a))
		}
		if mode == "fail" || mode == "panic" {
			if a.status != "Failed" || a.view != viewMessages {
				t.Fatal(mode, a.status)
			}
			press(a, tcell.KeyEsc)
		} else if a.status != "Program finished" || a.view != "" {
			t.Fatal(mode, a.status)
		}
		press(a, tcell.KeyCtrlQ, "u")
		if !strings.Contains(screenText(a), "FINAL") {
			t.Fatal(mode, screenText(a))
		}
		press(a, tcell.KeyCtrlQ)
		if !strings.Contains(screenText(a), "Ctrl+Q,") {
			t.Error("hidden prefix")
		}
		press(a, tcell.KeyTab)
		if a.prefix.first != 0 || a.recall.Final.Alternate || a.prefix.notice == "" || !strings.Contains(screenText(a), a.prefix.notice) {
			t.Fatal("unresolved prefix", screenText(a))
		}
		press(a, "q", tcell.KeyCtrlQ)
		if a.exiting {
			t.Fatal("stale exit")
		}
		clickHint(t, a, "Esc Cancel")
		if a.prefix.first != 0 || strings.Contains(screenText(a), "Esc Cancel") {
			t.Fatal("footer still active")
		}
		press(a, tcell.KeyTab)
		if !strings.HasPrefix(screenText(a), "PLAY") {
			t.Fatal(mode, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
}

func TestTerminalDelveExit(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "late"), `package main
import("fmt";"os")
func main(){
 fmt.Print("last bytes")
 os.Exit(7)
}`)
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "rb")
	wait(t, a)
	if a.paused == nil {
		t.Fatal(a.status, a.items)
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.status != "Failed" || !strings.Contains(strings.Join(a.items, " "), "exit status 7") {
		t.Fatal(a.status, a.items)
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, "u")
	if !strings.HasPrefix(screenText(a), "last bytes") || a.output != "" {
		t.Fatal(screenText(a), a.output)
	}
}

func TestTerminalShutdown(t *testing.T) {
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "blocked"), `package main
import("fmt";"time")
func main(){fmt.Print("ready");time.Sleep(time.Minute)}`)
	if err != nil {
		t.Fatal(err)
	}
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	a := create(s)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "rt")
	j := a.job
	defer func() {
		a.shutdown()
		if j.program.screen.Snapshot() != nil || j.program.transport.Send("late") == nil || a.recall.Final != nil {
			t.Error("live terminal after shutdown")
		}
	}()
	awaitProgram(t, a, "ready")
	if err := j.program.transport.Send(strings.Repeat("x", runner.TerminalInputLimit)); err != nil {
		t.Fatal(err)
	}
}

func TestTerminalBuildFailure(t *testing.T) {
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "broken"), "package main\nfunc main(){missing()}\n")
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "rt")
	p := a.job.program
	a.resizeProgram()
	wait(t, a)
	if a.status != "Failed" || a.recall.Final != nil || p.screen.Snapshot() != nil || !strings.Contains(strings.Join(a.items, " "), "missing") {
		t.Fatal(a.status, a.items)
	}
}

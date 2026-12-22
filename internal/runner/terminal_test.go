package runner_test

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestTerminal(t *testing.T) {
	for _, name := range []string{"direct", "delve", "stop-paused", "stop-running"} {
		t.Run(name, func(t *testing.T) {
			debugging := name != "direct"
			if _, err := exec.LookPath("dlv"); debugging && err != nil {
				t.Skip("requires dlv")
			}
			fixture, err := os.ReadFile("testdata/tty/main.go")
			if err != nil {
				t.Fatal(err)
			}
			file, err := project.Create(filepath.Join(t.TempDir(), "tty"), string(fixture))
			if err != nil {
				t.Fatal(err)
			}
			lines := []int{}
			for i, line := range strings.Split(string(fixture), "\n") {
				if strings.Contains(line, "os.OpenFile") || strings.Contains(line, "fmt.Printf(") {
					lines = append(lines, i+1)
				}
			}
			ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
			defer cancel()
			term := runner.NewTerminal(80, 25)
			commands := make(chan debug.Command, 2)
			req := runner.Request{Dir: filepath.Dir(file), Debug: debugging, Args: []string{"a *"}, Terminal: term, Commands: commands, Breakpoints: []debug.Breakpoints{{Path: file, Lines: lines}}}
			var data, diag string
			var sent bool
			stops := 0
			err = req.Run(ctx, func(e runner.Event) {
				data += e.Data
				diag += e.Output
				if !sent && strings.Contains(data, "ready") {
					sent = true
					if name == "stop-running" {
						cancel()
						return
					}
					term.Resize(132, 43)
					if err := term.Send("\x03"); err != nil {
						t.Error(err)
					}
				}
				if e.Paused != nil {
					if stops >= len(lines) || e.Paused.Line != lines[stops] {
						t.Errorf("unexpected stop %+v", e.Paused)
						cancel()
						return
					}
					t.Log(e.Paused)
					stops++
					if name == "stop-paused" {
						cancel()
						return
					}
					commands <- debug.Continue
				}
			})
			if strings.HasPrefix(name, "stop-") {
				if !errors.Is(err, context.Canceled) || stops != 1 {
					t.Fatalf("stops %d result %v", stops, err)
				}
				return
			}
			if err != nil || data != "size 80x25 a * readykey 3 132x43 done" || debugging && stops != 2 {
				t.Fatalf("stops=%d data=%q diagnostics=%q err=%v", stops, data, diag, err)
			}
			if !errors.Is(term.Send("late"), io.ErrClosedPipe) {
				t.Fatal("accepted input after exit")
			}
		})
	}
}

func TestTerminalBlocked(t *testing.T) {
	file, err := project.Create(filepath.Join(t.TempDir(), "tty"), "package main\nimport \"time\"\nfunc main(){time.Sleep(time.Minute)}")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	term := runner.NewTerminal(40, 14)
	req := runner.Request{Dir: filepath.Dir(file), Terminal: term}
	err = req.Run(ctx, func(e runner.Event) {
		if e.Started {
			if !errors.Is(term.Send(strings.Repeat("a", 1<<20)), runner.ErrInputFull) {
				t.Error("unbounded input")
			}
			if err := term.Send(strings.Repeat("b", 1<<16)); err != nil {
				t.Error(err)
			}
			time.AfterFunc(100*time.Millisecond, cancel)
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestTerminalExit(t *testing.T) {
	for _, test := range []struct{ name, body, want string }{
		{"failure", `println("final");os.Exit(7)`, "exit status 7"},
		{"panic", `panic("final")`, "exit status 2"},
		{"signal", `println("final");p,_:=os.FindProcess(os.Getpid());_ = p.Kill()`, "signal: killed"},
	} {
		t.Run(test.name, func(t *testing.T) {
			file, err := project.Create(filepath.Join(t.TempDir(), "tty"), "package main\nimport \"os\"\nfunc main(){_=os.Args;"+test.body+"}")
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()
			var data string
			req := runner.Request{Dir: filepath.Dir(file), Terminal: runner.NewTerminal(40, 14)}
			err = req.Run(ctx, func(e runner.Event) { data += e.Data })
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(data, "final") {
				t.Fatalf("data=%q result=%v", data, err)
			}
		})
	}
}

func TestTerminalDescendant(t *testing.T) {
	file, err := project.Create(filepath.Join(t.TempDir(), "tty"), `package main
import ("fmt";"os/exec";"time")
func main(){
 cmd:=exec.Command("/bin/sleep","15")
 if err:=cmd.Start();err!=nil{panic(err)}
 fmt.Println(cmd.Process.Pid)
 time.Sleep(time.Minute)
}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var data string
	req := runner.Request{Dir: filepath.Dir(file), Terminal: runner.NewTerminal(40, 14)}
	err = req.Run(ctx, func(e runner.Event) {
		data += e.Data
		if strings.Contains(data, "\n") {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(data))
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
		if time.Now().After(deadline) {
			t.Fatalf("descendant %d survived Stop", pid)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

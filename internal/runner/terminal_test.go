package runner_test

import (
	"context"
	"encoding/hex"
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

	"golang.org/x/sys/unix"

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
				if strings.Contains(line, "os.OpenFile") || strings.Contains(line, "key %x") {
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
	t.Run("direct", func(t *testing.T) { terminalDescendant(t, false) })
	t.Run("lost-delve", func(t *testing.T) { terminalDescendant(t, true) })
}

func terminalDescendant(t *testing.T, debugging bool) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	if debugging {
		dlv, err := exec.LookPath("dlv")
		if err != nil {
			t.Skip("requires dlv")
		}
		t.Setenv("TEST_DLV", dlv)
		t.Setenv("TEST_PID", pidFile)
		t.Setenv("PATH", filepath.Dir(pidFile)+":"+os.Getenv("PATH"))
		if err := os.WriteFile(filepath.Join(filepath.Dir(pidFile), "dlv"), []byte(`#!/bin/sh
echo $$ > "$TEST_PID"
exec "$TEST_DLV" "$@"
`), 0755); err != nil {
			t.Fatal(err)
		}
	}
	file, err := project.Create(filepath.Join(t.TempDir(), "tty"), `package main
import ("fmt";"os/exec";"time";"os";"syscall")
func main(){
 cmd:=exec.Command("/bin/sh","-c","trap '' HUP; exec /bin/sleep 15")
 cmd.SysProcAttr=&syscall.SysProcAttr{Setpgid:true}
 if err:=cmd.Start();err!=nil{panic(err)}
 fmt.Println(cmd.Process.Pid,os.Getpid(),os.Getppid(),syscall.Getpgrp())
 time.Sleep(time.Minute)
}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	var data string
	commands := make(chan debug.Command, 1)
	commands <- debug.Continue
	req := runner.Request{Dir: filepath.Dir(file), Terminal: runner.NewTerminal(40, 14), Debug: debugging, Commands: commands}
	err = req.Run(ctx, func(e runner.Event) {
		if e.Data == "" {
			return
		}
		data += e.Data
		if strings.Contains(data, "\n") {
			if !debugging {
				cancel()
				return
			}
			sid, err := unix.Getsid(mustPID(t, strings.Fields(data)[1]))
			record, readErr := os.ReadFile(pidFile)
			if err != nil || readErr != nil || sid <= 1 || strconv.Itoa(sid) != strings.TrimSpace(string(record)) {
				t.Errorf("sid=%d: %v", sid, err)
				cancel()
				return
			}
			t.Log("session", sid, "child, program, parent, group", data)
			if err := syscall.Kill(sid, syscall.SIGKILL); err != nil {
				t.Error(err)
			}
		}
	})
	if err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("result=%v data=%q", err, data)
	}
	fields := strings.Fields(data)
	if len(fields) != 4 {
		t.Fatalf("data=%q", data)
	}
	count := 2
	if debugging {
		count++
	}
	for _, field := range fields[:count] {
		pid := mustPID(t, field)
		deadline := time.Now().Add(2 * time.Second)
		for !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			if time.Now().After(deadline) {
				t.Fatalf("process %d survived", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func mustPID(t *testing.T, s string) int {
	t.Helper()
	pid, err := strconv.Atoi(s)
	if err != nil || pid <= 1 {
		t.Fatalf("invalid PID %q", s)
	}
	return pid
}

func TestTerminalBusyResize(t *testing.T) {
	file, err := project.Create(filepath.Join(t.TempDir(), "tty"), `package main
import ("fmt";"strings")
func main(){
 fmt.Print(strings.Repeat("x",1<<18))
 var s string
 fmt.Scanln(&s)
 fmt.Print("received "+s)
}`)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	term := runner.NewTerminal(80, 25)
	req := runner.Request{Dir: filepath.Dir(file), Terminal: term}
	var data strings.Builder
	var done chan struct{}
	err = req.Run(ctx, func(e runner.Event) {
		if e.Started {
			done = make(chan struct{})
			go func() {
				defer close(done)
				for i := 0; ctx.Err() == nil; i++ {
					term.Resize(80+i%2, 25)
				}
			}()
			if err := term.Send("yes\n"); err != nil {
				t.Error(err)
			}
		}
		data.WriteString(e.Data)
	})
	cancel()
	if done != nil {
		<-done
	}
	if err != nil || !strings.Contains(data.String(), "received yes") || strings.Count(data.String(), "x") != 1<<18 {
		t.Fatalf("result %v, got %d bytes", err, data.Len())
	}
}

func TestTerminalRecorder(t *testing.T) {
	fixture, err := os.ReadFile("testdata/tty/main.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := project.Create(filepath.Join(t.TempDir(), "tty"), string(fixture))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	term := runner.NewTerminal(80, 25)
	const raw = "\x1b\x03\x11\x0b?\x10"
	data := raw + strings.Repeat("界", 12000)
	req := runner.Request{Dir: filepath.Dir(file), Terminal: term, Args: []string{"raw", strconv.Itoa(len(data))}}
	var out strings.Builder
	sent := false
	err = req.Run(ctx, func(e runner.Event) {
		out.WriteString(e.Data)
		if !sent && strings.Contains(out.String(), "ready") {
			sent = true
			if err := term.Send(data); err != nil {
				t.Error(err)
			}
		}
	})
	if err != nil || out.String() != "size 80x25 raw readyrecorded "+hex.EncodeToString([]byte(data)) {
		t.Fatalf("sent=%v bytes=%d err=%v", sent, out.Len(), err)
	}
}

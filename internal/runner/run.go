package runner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/cliffom/turbo-go/internal/debug"
)

// Request builds Dir. File only identifies the source of the breakpoints.
type Request struct {
	Dir, File   string
	Env         []string
	BuildOnly   bool
	Breakpoints []int
	Commands    <-chan debug.Command
}

// Event announces program launch, a chunk of output or a debugger stop.
type Event struct {
	Started bool
	Output  string
	Paused  *debug.Stop
}

type stream func(string)

func (f stream) Write(p []byte) (int, error) { f(string(p)); return len(p), nil }

// Run executes one request synchronously. It emits output and stops in order.
// The caller supplies the worker goroutine and owns cancellation.
func (r Request) Run(ctx context.Context, emit func(Event)) error {
	file, points := r.File, r.Breakpoints
	dir := r.Dir
	if dir == "" {
		return errors.New("missing Go target directory")
	}
	tmp, err := os.MkdirTemp("", "tgo-build-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	exe := filepath.Join(tmp, "program")
	debugging := len(points) > 0
	if err := Build(ctx, dir, exe, debugging, r.Env...); err != nil {
		return err
	}
	info, err := os.Stat(exe)
	if err != nil {
		return err
	}
	if info.Mode()&0111 == 0 {
		return errors.New("target must be a main package")
	}
	if r.BuildOnly || ctx.Err() != nil {
		return ctx.Err()
	}
	emit(Event{Started: true})
	output := func(s string) { emit(Event{Output: s}) }
	if debugging {
		session := debug.Session{Binary: exe, Dir: dir, File: file, Lines: points, Commands: r.Commands,
			Paused: func(p debug.Stop) { emit(Event{Paused: &p}) }, Output: output}
		return session.Run(ctx)
	}
	cmd := exec.CommandContext(ctx, exe)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	writer := stream(output)
	cmd.Stdout = &writer
	cmd.Stderr = &writer
	return cmd.Run()
}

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

// Request is a snapshot of the command and its per-source breakpoints.
type Request struct {
	Dir         string
	Env         []string
	Args        []string // Passed only to the compiled program.
	BuildOnly   bool
	Terminal    *Terminal
	Debug       bool
	Breakpoints []debug.Breakpoints

	Inspect <-chan debug.Inspection
	Input   <-chan string // Each submission includes its newline. Close for EOF.
}

// Event announces program launch, a chunk of output or a debugger stop.
type Event struct {
	Started   bool
	Data      string // Raw PTY bytes, separate from debugger diagnostics.
	Output    string
	Paused    *debug.Stop
	Inspected *debug.Stop
	Retired   debug.PauseID
}

type stream func(string)

func (f stream) Write(p []byte) (int, error) { f(string(p)); return len(p), nil }

// Run executes one request synchronously. It emits output and stops in order.
// The caller supplies the worker goroutine and owns cancellation.
func (r Request) Run(ctx context.Context, emit func(Event)) error {
	points := r.Breakpoints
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
	debugging := r.Debug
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
	if r.Terminal != nil {
		return r.runTerminal(ctx, exe, emit)
	}
	var input *os.File
	if r.Input != nil {
		var stop func()
		input, stop, err = inputPipe(ctx, r.Input)
		if err != nil {
			return err
		}
		defer stop()
	}
	started := func() { emit(Event{Started: true}) }
	output := func(s string) { emit(Event{Output: s}) }
	if debugging {
		session := debug.Session{Input: input, Running: started, Binary: exe, Dir: dir, Args: r.Args, Breakpoints: points, Retired: func(id debug.PauseID) { emit(Event{Retired: id}) }, Inspect: r.Inspect, Inspected: func(p debug.Stop) { emit(Event{Inspected: &p}) },
			Paused: func(p debug.Stop) { emit(Event{Paused: &p}) }, Output: output}
		return session.Run(ctx)
	}
	cmd := exec.CommandContext(ctx, exe, r.Args...)
	cmd.Dir = dir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	// Start launches the output copier before returning. Keep the launch event
	// first and callbacks serial even for programs that print immediately.
	ready := make(chan struct{})
	writer := stream(func(s string) { <-ready; output(s) })
	cmd.Stdout = &writer
	cmd.Stderr = &writer
	if input != nil {
		cmd.Stdin = input
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	started()
	close(ready)
	err = cmd.Wait()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// A slow or silent child must never block the event loop or DAP. The parent
// owns both ends and joins the writer even when the child exits before EOF.
func inputPipe(ctx context.Context, lines <-chan string) (*os.File, func(), error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	ctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() { _ = writer.Close() }()
		for {
			select {
			case <-ctx.Done():
				return
			case line, ok := <-lines:
				if !ok || ctx.Err() != nil {
					return
				}
				if _, err := writer.WriteString(line); err != nil {
					return
				}
			}
		}
	}()
	return reader, func() {
		cancel()
		_ = reader.Close()
		_ = writer.Close()
		<-done
	}, nil
}

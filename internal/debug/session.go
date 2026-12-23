// Package debug owns a single, private Delve DAP session.
package debug

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/google/go-dap"
)

// Location identifies a compiled source line.
type Location struct {
	Path string
	Line int
}

// Stop is a one-based source position and a snapshot of the top frame.
type Stop struct {
	Path, Reason  string
	Line          int
	Locals        []string
	MissingThread bool
}

// Command controls a paused session.
type Command string

// Delve accepts one of these commands at each stop.
const (
	Continue Command = "continue"
	StepInto Command = "stepIn"
	StepOver Command = "next"
)

// Session links a compiled executable and source breakpoints to Delve.
type Session struct {
	Binary, Dir string
	Args        []string
	Breakpoints []Breakpoints
	Commands    <-chan Command
	Input       *os.File
	Terminal    *os.File // Optional controlling slave. Redirect only the debuggee streams.
	Env         []string
	ReapSession func(int) error
	PauseInput  func(bool)
	Running     func()
	Paused      func(Stop)
	Output      func(string)
}

// Run supervises Delve until termination or cancellation. It invokes callbacks serially.
func (s Session) Run(ctx context.Context) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}
	// A private directory keeps the socket inaccessible to other users.
	dir, err := os.MkdirTemp("", "tgo-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(dir)) }()
	path := filepath.Join(dir, "d")
	listener, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		return err
	}
	// Closing the listener from any of these paths unblocks Accept. The
	// other close calls may see an already closed socket.
	closeListener := func() { _ = listener.Close() }
	defer closeListener()
	cmd := exec.Command("dlv", "dap", "--client-addr=unix:"+path)
	cmd.Dir = s.Dir
	if s.Input != nil {
		cmd.Stdin = s.Input
	}
	if s.Terminal != nil {
		cmd.Stdin = s.Terminal
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
		cmd.Env = append(cmd.Environ(), s.Env...)
	}
	cmd.WaitDelay = 2 * time.Second
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting Delve: %w", err)
	}
	if s.ReapSession != nil {
		defer func() { err = errors.Join(err, s.ReapSession(cmd.Process.Pid)) }()
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); closeListener() }()
	defer func() {
		var waitErr error
		select {
		case waitErr = <-done:
		case <-time.After(2 * time.Second):
			waitErr = errors.Join(cmd.Process.Kill(), <-done)
		}
		if waitErr != nil {
			err = errors.Join(err, fmt.Errorf("waiting for Delve: %w", waitErr))
		}
		if err != nil && log.Len() > 0 {
			err = fmt.Errorf("%w\n%s", err, log.String())
		}
	}()
	cancelAccept := context.AfterFunc(ctx, closeListener)
	defer cancelAccept()
	if err := listener.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		return err
	}
	conn, err := listener.Accept()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("connect to Delve: %w", err)
	}
	return s.serve(ctx, conn)
}

func readMessage(r *bufio.Reader) (dap.Message, error) {
	data, err := dap.ReadBaseMessage(r)
	if err != nil {
		return nil, err
	}
	msg, err := dap.DecodeProtocolMessage(data)
	// go-dap's int field conflates a missing or null exitCode with zero.
	// Only an explicit zero establishes successful program completion.
	if exited, ok := msg.(*dap.ExitedEvent); ok && err == nil && exited.Body.ExitCode == 0 {
		var event struct {
			Body struct{ ExitCode *int }
		}
		if err := json.Unmarshal(data, &event); err != nil {
			return nil, err
		}
		if event.Body.ExitCode == nil {
			exited.Body.ExitCode = -1
		}
	}
	return msg, err
}

type args map[string]any

func (s Session) serve(ctx context.Context, conn net.Conn) error {
	ctx, cancel := context.WithCancel(ctx)

	seq := 0
	send := func(command string, a args) error {
		if command != "disconnect" && ctx.Err() != nil {
			return ctx.Err()
		}
		seq++
		b, err := json.Marshal(args{"seq": seq, "type": "request", "command": command, "arguments": a})
		if err != nil {
			return err
		}
		if err := conn.SetWriteDeadline(time.Now().Add(3 * time.Second)); err != nil {
			return err
		}
		return dap.WriteBaseMessage(conn, b)
	}
	messages := make(chan dap.Message)
	failed := make(chan error, 1)
	readerDone := make(chan struct{})
	defer func() {
		cancel()
		_ = conn.Close()
		<-readerDone
	}()
	go func() {
		defer close(readerDone)
		r := bufio.NewReader(conn)
		for {
			msg, err := readMessage(r)
			if err != nil {
				failed <- err
				return
			}
			select {
			case messages <- msg:
			case <-ctx.Done():
				return
			}
		}
	}()
	// Best effort after termination or a broken connection. Run still reaps the child.
	defer func() { _ = send("disconnect", args{"terminateDebuggee": true}) }()
	// Delve replaces all breakpoints in a source per request. Keep only
	// one outstanding and require its acknowledgement before proceeding.
	pending := s.Breakpoints
	locations := make(map[int]Location)
	var request int
	var initialized bool
	const entryFunction = "main.main"
	var entryRequest int
	var enteringMain bool
	configure := func() error {
		if len(pending) == 0 {
			return send("configurationDone", args{})
		}
		err := send("setBreakpoints", pending[0].arguments())
		request = seq
		return err
	}
	err := send("initialize", args{"adapterID": "go", "linesStartAt1": true, "columnsStartAt1": true, "pathFormat": "path"})
	var stop Stop
	var thread, probe int
	var continued bool
	var commands <-chan Command
	var exited *dap.ExitedEvent
	for err == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-failed:
			return fmt.Errorf("lost connection to Delve: %w", e)
		case command, ok := <-commands:
			if !ok {
				return context.Canceled
			}
			commands = nil
			if s.PauseInput != nil {
				s.PauseInput(false)
			}
			continued = command == Continue
			err = send(string(command), args{"threadId": thread})
		case msg := <-messages:
			switch m := msg.(type) {
			case *dap.ErrorResponse:
				message := m.Message
				if m.Body.Error != nil && m.Body.Error.Format != "" {
					message = m.Body.Error.Format
				}
				if m.RequestSeq == request && request != 0 {
					return pending[0].relativeTo(s.Dir).failure(message)
				}
				if m.Command == "launch" {
					message += "\nOn macOS check Xcode Command Line Tools and debugger permissions."
				}
				return fmt.Errorf("debugger %s: %s", m.Command, message)
			case *dap.InitializeResponse:
				launch := args{"mode": "exec", "program": s.Binary, "args": s.Args, "cwd": s.Dir}
				if s.Terminal == nil {
					launch["outputMode"] = "remote"
				} else {
					path := s.Terminal.Name()
					launch["stdinFrom"], launch["stdoutTo"], launch["stderrTo"] = path, path, path
				}
				err = send("launch", launch)
			case *dap.InitializedEvent:
				if initialized {
					return errors.New("duplicate initialization from Delve")
				}
				initialized = true
				if len(pending) == 0 {
					// Stop once, even if main calls itself recursively.
					err = send("setFunctionBreakpoints", args{"breakpoints": []dap.FunctionBreakpoint{{Name: entryFunction, HitCondition: "== 1"}}})
					entryRequest = seq
				} else {
					err = configure()
				}
			case *dap.SetFunctionBreakpointsResponse:
				if entryRequest == 0 || m.RequestSeq != entryRequest || len(m.Body.Breakpoints) != 1 || !m.Body.Breakpoints[0].Verified {
					return errors.New("could not set the Delve entry breakpoint in main.main")
				}
				enteringMain = true
				entryRequest = 0
				err = configure()
			case *dap.SetBreakpointsResponse:
				if request == 0 || request != m.RequestSeq {
					return fmt.Errorf("unexpected breakpoint response from Delve for request %d", m.RequestSeq)
				}
				if err := pending[0].relativeTo(s.Dir).verify(m.Body.Breakpoints); err != nil {
					return err
				}
				for i, point := range m.Body.Breakpoints {
					if point.Id <= 0 {
						continue
					}
					loc := Location{pending[0].Path, pending[0].Lines[i]}
					if point.Line > 0 {
						loc.Line = point.Line
					}
					if point.Source != nil && point.Source.Path != "" {
						loc.Path = point.Source.Path
					}
					locations[point.Id] = loc
				}
				pending = pending[1:]
				request = 0
				err = configure()
			case *dap.ConfigurationDoneResponse, *dap.ContinueResponse:
				if s.Running != nil {
					s.Running()
				}
			case *dap.StoppedEvent:
				if s.PauseInput != nil {
					s.PauseInput(true)
				}
				checkInterrupt := continued && s.Terminal != nil && m.Body.ThreadId == 0 && m.Body.Reason == "breakpoint" && m.Body.AllThreadsStopped && m.Body.Description == "" && m.Body.Text == ""
				continued, probe = false, 0
				thread = m.Body.ThreadId
				stop = Stop{Reason: strings.TrimSpace(m.Body.Reason + " " + m.Body.Text)}
				// On Darwin a real breakpoint can arrive without a goroutine.
				// Delve gives stackTrace(0) a synthetic frame with line -1.
				// Use only its acknowledged hit, never another goroutine's locals.
				if thread <= 0 {
					if len(m.Body.HitBreakpointIds) == 1 {
						loc := locations[m.Body.HitBreakpointIds[0]]
						stop.Path, stop.Line = loc.Path, loc.Line
					}
					stop.MissingThread = true
					stop.Locals = []string{"Goroutine unavailable. Continue or Stop."}
					if checkInterrupt && stop.Path != "" {
						err = send("stackTrace", args{"threadId": thread, "levels": 2})
						probe = seq
						continue
					}
					s.Paused(stop)
					commands = s.Commands
					continue
				}
				err = send("stackTrace", args{"threadId": thread, "levels": 1})
			case *dap.StackTraceResponse:
				if probe != 0 && probe == m.RequestSeq {
					probe = 0
					// Darwin debugserver may report the next breakpoint while a
					// runtime thread is still sleeping. Only finish the user's
					// Continue once, never across another unresolved stop.
					frames := m.Body.StackFrames
					if len(frames) == 2 && frames[0].Name == "???" && frames[0].Line == -1 && strings.TrimSuffix(frames[1].Name, ".abi0") == "runtime.pthread_cond_wait_trampoline" {
						if s.PauseInput != nil {
							s.PauseInput(false)
						}
						err = send(string(Continue), args{"threadId": thread})
						continue
					}
					s.Paused(stop)
					commands = s.Commands
					continue
				}
				if len(m.Body.StackFrames) == 0 {
					return errors.New("empty stack trace from Delve")
				}
				frame := m.Body.StackFrames[0]
				if frame.Source != nil {
					stop.Path = frame.Source.Path
				}
				stop.Line = frame.Line
				if enteringMain && frame.Name == entryFunction {
					enteringMain = false
					if declarationOnly(ctx, s.Dir, stop.Path, stop.Line) {
						if s.PauseInput != nil {
							s.PauseInput(false)
						}
						err = send(string(StepOver), args{"threadId": thread})
						continue
					}
				}
				err = send("scopes", args{"frameId": frame.Id})
			case *dap.ScopesResponse:
				ref := 0
				for _, scope := range m.Body.Scopes {
					if strings.HasPrefix(scope.Name, "Locals") {
						ref = scope.VariablesReference
						break
					}
				}
				if ref == 0 {
					s.Paused(stop)
					commands = s.Commands
					break
				}
				err = send("variables", args{"variablesReference": ref})
			case *dap.VariablesResponse:
				for _, v := range m.Body.Variables {
					stop.Locals = append(stop.Locals, v.Name+" = "+v.Value)
				}
				s.Paused(stop)
				commands = s.Commands
			case *dap.OutputEvent:
				s.Output(m.Body.Output)
			case *dap.ExitedEvent:
				// Keep draining output until the adapter ends the session.
				if exited != nil {
					return errors.New("duplicate program exit from Delve")
				}
				exited = m
			case *dap.TerminatedEvent:
				if request != 0 {
					return pending[0].relativeTo(s.Dir).failure("Delve terminated before confirming breakpoints")
				}
				if exited == nil || exited.Body.ExitCode < 0 {
					return errors.New("program exit status unknown")
				}
				if code := exited.Body.ExitCode; code != 0 {
					return fmt.Errorf("exit status %d", code)
				}
				return nil
			}
		}
	}
	return err
}

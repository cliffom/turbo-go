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
	"time"

	"github.com/google/go-dap"
)

// Stop is a one-based source position and a snapshot of the top frame.
type Stop struct {
	Path, Reason string
	Line         int
	Locals       []string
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
	Binary, File, Dir string
	Lines             []int
	Commands          <-chan Command
	Paused            func(Stop)
	Output            func(string)
}

// Run supervises Delve until termination or cancellation. It invokes callbacks serially.
func (s Session) Run(ctx context.Context) (err error) {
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
	if s.Dir == "" {
		s.Dir = filepath.Dir(s.File)
	}
	cmd.Dir = s.Dir
	cmd.WaitDelay = 2 * time.Second
	var log bytes.Buffer
	cmd.Stdout = &log
	cmd.Stderr = &log
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("starting Delve: %w", err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait(); closeListener() }()
	defer func() {
		select {
		case waitErr := <-done:
			if err == nil {
				err = waitErr
			}
		case <-time.After(2 * time.Second):
			killErr := cmd.Process.Kill()
			waitErr := <-done
			err = errors.Join(err, killErr, waitErr)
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
		return fmt.Errorf("connect to Delve: %w", err)
	}
	defer func() { _ = conn.Close() }()
	return s.serve(ctx, conn)
}

type args map[string]any

func (s Session) serve(ctx context.Context, conn net.Conn) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	seq := 0
	send := func(command string, a args) error {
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
	// Best effort after termination or a broken connection. Run still reaps the child.
	defer func() { _ = send("disconnect", args{"terminateDebuggee": true}) }()
	messages := make(chan dap.Message)
	failed := make(chan error, 1)
	go func() {
		r := bufio.NewReader(conn)
		for {
			msg, err := dap.ReadProtocolMessage(r)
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
	err := send("initialize", args{"adapterID": "go", "linesStartAt1": true, "columnsStartAt1": true, "pathFormat": "path"})
	var stop Stop
	var thread int
	var commands <-chan Command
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
			err = send(string(command), args{"threadId": thread})
		case msg := <-messages:
			switch m := msg.(type) {
			case *dap.ErrorResponse:
				if m.Body.Error != nil {
					message := m.Body.Error.Format
					if m.Command == "launch" {
						message += "\nOn macOS check Xcode Command Line Tools and debugger permissions."
					}
					return errors.New(message)
				}
				return errors.New(m.Message)
			case *dap.InitializeResponse:
				err = send("launch", args{"mode": "exec", "program": s.Binary, "cwd": s.Dir, "outputMode": "remote"})
			case *dap.InitializedEvent:
				var points []dap.SourceBreakpoint
				for _, line := range s.Lines {
					points = append(points, dap.SourceBreakpoint{Line: line})
				}
				err = send("setBreakpoints", args{"source": dap.Source{Path: s.File}, "breakpoints": points})
			case *dap.SetBreakpointsResponse:
				if len(m.Body.Breakpoints) != len(s.Lines) {
					return errors.New("incomplete breakpoint response from Delve")
				}
				for i, b := range m.Body.Breakpoints {
					if !b.Verified {
						return fmt.Errorf("breakpoint on line %d: %s", s.Lines[i], b.Message)
					}
				}
				err = send("configurationDone", args{})
			case *dap.StoppedEvent:
				thread = m.Body.ThreadId
				stop = Stop{Reason: strings.TrimSpace(m.Body.Reason + " " + m.Body.Text)}
				err = send("stackTrace", args{"threadId": thread, "levels": 1})
			case *dap.StackTraceResponse:
				if len(m.Body.StackFrames) == 0 {
					return errors.New("empty stack trace from Delve")
				}
				frame := m.Body.StackFrames[0]
				if frame.Source != nil {
					stop.Path = frame.Source.Path
				}
				stop.Line = frame.Line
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
			case *dap.TerminatedEvent:
				return nil
			}
		}
	}
	return err
}

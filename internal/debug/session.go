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

// Stop is an immutable pause snapshot. Execution stays fixed while
// Path, Line and Locals follow the inspected frame.
type Stop struct {
	Path, Reason  string
	Line          int
	Locals        []string
	MissingThread bool
	Results       []Value
	Evaluating    bool
	Pause         PauseID
	// Commands belongs to this pause alone. A delayed step cannot reach a later stop.
	Commands  chan Command
	Thread    int
	Execution Location
	Frames    []Frame
	More      bool
	Selected  FrameID
	Revision  uint64
	Scope     Scope
	Problem   string
}

// Command controls a paused session.
type Command string

// Delve accepts one of these commands at each stop.
const (
	Continue Command = "continue"
	StepInto Command = "stepIn"
	StepOver Command = "next"
	StepOut  Command = "stepOut"
)

// Session links a compiled executable and source breakpoints to Delve.
type Session struct {
	Binary, Dir string
	Args        []string
	Breakpoints []Breakpoints
	Retired     func(PauseID)
	Inspect     <-chan Inspection
	Inspected   func(Stop)
	Input       *os.File
	Terminal    *os.File // Optional controlling slave. Redirect only the debuggee streams.
	Env         []string
	ReapSession func(int) error
	PauseInput  func(bool)
	Running     func()
	Paused      func(Stop)
	Output      func(string)
}

// LaunchError identifies failures starting the debugger or its program.
type LaunchError string

func (e LaunchError) Error() string { return string(e) }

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
		if errors.Is(err, exec.ErrNotFound) {
			return fmt.Errorf("%w\nstarting Delve: %w", LaunchError("Delve missing. Reinstall Turbo Go\nwith dlv beside tgo."), err)
		}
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
	const (
		probeDepth        = 2
		unknownSourceLine = -1
	)
	var stop Stop
	var eval evaluations
	var nextEvaluation args
	var thread int
	var probe, loadMore bool
	pause := PauseID{Session: sessions.Add(1)}
	var work, execution pendingRequest
	resume := func(command Command) error {
		err := send(string(command), args{"threadId": thread})
		execution = pendingRequest{command: string(command), seq: seq}
		return err
	}
	inspect := func(command string, a args) error {
		err := send(command, a)
		work = pendingRequest{command, seq, time.After(inspectionTimeout)}
		return err
	}
	var continued bool
	var commands <-chan Command
	var exited *dap.ExitedEvent
	// Delve retains variable handles until resume. Request each scope once,
	// and read the newest queued selection only after completing this one.
	var locals map[FrameID]localSnapshot
	var selections <-chan Inspection
	publish := func(problem string) {
		kind := work.command
		work = pendingRequest{}
		if problem != "" {
			// Delve can retain frame handles even after a page timed out.
			if kind == stackRequest {
				stop.More = false
			}
			stop.Problem = display(problem)
			if len(stop.Frames) == 0 || kind != stackRequest {
				stop.Locals = []string{stop.Problem}
			}
		}

		probe = false
		if stop.Selected != 0 && (kind == scopesRequest || kind == variablesRequest) {
			locals[stop.Selected] = localSnapshot{stop.Scope, stop.Locals, stop.Problem}
		}
		if loadMore {
			loadMore = false
			err = inspect(stackRequest, args{"threadId": thread, "startFrame": len(stop.Frames), "levels": stop.pageSize()})
			return
		}
		if params, ok := eval.next(&stop); ok {
			// Let the UI use fresh caller locals while watches are in flight.
			if kind != evaluateRequest {
				partial := stop
				partial.Evaluating = true
				s.Inspected(partial)
			}
			nextEvaluation = params
			return
		}
		if s.Inspected != nil {
			selections = s.Inspect
		}
		if stop.Revision == 0 {
			stop.Commands = make(chan Command, 1)
			commands = stop.Commands
			s.Paused(stop)
		} else {
			s.Inspected(stop)
		}
	}
	invalidate := func() {
		if commands != nil && s.Retired != nil {
			s.Retired(stop.Pause)
		}
		commands, selections = nil, nil
		locals = nil
		eval = evaluations{}
		nextEvaluation = nil
		loadMore = false
		work = pendingRequest{}
		probe = false
		stop = Stop{}
	}
	retire := func() {
		if commands != nil && s.PauseInput != nil {
			s.PauseInput(true)
		}
		invalidate()
	}
	defer retire() // Revoke a published pause before disconnect, even on protocol failure.
	selectFrame := func(q Inspection) {
		if q.Pause != stop.Pause || q.Revision <= stop.Revision {
			return
		}
		for _, f := range stop.Frames {
			if f.ID != q.Frame {
				continue
			}
			nextEvaluation = nil
			selections = nil
			stop.Revision = q.Revision
			stop.Problem = ""
			stop.Results = nil
			eval.pending = q.Expressions[:min(len(q.Expressions), MaxWatches+1)]
			loadMore = q.More && stop.More
			stop.selectFrame(f)
			if cached, ok := locals[f.ID]; ok {
				stop.Scope, stop.Locals, stop.Problem = cached.scope, cached.lines, cached.problem
				publish("")
			} else {
				err = inspect(scopesRequest, args{"frameId": f.ID})
			}
			break
		}
	}
	for err == nil {
		// Finish a single in-flight request, then give a newer selection
		// priority over the rest of the previous frame's watches.
		if nextEvaluation != nil {
			select {
			case q, ok := <-s.Inspect:
				if ok {
					selectFrame(q)
					continue
				}
			default:
			}
			err = inspect(evaluateRequest, nextEvaluation)
			nextEvaluation = nil
			continue
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case e := <-failed:
			return fmt.Errorf("lost connection to Delve: %w", e)
		case <-work.timeout:
			if work.command == evaluateRequest {
				eval.complete(&stop, "Evaluation timed out")
				publish("")
				continue
			}
			publish("Inspection timed out")
		case q, ok := <-selections:
			if !ok {
				selections = nil
				continue
			}
			selectFrame(q)
		case command, ok := <-commands:
			if !ok {
				return context.Canceled
			}
			commands = nil // The UI already left the pause.
			invalidate()
			if s.PauseInput != nil {
				s.PauseInput(false)
			}
			continued = command == Continue
			err = resume(command)
		case msg := <-messages:
			if r, ok := msg.(dap.ResponseMessage); ok {
				// After the first stop, only a current execution or inspection
				// reply may affect this session. Startup validates breakpoints separately.
				if pause.Number != 0 {
					// Delve omits the command on internal errors. Only the
					// outstanding sequence can supply it, never a stale reply.
					if failure, ok := msg.(*dap.ErrorResponse); ok && failure.Command == "" && failure.RequestSeq != 0 {
						switch failure.RequestSeq {
						case execution.seq:
							failure.Command = execution.command
						case work.seq:
							failure.Command = work.command
						}
					}
					if execution.accepts(msg) {
						execution = pendingRequest{}
					} else if !work.accepts(msg) {
						continue
					}
				} else {
					switch r.GetResponse().Command {
					case stackRequest, scopesRequest, variablesRequest, evaluateRequest:
						continue
					}
				}
			}
			switch m := msg.(type) {
			case *dap.ErrorResponse:
				message := m.Message
				if m.Body.Error != nil && m.Body.Error.Format != "" {
					message = m.Body.Error.Format
				}
				if work.accepts(m) {
					if work.command == evaluateRequest {
						eval.complete(&stop, message)
						publish("")
					} else {
						publish("Inspection unavailable: " + message)
					}
					continue
				}
				if m.RequestSeq == request && request != 0 {
					return pending[0].relativeTo(s.Dir).failure(message)
				}
				if m.Command == "launch" {
					return LaunchError("debugger launch: " + message)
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
				if exited != nil {
					continue
				}
				if request != 0 {
					return pending[0].relativeTo(s.Dir).failure("Delve stopped before confirming breakpoints")
				}
				if entryRequest != 0 {
					return errors.New("debugger stopped before confirming the entry breakpoint")
				}
				if s.PauseInput != nil {
					s.PauseInput(true)
				}
				invalidate()
				execution = pendingRequest{}
				pause.Number++
				locals = make(map[FrameID]localSnapshot)
				thread = m.Body.ThreadId
				stop = Stop{Pause: pause, Thread: thread, Reason: strings.TrimSpace(m.Body.Reason + " " + m.Body.Text)}
				probe = continued && s.Terminal != nil && thread == 0 && m.Body.Reason == "breakpoint" && m.Body.AllThreadsStopped && m.Body.Description == "" && m.Body.Text == "" && len(m.Body.HitBreakpointIds) == 1 && locations[m.Body.HitBreakpointIds[0]].Path != ""
				continued = false
				if probe {
					stop.MissingThread = true
					stop.Execution = locations[m.Body.HitBreakpointIds[0]]
					stop.Path, stop.Line = stop.Execution.Path, stop.Execution.Line
					err = inspect(stackRequest, args{"threadId": thread, "levels": probeDepth})
					continue
				}
				if thread <= 0 {
					if len(m.Body.HitBreakpointIds) == 1 {
						stop.Execution = locations[m.Body.HitBreakpointIds[0]]
						stop.Path, stop.Line = stop.Execution.Path, stop.Execution.Line
					}
					stop.MissingThread = true
					publish("Goroutine unavailable. Continue or Stop.")
					continue
				}
				err = inspect(stackRequest, args{"threadId": thread, "levels": stop.pageSize()})
			case *dap.StackTraceResponse:
				if probe {
					// A Darwin runtime thread can report the next breakpoint
					// while still sleeping. Finish only the explicit Continue.
					frames := m.Body.StackFrames
					if len(frames) == probeDepth && frames[0].Name == "???" && frames[0].Line == unknownSourceLine && strings.TrimSuffix(frames[1].Name, ".abi0") == "runtime.pthread_cond_wait_trampoline" {
						invalidate()
						if s.PauseInput != nil {
							s.PauseInput(false)
						}
						err = resume(Continue)
						continue
					}
					publish("Goroutine unavailable. Continue or Stop.")
					continue
				}
				stop.Problem = ""
				stop.extend(m.Body)
				if len(stop.Frames) == 0 {
					publish("Stack unavailable")
					continue
				}
				if stop.Revision != 0 {
					if stop.Problem == "" {
						stop.Problem = locals[stop.Selected].problem
					}
					publish("")
					continue
				}
				frame := stop.Frames[0]
				stop.Execution = frame.Location
				stop.selectFrame(frame)
				if enteringMain && frame.Function == entryFunction {
					enteringMain = false
					if declarationOnly(ctx, s.Dir, stop.Path, stop.Line) {
						invalidate()
						if s.PauseInput != nil {
							s.PauseInput(false)
						}
						err = resume(StepOver)
						continue
					}
				}
				err = inspect(scopesRequest, args{"frameId": frame.ID})
			case *dap.ScopesResponse:
				ref := 0
				for _, scope := range m.Body.Scopes {
					if strings.HasPrefix(scope.Name, "Locals") {
						ref = scope.VariablesReference
						break
					}
				}
				if ref <= 0 {
					publish("Locals unavailable")
					continue
				}
				err = inspect(variablesRequest, args{"variablesReference": ref, "count": maxLocals + 1})
			case *dap.VariablesResponse:
				if m.Body.Variables == nil {
					publish("Locals unavailable")
					continue
				}
				stop.variables(m.Body.Variables)
				publish("")
			case *dap.EvaluateResponse:
				eval.complete(&stop, m.Body.Result)
				publish("")
			case *dap.OutputEvent:
				s.Output(m.Body.Output)
			case *dap.ExitedEvent:
				// Keep draining output until the adapter ends the session.
				if exited != nil {
					return errors.New("duplicate program exit from Delve")
				}
				retire()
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

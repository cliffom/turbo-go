package debug

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"os"
	"testing"
	"time"

	"github.com/google/go-dap"
)

type adapter struct {
	t *testing.T
	net.Conn
	reader   *bufio.Reader
	stops    chan Stop
	commands chan Command
	done     chan struct{}
	err      error
}

func scripted(t *testing.T, s Session) *adapter {
	t.Helper()
	client, peer := net.Pipe()
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	a := &adapter{t, peer, bufio.NewReader(peer), make(chan Stop, 4), nil, make(chan struct{}), nil}

	s.Paused = func(p Stop) { a.stops <- p }
	ctx, cancel := context.WithCancel(t.Context())
	go func() { defer close(a.done); a.err = s.serve(ctx, client) }()
	t.Cleanup(func() { cancel(); _ = peer.Close(); <-a.done })
	a.read("initialize")
	return a
}

func (a *adapter) read(want string) dap.RequestMessage {
	a.t.Helper()
	msg, err := dap.ReadProtocolMessage(a.reader)
	req, ok := msg.(dap.RequestMessage)
	if err != nil || !ok || req.GetRequest().Command != want {
		a.t.Fatalf("want %s, got %+v (%v)", want, msg, err)
	}
	return req
}

func (a *adapter) send(msg any) {
	a.t.Helper()
	data, err := json.Marshal(msg)
	if err != nil {
		a.t.Fatal(err)
	}
	if err = dap.WriteBaseMessage(a.Conn, data); err != nil {
		a.t.Fatal(err)
	}
}

func (a *adapter) reply(req dap.RequestMessage, body args) {
	a.t.Helper()
	r := req.GetRequest()
	a.send(args{"type": "response", "command": r.Command, "request_seq": r.Seq, "success": true, "body": body})
}

func (a *adapter) stop(thread int) {
	a.send(args{"type": "event", "event": "stopped", "body": args{"reason": "breakpoint", "threadId": thread, "allThreadsStopped": true}})
}

func (a *adapter) pause() Stop {
	a.t.Helper()
	select {
	case s := <-a.stops:
		a.commands = s.Commands
		return s
	case <-time.After(5 * time.Second):
		a.t.Fatal("no pause")
		return Stop{}
	}
}

// TestTerminal/delve occasionally reports thread 0 after Continue.
// Its stack has line -1 and scopes fails with "Unable to find enclosing function".
func TestMissingGoroutine(t *testing.T) {
	a := scripted(t, Session{Breakpoints: []Breakpoints{{Path: "main.go", Lines: []int{8}}}})
	a.send(args{"type": "response", "command": "initialize", "request_seq": 1, "success": true})
	a.read("launch")
	a.send(args{"type": "event", "event": "initialized"})
	a.reply(a.read("setBreakpoints"), args{"breakpoints": []dap.Breakpoint{{Id: 2, Verified: true, Line: 9}}})
	a.read("configurationDone")
	a.send(args{"type": "event", "event": "stopped", "body": args{"reason": "breakpoint", "threadId": 0, "allThreadsStopped": true, "hitBreakpointIds": []int{2}}})
	select {
	case p := <-a.stops:
		a.commands = p.Commands
		if p.Path != "main.go" || p.Line != 9 || len(p.Locals) != 1 {
			t.Fatal(p)
		}
	case <-time.After(time.Second):
		t.Fatal("expected acknowledged breakpoint without stackTrace(0)")
	}
	a.commands <- Continue
	a.read(string(Continue))
}

func TestTerminalInterruptDuringContinue(t *testing.T) {
	paused := make(chan bool, 5)
	a := scripted(t, Session{PauseInput: func(v bool) { paused <- v }, Terminal: os.Stdin, Breakpoints: []Breakpoints{{Path: "main.go", Lines: []int{8}}}})
	a.send(args{"type": "response", "command": "initialize", "request_seq": 1, "success": true})
	a.read("launch")
	a.send(args{"type": "event", "event": "initialized"})
	a.reply(a.read("setBreakpoints"), args{"breakpoints": []dap.Breakpoint{{Id: 2, Verified: true, Line: 9}}})
	a.read("configurationDone")
	frame := args{"stackFrames": []dap.StackFrame{{Id: 1000, Name: "main.main", Line: 9}}}
	a.stop(1)
	a.reply(a.read(stackRequest), frame)
	a.reply(a.read(scopesRequest), args{})
	a.pause()
	a.commands <- Continue
	a.read(string(Continue))
	a.send(args{"type": "event", "event": "stopped", "body": args{"reason": "breakpoint", "threadId": 0, "allThreadsStopped": true, "hitBreakpointIds": []int{2}}})
	trace := a.read(stackRequest)
	if len(paused) != 3 || !<-paused || <-paused || !<-paused {
		t.Fatal("terminal input active during probe")
	}
	a.reply(trace, args{"stackFrames": []dap.StackFrame{{Id: 1000, Name: "???", Line: -1}, {Id: 1001, Name: "runtime.pthread_cond_wait_trampoline"}}})
	a.read(string(Continue))
	if len(paused) != 1 || <-paused {
		t.Fatal("input not resumed")
	}
	a.stop(1)
	a.reply(a.read(stackRequest), frame)
	a.reply(a.read(scopesRequest), args{})
	if p := a.pause(); p.Line != 9 || p.MissingThread {
		t.Fatal(p)
	}
}

func TestInspectionLifetime(t *testing.T) {
	var prior PauseID
	for range 2 {
		requests := make(chan Inspection, 3)
		results := make(chan Stop, 3)
		a := scripted(t, Session{Inspect: requests, Inspected: func(p Stop) { results <- p }})
		a.stop(7)
		trace := a.read(stackRequest)
		a.reply(trace, args{"stackFrames": []dap.StackFrame{{Id: 1000, Line: 2}, {Id: 1001, Line: 9}}, "totalFrames": 3})
		a.reply(a.read(scopesRequest), args{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: 11}}})
		a.reply(a.read(variablesRequest), args{"variables": []dap.Variable{{Name: "n", Value: "42"}}})
		p := a.pause()
		if !p.More || p.Pause.Session == prior.Session || p.Selected != 1000 || p.Scope.Values[0].Text != "42" {
			t.Fatal(p)
		}
		requests <- Inspection{Pause: prior, Revision: 99, Frame: 1000}
		requests <- Inspection{Pause: p.Pause, Revision: 1, Frame: 999}
		requests <- Inspection{Pause: p.Pause, Revision: 2, Frame: 1000, More: true}
		page := a.read(stackRequest).(*dap.StackTraceRequest)
		if page.Arguments.StartFrame != 2 || page.Arguments.Levels != stackPage {
			t.Fatal(page)
		}
		a.reply(page, args{"stackFrames": []dap.StackFrame{{Id: 1002, Line: 13}}})
		receive := func() Stop {
			select {
			case r := <-results:
				return r
			case <-time.After(time.Second):
				t.Fatal("missing inspection")
				return Stop{}
			}
		}
		if r := receive(); r.More || len(r.Frames) != 3 || len(p.Frames) != 2 {
			t.Fatal(r)
		}
		selectFrame := func(rev uint64, id FrameID) dap.RequestMessage {
			requests <- Inspection{Pause: p.Pause, Revision: rev, Frame: id}
			req := a.read(scopesRequest).(*dap.ScopesRequest)
			if req.Arguments.FrameId != int(id) {
				t.Fatal(req)
			}
			return req
		}
		requests <- Inspection{Pause: p.Pause, Revision: 3, Frame: 1000}
		if cached := receive(); cached.Revision != 3 || cached.Locals[0] != "n = 42" {
			t.Fatal(cached)
		}
		current := selectFrame(4, 1001)
		a.reply(trace, args{})
		a.reply(current, args{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: 12}}})
		a.reply(a.read(variablesRequest), args{"variables": []dap.Variable{{Name: "n", Value: "7"}}})
		if r := receive(); r.Revision != 4 || r.Line != 9 || r.Execution.Line != 2 || r.Selected != 1001 || r.Locals[0] != "n = 7" {
			t.Fatal(r)
		}
		for rev := uint64(5); rev < 105; rev++ {
			id := FrameID(1000 + rev%2)
			requests <- Inspection{Pause: p.Pause, Revision: rev, Frame: id}
			if r := receive(); r.Selected != id || r.Revision != rev || len(r.Locals) != 1 {
				t.Fatal(r)
			}
		}
		late := selectFrame(105, 1002)
		a.commands <- StepOver
		if r := a.read(string(StepOver)).(*dap.NextRequest); r.Arguments.ThreadId != 7 {
			t.Fatal(r)
		}
		a.stop(8)
		next := a.read(stackRequest)
		a.reply(late, args{})
		a.reply(next, args{})
		if r := a.pause(); r.Pause == p.Pause || r.Thread != 8 || r.Problem == "" || len(r.Frames) > 0 || len(results) > 0 {
			t.Fatal(r)
		}
		prior = p.Pause
	}
}

func TestPageDuringSelection(t *testing.T) {
	requests := make(chan Inspection, 1)
	results := make(chan Stop, 2)
	a := scripted(t, Session{Inspect: requests, Inspected: func(p Stop) { results <- p }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}, {Id: 2}}, "totalFrames": 3})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	requests <- Inspection{Pause: p.Pause, Revision: 1, Frame: 2}
	scopes := a.read(scopesRequest)
	requests <- Inspection{Pause: p.Pause, Revision: 2, Frame: 2, More: true}
	a.reply(scopes, args{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: 12}}})
	a.reply(a.read(variablesRequest), args{"variables": []dap.Variable{{Name: "n", Value: "7"}}})
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 3}}})
	for range 2 {
		select {
		case r := <-results:
			if r.Selected != 2 || len(r.Locals) != 1 || r.Locals[0] != "n = 7" {
				t.Fatal(r)
			}
		case <-time.After(time.Second):
			t.Fatal("pending locals lost")
		}
	}
}

func TestCoalescedPageWithUnavailableLocals(t *testing.T) {
	q := make(chan Inspection, 1)
	results := make(chan Stop, 1)
	a := scripted(t, Session{Inspect: q, Inspected: func(p Stop) { results <- p }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}, {Id: 2}}, "totalFrames": 3})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	q <- Inspection{Pause: p.Pause, Revision: 2, Frame: 2, More: true}
	a.reply(a.read(scopesRequest), args{})
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 3}}})
	for rev := uint64(2); rev <= 4; rev++ {
		if rev > 2 {
			q <- Inspection{Pause: p.Pause, Revision: rev, Frame: FrameID(2 - rev%2)}
		}
		select {
		case r := <-results:
			if r.Problem == "" || len(r.Frames) != 3 || r.Revision != rev {
				t.Fatal(r)
			}
		case <-time.After(time.Second):
			t.Fatal("missing page or cached error")
		}
	}
}

func TestStepOutStopsAtBreakpoint(t *testing.T) {
	a := scripted(t, Session{})
	for _, thread := range []int{5, 7} {
		a.stop(thread)
		a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1000, Line: thread}}})
		a.reply(a.read(scopesRequest), args{})
		if p := a.pause(); p.Line != thread || p.Thread != thread {
			t.Fatal(p)
		}
		if thread == 5 {
			a.commands <- StepOut
			if r := a.read(string(StepOut)).(*dap.StepOutRequest); r.Arguments.ThreadId != thread {
				t.Fatal(r)
			}
		}
	}
}

func TestStepOutRejected(t *testing.T) {
	for _, command := range []string{string(StepOut), ""} {
		a := scripted(t, Session{})
		a.stop(1)
		a.reply(a.read(stackRequest), args{})
		a.pause()
		a.commands <- StepOut
		req := a.read(string(StepOut))
		a.send(args{"type": "response", "command": command, "request_seq": req.GetRequest().Seq, "success": false, "message": "no caller"})
		a.read("disconnect")
		<-a.done
		if a.err == nil || a.err.Error() != "debugger "+string(StepOut)+": no caller" {
			t.Fatal(a.err)
		}
	}

}
func TestWrongInspectionCommand(t *testing.T) {
	a := scripted(t, Session{})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}}})
	req := a.read(scopesRequest)
	a.send(args{"type": "response", "command": string(StepOver), "request_seq": req.GetRequest().Seq, "success": false, "message": "wrong command"})
	a.reply(req, args{})
	a.pause()
}

func TestStaleInspectionAfterStep(t *testing.T) {
	a := scripted(t, Session{})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}}})
	req := a.read(scopesRequest)
	a.reply(req, args{})
	a.pause()
	a.commands <- StepOver
	a.read(string(StepOver))
	a.stop(1)
	trace := a.read(stackRequest)
	a.send(args{"type": "response", "command": string(StepOver), "request_seq": req.GetRequest().Seq, "success": false, "message": "stale"})
	a.reply(trace, args{})
	a.pause()
}

func TestSupersededStep(t *testing.T) {
	a := scripted(t, Session{})
	a.stop(1)
	a.reply(a.read(stackRequest), args{})
	a.pause()
	old := a.commands
	a.stop(2)
	trace := a.read(stackRequest)
	old <- StepOver
	a.reply(trace, args{})
	a.pause()
	if old == a.commands {
		t.Fatal("command queue reused across goroutines")
	}
	a.commands <- Continue
	a.read(string(Continue))
}

func TestExitRetiresPauseBeforeTermination(t *testing.T) {
	retired := make(chan PauseID, 1)
	a := scripted(t, Session{Retired: func(id PauseID) { retired <- id }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{})
	p := a.pause()
	a.send(args{"type": "event", "event": "exited", "body": args{"exitCode": 0}})
	select {
	case id := <-retired:
		if id != p.Pause {
			t.Fatal(id)
		}
	case <-time.After(time.Second):
		t.Fatal("pause survived exit")
	}
	a.send(args{"type": "event", "event": "terminated"})
	a.read("disconnect")
}

func TestRetireOnProtocolFailure(t *testing.T) {
	retired := make(chan PauseID, 1)
	a := scripted(t, Session{Retired: func(id PauseID) { retired <- id }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{})
	p := a.pause()
	a.send(args{"type": "event", "event": "terminated"})
	a.read("disconnect")
	select {
	case id := <-retired:
		if id != p.Pause {
			t.Fatal(id)
		}
	default:
		t.Fatal("pause survived disconnect")
	}
}

func TestBoundPageTimeout(t *testing.T) {
	q := make(chan Inspection, 1)
	results := make(chan Stop, 1)
	a := scripted(t, Session{Inspect: q, Inspected: func(p Stop) { results <- p }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}}, "totalFrames": 2})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	q <- Inspection{Pause: p.Pause, Frame: 1, Revision: 1, More: true}
	a.read(stackRequest)
	select {
	case r := <-results:
		if r.More || len(r.Frames) != 1 || r.Problem == "" {
			t.Fatal(r)
		}
	case <-time.After(inspectionTimeout + time.Second):
		t.Fatal("missing timeout")
	}
}

func TestIncompleteLocals(t *testing.T) {
	for _, v := range [][]dap.Variable{nil, {}} {
		a := scripted(t, Session{})
		a.stop(1)
		a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}}})
		a.reply(a.read(scopesRequest), args{"scopes": []dap.Scope{{Name: "Locals", VariablesReference: 1}}})
		a.reply(a.read(variablesRequest), args{"variables": v})
		if p := a.pause(); (p.Problem != "") != (v == nil) {
			t.Error(p)
		}
	}
}

func TestInitialStackBudget(t *testing.T) {
	a := scripted(t, Session{})
	a.stop(1)
	req := a.read(stackRequest).(*dap.StackTraceRequest)
	if req.Arguments.Levels != initialFrames {
		t.Fatal("want execution and caller only", req.Arguments)
	}
	a.reply(req, args{"stackFrames": []dap.StackFrame{{Id: 1}, {Id: 2}}})
	a.reply(a.read(scopesRequest), args{})
	if !a.pause().More {
		t.Fatal("missing pagination when total unknown")
	}
}

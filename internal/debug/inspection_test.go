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
}

func scripted(t *testing.T, s Session) *adapter {
	t.Helper()
	client, peer := net.Pipe()
	if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	a := &adapter{t, peer, bufio.NewReader(peer), make(chan Stop, 4), make(chan Command, 1)}
	s.Commands = a.commands
	s.Paused = func(p Stop) { a.stops <- p }
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- s.serve(ctx, client) }()
	t.Cleanup(func() { cancel(); _ = peer.Close(); <-done })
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
	a := scripted(t, Session{Terminal: os.Stdin, Breakpoints: []Breakpoints{{Path: "main.go", Lines: []int{8}}}})
	a.send(args{"type": "response", "command": "initialize", "request_seq": 1, "success": true})
	a.read("launch")
	a.send(args{"type": "event", "event": "initialized"})
	a.reply(a.read("setBreakpoints"), args{"breakpoints": []dap.Breakpoint{{Id: 2, Verified: true, Line: 9}}})
	a.read("configurationDone")
	frame := args{"stackFrames": []dap.StackFrame{{Id: 1000, Name: "main.main", Line: 9}}}
	a.stop(1)
	a.reply(a.read("stackTrace"), frame)
	a.reply(a.read("scopes"), args{})
	a.pause()
	a.commands <- Continue
	a.read(string(Continue))
	a.send(args{"type": "event", "event": "stopped", "body": args{"reason": "breakpoint", "threadId": 0, "allThreadsStopped": true, "hitBreakpointIds": []int{2}}})
	a.reply(a.read("stackTrace"), args{"stackFrames": []dap.StackFrame{{Id: 1000, Name: "???", Line: -1}, {Id: 1001, Name: "runtime.pthread_cond_wait_trampoline"}}})
	a.read(string(Continue))
	a.stop(1)
	a.reply(a.read("stackTrace"), frame)
	a.reply(a.read("scopes"), args{})
	if p := a.pause(); p.Line != 9 || p.MissingThread {
		t.Fatal(p)
	}
}

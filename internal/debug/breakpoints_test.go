package debug

import (
	"bufio"
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/google/go-dap"
)

// A scripted peer can interrupt initialization and send replies a healthy
// Delve won't produce. Read the actual requests, including disconnect.
func TestBreakpointProtocol(t *testing.T) {
	const response = `{"seq":4,"type":"response","command":"setBreakpoints","request_seq":4,"success":true,"body":{"breakpoints":`
	for _, tc := range []struct{ name, reply, want string }{
		{"cancel", "", ""},
		{"accepted", response + `[{"verified":true},{"verified":true}]}}`, ""},
		{"incomplete", response + `[{"verified":true}]}}`, "../lib/b.go:11: breakpoint rejected: incomplete"},
		{"unverified", response + `[{"verified":true},{"verified":false,"message":"no code"}]}}`, "../lib/b.go:11: unverified breakpoint: no code"},
		{"rejected", `{"type":"response","command":"setBreakpoints","request_seq":4,"success":false,"message":"bad file"}`, "../lib/b.go:7: breakpoint rejected: bad file"},
		{"stale", `{"type":"response","command":"setBreakpoints","request_seq":3,"success":true}`, "unexpected breakpoint response"},
		{"early stop", `{"type":"event","event":"stopped","body":{"reason":"breakpoint","threadId":1}}`, "../lib/b.go:7: breakpoint rejected"},
		{"early exit", `{"type":"event","event":"terminated"}`, "../lib/b.go:7: breakpoint rejected"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			client, peer := net.Pipe()
			defer func() { _ = peer.Close() }()
			if err := peer.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			s := Session{Dir: "/app/cmd", Breakpoints: []Breakpoints{
				{Path: "/app/cmd/a.go", Lines: []int{3}},
				{Path: "/app/lib/b.go", Lines: []int{7, 11}},
			}}
			go func() { done <- s.serve(ctx, client) }()
			r := bufio.NewReader(peer)
			read := func() dap.Message {
				t.Helper()
				msg, err := dap.ReadProtocolMessage(r)
				if err != nil {
					t.Fatal(err)
				}
				return msg
			}
			write := func(raw string) {
				t.Helper()
				if err := dap.WriteBaseMessage(peer, []byte(raw)); err != nil {
					t.Fatal(err)
				}
			}
			if _, ok := read().(*dap.InitializeRequest); !ok {
				t.Fatal("expected initialize")
			}
			write(`{"type":"response","command":"initialize","request_seq":1,"success":true}`)
			if _, ok := read().(*dap.LaunchRequest); !ok {
				t.Fatal("expected launch")
			}
			write(`{"type":"event","event":"initialized"}`)
			for i, b := range s.Breakpoints {
				req, ok := read().(*dap.SetBreakpointsRequest)
				if !ok || req.Seq != 3+i || req.Arguments.Source.Path != b.Path || len(req.Arguments.Breakpoints) != len(b.Lines) {
					t.Fatal("wrong source request", req)
				}
				for j, line := range b.Lines {
					if req.Arguments.Breakpoints[j].Line != line {
						t.Fatal(req)
					}
				}
				if i == 0 {
					write(`{"type":"response","command":"setBreakpoints","request_seq":3,"success":true,"body":{"breakpoints":[{"verified":true}]}}`)
				}
			}
			if tc.name == "cancel" {
				cancel()
			} else {
				write(tc.reply)
			}
			if tc.name == "accepted" {
				if _, ok := read().(*dap.ConfigurationDoneRequest); !ok {
					t.Fatal("missing configurationDone")
				}
				write(`{"type":"event","event":"exited","body":{"exitCode":0}}`)
				write(`{"type":"event","event":"terminated"}`)
			}
			if req, ok := read().(*dap.DisconnectRequest); !ok || !req.Arguments.TerminateDebuggee {
				t.Fatal("expected disconnect without further execution")
			}
			err := <-done
			switch tc.name {
			case "cancel":
				if !errors.Is(err, context.Canceled) {
					t.Fatal(err)
				}
			case "accepted":
				if err != nil {
					t.Fatal(err)
				}
			default:
				if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), "a.go:") {
					t.Fatalf("want %q, got %v", tc.want, err)
				}
			}
		})
	}
}

func TestIncompleteResponseKeepsVerifiedLinesOutOfMessages(t *testing.T) {
	b := Breakpoints{Path: "helper.go", Lines: []int{7, 11, 15}}
	err := b.verify([]dap.Breakpoint{{Verified: true}, {Message: "no code"}})
	if err == nil || strings.Contains(err.Error(), "helper.go:7:") || !strings.Contains(err.Error(), "helper.go:11: unverified breakpoint: no code") || !strings.Contains(err.Error(), "helper.go:15: breakpoint rejected: incomplete") {
		t.Fatal(err)
	}
}

package debug

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/google/go-dap"
)

func TestExitProtocol(t *testing.T) {
	const terminated = `{"type":"event","event":"terminated"}`
	for _, tc := range []struct{ name, body, final, want string }{
		{"success", `{"exitCode":0}`, terminated, ""},
		{"failure", `{"exitCode":7}`, terminated, "exit status 7"},
		{"unavailable", `{"exitCode":-1}`, terminated, "program exit status unknown"},
		{"missing code", `{}`, terminated, "program exit status unknown"},
		{"missing event", "", terminated, "program exit status unknown"},
		{"null code", `{"exitCode":null}`, terminated, "program exit status unknown"},
		{"duplicate", `{"exitCode":7}`, `{"type":"event","event":"exited","body":{"exitCode":0}}`, "duplicate program exit from Delve"},
		{"adapter error", `{"exitCode":0}`, `{"type":"response","command":"continue","success":false,"message":"failed"}`, "debugger continue: failed"},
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
			var output strings.Builder
			s := Session{Output: func(text string) { output.WriteString(text) }}
			go func() { done <- s.serve(ctx, client) }()
			r := bufio.NewReader(peer)
			if _, err := dap.ReadProtocolMessage(r); err != nil {
				t.Fatal(err)
			}
			write := func(raw string) {
				t.Helper()
				if err := dap.WriteBaseMessage(peer, []byte(raw)); err != nil {
					t.Fatal(err)
				}
			}
			if tc.body != "" {
				write(`{"type":"event","event":"exited","body":` + tc.body + `}`)
			}
			write(`{"type":"event","event":"output","body":{"output":"last line"}}`)
			write(tc.final)
			if _, err := dap.ReadProtocolMessage(r); err != nil {
				t.Fatal(err)
			}
			err := <-done
			var got string
			if err != nil {
				got = err.Error()
			}
			if got != tc.want {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
			if output.String() != "last line" {
				t.Fatal(output.String())
			}
		})
	}
}

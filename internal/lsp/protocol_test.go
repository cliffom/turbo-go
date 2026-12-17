package lsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPositionsAndFraming(t *testing.T) {
	const text = "a\t🙂東京"
	pos := At(2, 4, text)
	if n, ok := pos.Column(text); !ok || n != 4 || pos.Character != 5 {
		t.Fatal(n, ok, pos)
	}
	for _, n := range []int{-1, 3, 8} {
		if _, ok := (Position{2, n}).Column(text); ok {
			t.Fatal(n)
		}
	}
	path := "/work/Go #1/🙂.go"
	if p, err := filePath(uri(path)); err != nil || p != path {
		t.Fatal(p, err)
	}
	var b bytes.Buffer
	if err := writeMessage(&b, object{"method": text}); err != nil {
		t.Fatal(err)
	}
	m, err := readMessage(bufio.NewReader(&b))
	if err != nil || m.Method != text {
		t.Fatal(m, err)
	}
	for _, bad := range []string{"", "Content-Length: -1\r\n\r\n", "Content-Length: 990000000\r\n\r\n", "Content-Length: 4\r\n\r\n{}"} {
		if _, err := readMessage(bufio.NewReader(strings.NewReader(bad))); err == nil {
			t.Fatal(bad)
		}
	}
}

func TestStaleServerMessages(t *testing.T) {
	events := make(chan Event, 3)
	s := session{ctx: t.Context(), events: events, pending: Request{ID: 3, Method: "hover"}, files: map[string]File{"file:///a.go": {Version: 4}}}
	for _, m := range []message{
		{ID: json.RawMessage("2"), Result: json.RawMessage("null")},
		{Method: "textDocument/publishDiagnostics", Params: json.RawMessage("{\"uri\":\"file:///a.go\",\"version\":3}")},
		{Method: "textDocument/publishDiagnostics", Params: json.RawMessage("{\"uri\":\"file:///b.go\",\"version\":4}")},
	} {
		if err := s.handle(m); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 0 || s.pending.ID != 3 {
		t.Fatal("stale reply accepted")
	}
}

func TestDraftDiagnostics(t *testing.T) {
	events := make(chan Event, 4)
	const uri = "file:///draft/main.go"
	f := File{Path: "NONAME2.GO", Version: 4}
	s := session{ctx: t.Context(), events: events, files: map[string]File{uri: f},
		draftChecks: map[string]string{"draft-3": uri, "draft-4": uri}, pending: Request{ID: 4}}
	report := json.RawMessage(`{"items":[{"message":"obsolete"}]}`)
	for _, m := range []message{
		{ID: json.RawMessage(`"draft-3"`), Result: report},
		{Method: "textDocument/publishDiagnostics", Params: json.RawMessage(`{"uri":"file:///draft/main.go","version":4,"diagnostics":[{"message":"current"}]}`)},
		{ID: json.RawMessage(`"draft-4"`), Result: report},
	} {
		if err := s.handle(m); err != nil {
			t.Fatal(err)
		}
	}
	if len(events) != 1 || (<-events).Problems[0].Message != "current" || s.pending.ID != 4 || len(s.draftChecks) != 0 {
		t.Fatal("draft reply replaced newer diagnostics or interrupted an editor request")
	}
}

func TestRetryLimit(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	server := filepath.Join(dir, "exit")
	if err := os.WriteFile(server, []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	inbox := make(chan State, 1)
	inbox <- State{Files: []File{{Version: 1}}}
	events := make(chan Event, 6)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	run(ctx, server, inbox, events, time.Millisecond)
	if len(events) != 4 {
		t.Fatalf("got %d events", len(events))
	}
	for i := 0; i < 4; i++ {
		if e := <-events; e.Failed != (i == 3) || e.Err == nil {
			t.Fatal(i, e)
		}
	}
	if dirs, _ := filepath.Glob(filepath.Join(dir, "tgo-scratch-*")); len(dirs) != 0 {
		t.Fatal(dirs)
	}
}

func TestStopHungServer(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "hang")
	if err := os.WriteFile(exe, []byte("#!/bin/sh\nread header || exit 1\ntouch \"$0.ready\"\nexec sleep 30\n"), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	inbox := make(chan State)
	done := make(chan struct{})
	go func() { defer close(done); Run(ctx, exe, inbox, make(chan Event)) }()
	inbox <- State{}
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := os.Stat(exe + ".ready"); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("server never received initialize")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("shutdown hung")
	}
}

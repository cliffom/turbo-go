package runner

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestStopBlockedInput(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	lines := make(chan string)
	reader, stop, err := inputPipe(ctx, lines)
	if err != nil {
		t.Fatal(err)
	}
	// Wait for the write to begin, then leave the rest of this oversized
	// submission unread while stopping the child.
	lines <- strings.Repeat("x", 1<<20)
	var first [1]byte
	if _, err := reader.Read(first[:]); err != nil {
		stop()
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { cancel(); stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("input writer still blocked")
	}
}

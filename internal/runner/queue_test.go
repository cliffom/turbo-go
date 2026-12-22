// Package runner manages build and execution jobs.
package runner

import (
	"errors"
	"io"
	"strings"
	"testing"
)

func TestPendingInput(t *testing.T) {
	term := NewTerminal(40, 14)
	term.wake = func() {}
	if err := term.Send(strings.Repeat("a", inputLimit)); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(term.Send("x"), ErrInputFull) {
		t.Fatal("accepted extra key")
	}
	if err := term.Reply("reply"); err != nil {
		t.Fatal(err)
	}
	term.consumed(inputLimit - 1)
	if string(term.pending[0].data) != "a" {
		t.Fatal("lost partial write")
	}
	term.pause(true)
	if !errors.Is(term.Send("late"), io.ErrClosedPipe) {
		t.Fatal("accepted paused key")
	}
	if err := term.Reply("2"); err != nil {
		t.Fatal(err)
	}
	term.consumed(1)
	term.pause(false)
	if err := term.Send("paste"); err != nil {
		t.Fatal(err)
	}
	if err := term.Reply("3"); err != nil {
		t.Fatal(err)
	}
	term.DiscardInput()
	if len(term.pending) != 1 || string(term.pending[0].data) != "eply23" || term.replyBytes != 6 || term.userBytes != 0 {
		t.Fatalf("queue %+v", term.pending)
	}
}

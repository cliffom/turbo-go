// Package runner manages build and execution jobs.
package runner

import (
	"errors"
	"io"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestPendingInput(t *testing.T) {
	term := NewTerminal(40, 14)
	term.wake = func() {}
	if err := term.Send(strings.Repeat("a", TerminalInputLimit)); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(term.Send("x"), ErrInputFull) {
		t.Fatal("accepted extra key")
	}
	if err := term.Reply("reply"); err != nil {
		t.Fatal(err)
	}
	term.consumed(TerminalInputLimit - 1)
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

func TestDiscardPartialPaste(t *testing.T) {
	const open, text, closePaste = "\x1b[200~", "界abc", "\x1b[201~"
	const data = open + text + closePaste
	for n := range len(data) {
		term := NewTerminal(40, 14)
		term.wake = func() {}
		if err := term.SendPaste(open, text, closePaste); err != nil {
			t.Fatal(err)
		}
		if err := term.Send("later"); err != nil {
			t.Fatal(err)
		}
		if err := term.Reply("reply"); err != nil {
			t.Fatal(err)
		}
		term.consumed(n)
		term.DiscardInput()
		term.DiscardInput()
		want := ""
		if n > 0 {
			end := max(len(open), min(n, len(open+text)))
			for !utf8.RuneStart(data[end]) {
				end++
			}
			want = data[:end] + closePaste
		}
		if got := data[:n] + string(term.pending[0].data); got != want+"reply" {
			t.Errorf("offset %d got %q want %q", n, got, want+"reply")
		}
	}
}

func TestStaleTerminalResume(t *testing.T) {
	term := NewTerminal(80, 25)
	term.wake = func() {}
	term.pause(true)
	term.pauseID = debug.PauseID{Session: 1, Number: 2}
	term.ResumeInput(debug.PauseID{Session: 1, Number: 1})
	if !errors.Is(term.Send("stale"), io.ErrClosedPipe) {
		t.Fatal("old pause reopened input")
	}
	term.ResumeInput(term.pauseID)
	if err := term.Send("new"); err != nil {
		t.Fatal(err)
	}
}

package terminal

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestKeys(t *testing.T) {
	var buf strings.Builder
	send := func(data string) error { buf.WriteString(data); return nil }
	paste := func(open, text, close string) error { return send(open + text + close) }
	s := New(40, 14, send)
	defer func() { _ = s.Close() }()
	key := func(code tcell.Key, r rune, m tcell.ModMask) {
		t.Helper()
		if err := s.Key(tcell.NewEventKey(code, r, m), send); err != nil {
			t.Fatal(err)
		}
	}
	for _, runes := range []bool{false, true} {
		for _, k := range []tcell.Key{tcell.KeyEsc, tcell.KeyCtrlC, tcell.KeyCtrlQ, tcell.KeyCtrlK, tcell.KeyRune, tcell.KeyCtrlP} {
			if k == tcell.KeyRune {
				key(k, '?', 0)
			} else if runes {
				if k == tcell.KeyEsc {
					key(tcell.KeyRune, '[', tcell.ModCtrl)
				} else {
					key(tcell.KeyRune, rune(k), tcell.ModCtrl)
				}
			} else {
				key(k, 0, 0)
			}
		}
		if buf.String() != "\x1b\x03\x11\x0b?\x10" {
			t.Fatalf("%x", buf.String())
		}
		buf.Reset()
	}
	key(tcell.KeyTab, 0, tcell.ModShift)
	key(tcell.KeyTab, 0, tcell.ModShift|tcell.ModCtrl)
	key(tcell.KeyTab, 0, tcell.ModShift|tcell.ModCtrl|tcell.ModAlt)
	if buf.String() != "\x1b[Z\x1b[27;6;9~\x1b[27;8;9~" {
		t.Fatalf("backtab %q", buf.String())
	}
	buf.Reset()
	key(tcell.KeyF13, 0, 0)
	key(tcell.KeyF20, 0, tcell.ModCtrl)
	if buf.String() != "\x1b[25~\x1b[34;5~" || s.Key(tcell.NewEventKey(tcell.KeyF25, 0, 0), send) == nil {
		t.Fatal("extended key encoding")
	}
	buf.Reset()
	key(tcell.KeyUp, 0, 0)
	key(tcell.KeyDelete, 0, 0)
	key(tcell.KeyLeft, 0, tcell.ModCtrl)
	key(tcell.KeyRune, '界', 0)
	const text = "é\n\x10?"
	if err := s.Paste(text, paste); err != nil {
		t.Fatal(err)
	}
	if err := s.Feed("\x1b[?1h\x1b[?2004h\x1b[6n"); err != nil {
		t.Fatal(err)
	}
	key(tcell.KeyUp, 0, 0)
	if err := s.Paste(text, paste); err != nil {
		t.Fatal(err)
	}
	if got := buf.String(); got != "\x1b[A\x1b[3~\x1b[1;5D界"+text+"\x1b[1;1R\x1bOA\x1b[200~"+text+"\x1b[201~" {
		t.Fatalf("%q", got)
	}
	s.Freeze()
	if !errors.Is(s.Paste(text, paste), io.ErrClosedPipe) || !errors.Is(s.Key(tcell.NewEventKey(tcell.KeyEsc, 0, 0), send), io.ErrClosedPipe) {
		t.Fatal("input during pause")
	}
}

func TestConcurrentInput(t *testing.T) {
	var out strings.Builder
	send := func(data string) error { out.WriteString(data); return nil }
	paste := func(open, text, close string) error { return send(open + text + close) }
	s := New(40, 14, send)
	defer func() { _ = s.Close() }()
	if err := s.Feed("\x1b[?2004h"); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		for range 100 {
			if err := s.Feed("\x1b[6n"); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for range 100 {
		if err := s.Paste("界", paste); err != nil {
			t.Error(err)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "\x1b[1;1R") != 100 || strings.Count(out.String(), "\x1b[200~界\x1b[201~") != 100 {
		t.Fatal("interleaved or lost reply or paste")
	}
}

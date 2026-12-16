package main

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Drive the pinned terminfo decoder without opening the developer's terminal.
type fixture struct {
	input           chan string
	stopped, closed bool
}

func (f *fixture) Start() error        { return nil }
func (f *fixture) Stop() error         { f.stopped = true; return nil }
func (f *fixture) Close() error        { f.closed = true; return nil }
func (f *fixture) Drain() error        { close(f.input); return nil }
func (f *fixture) NotifyResize(func()) {}
func (f *fixture) WindowSize() (tcell.WindowSize, error) {
	return tcell.WindowSize{Width: 40, Height: 14}, nil
}
func (f *fixture) Write(b []byte) (int, error) { return len(b), nil }
func (f *fixture) Read(b []byte) (int, error) {
	s, ok := <-f.input
	if !ok || s == "" {
		return 0, io.EOF
	}
	return copy(b, s), nil
}

func exercise(t *testing.T, only string, drive func(func(string), context.CancelFunc)) ([]result, error) {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("LC_ALL", "en_US.UTF-8")
	tests, err := selectProbes(only)
	if err != nil {
		t.Fatal(err)
	}
	var results []result
	synctest.Test(t, func(t *testing.T) {
		f := &fixture{input: make(chan string)}
		tty := &tap{Tty: f}
		screen, createErr := tcell.NewTerminfoScreenFromTty(tty)
		if createErr != nil {
			t.Fatal(createErr)
		}
		ctx, cancel := context.WithCancel(t.Context())
		defer cancel()
		done := make(chan struct{})
		go func() {
			defer close(done)
			results, err = session(ctx, screen, tty, tests)
		}()
		synctest.Wait()
		drive(func(s string) { f.input <- s; synctest.Wait() }, cancel)
		<-done
		if !f.stopped || !f.closed {
			t.Error("terminal not restored")
		}
	})
	return results, err
}

func TestSession(t *testing.T) {
	const only = "Ctrl+P,Option+G,Ctrl+F8,Fn+Ctrl+F8,Ctrl+Space,F1,F7,F8"
	results, err := exercise(t, only, func(send func(string), _ context.CancelFunc) {
		sample := func(key string) {
			send(key)
			time.Sleep(250 * time.Millisecond)
			synctest.Wait()
		}
		send("\r")
		send("\x1b[200~secret\rs\x1b[201~")
		send("\r")
		sample("xy")
		send("\r")
		sample("x")
		send("\x7f") // undo a printable sample
		send("\r")
		sample("\x10")
		sample("©")
		send("\r") // without Fn
		sample("\x1b[19;5~")
		send("\r") // hold Fn
		sample("\x1b[19;5~")
		send("\r") // ordinary keys
		sample("\x00")
		send("\r")
		sample("\x1b[19;5~") // unexpected modified key
		send("r")
		send("\x1b[O\x1b[I")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		send("1")
		send("\t")
		send("\x1b")
	})
	if err != nil || len(results) != 7 {
		t.Fatalf("%+v %v", results, err)
	}
	tests, _ := selectProbes(only)
	md := report(environment{injected: true, tmux: "3.8a"}, tests, results)
	for _, want := range []string{"Injected", "inside tmux 3.8a", "| 10 | Ctrl+P", "C2 A9", "Different | Character", "1B 5B 31 39 3B 35 7E", "| Ctrl+F8 | | |", "00 | Ctrl+Space", "No input | System action", "Skipped", "Untested"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in %s", want, md)
		}
	}
	if strings.Contains(md, "secret") || strings.Contains(md, "Rune[x]") {
		t.Fatal(md)
	}
}

func TestCleanup(t *testing.T) {
	_, err := exercise(t, "F1", func(send func(string), cancel context.CancelFunc) { send("\r"); cancel() })
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	_, err = exercise(t, "F1", func(send func(string), _ context.CancelFunc) { send("") })
	if err == nil {
		t.Fatal("missing terminal error")
	}
}

func TestProbes(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range probes() {
		event := tcell.NewEventKey(p.key, p.char, p.mod)
		if len(describe(event)) > 40 {
			t.Errorf("compact review clips %s", describe(event))
		}
		if seen[p.chord] || p.match(event) != "Match" {
			t.Error(p)
		}
		seen[p.chord] = true
	}
	if len(seen) != 53 {
		t.Fatal(len(seen))
	}
	if _, err := selectProbes("Ctrl+X"); err == nil {
		t.Fatal("unknown chord accepted")
	}
}

func TestQuick(t *testing.T) {
	results, err := exercise(t, quickAudit, func(send func(string), _ context.CancelFunc) {
		send("\r")
		for _, key := range []string{"\x11", "\x0b", "\x10", "\x1b[32;5u", "\x0c", "\x1b[D", "\x1b[C", "\x1b[1;2D", "\x1b[1;2C", "\x1b[A", "\x1b[B", ",", ".", "?", "i", "o", "ß", "©"} {
			send(key)
			time.Sleep(250 * time.Millisecond)
			synctest.Wait()
		}
	})
	if err != nil || len(results) != 18 {
		t.Fatalf("%+v %v", results, err)
	}
	for i, r := range results {
		if i < 16 && (r.status != "Match" && r.status != "Alias" || r.note != "") || i >= 16 && r.note != "Character" {
			t.Errorf("prompt %d: %+v", i, r)
		}
	}
}

func TestResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "keyboard.md")
	tests := probes()
	md := report(environment{}, tests, make([]result, len(tests)-14))
	if err := os.WriteFile(path, []byte(md), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		from, first string
		count       int
	}{
		{"", "Fn+F1", 14}, {"F1", "F1", 28},
	} {
		got, err := plan(false, "", path, tc.from)
		if err != nil || len(got) != tc.count || got[0].chord != tc.first {
			t.Fatalf("resume %q: %v %v", tc.from, got, err)
		}
	}
	if _, err := plan(false, "", path, "Fn+F7"); err == nil {
		t.Fatal("skipped untested rows")
	}
	if _, err := plan(true, "", path, ""); err == nil {
		t.Fatal("mixed quick and resume")
	}
	if _, err := plan(false, "", "", "F1"); err == nil {
		t.Fatal("rewind without report")
	}
	quick, err := plan(true, "", "", "")
	if err != nil || len(quick) != 18 {
		t.Fatal(quick, err)
	}
}

func TestSections(t *testing.T) {
	results, err := exercise(t, "Ctrl+P,F1,Fn+F1", func(send func(string), _ context.CancelFunc) {
		send("\r")
		send("\x10")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		send("\r")
		send("\x1bOP")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		send("\r")
		time.Sleep(5 * time.Second)
		synctest.Wait()
		send("5")
	})
	if err != nil || len(results) != 3 || results[1].status != "Match" || results[2].note != "Terminal action" {
		t.Fatal(results, err)
	}
}

func TestDirectWordProbes(t *testing.T) {
	results, err := exercise(t, "Ctrl+Left,Ctrl+Right,Ctrl+Shift+Left,Ctrl+Shift+Right", func(send func(string), _ context.CancelFunc) {
		send("\r")
		for _, seq := range []string{"\x1b[1;5D", "\x1b[1;5C", "\x1b[1;6D", "\x1b[1;6C"} {
			send(seq)
			time.Sleep(250 * time.Millisecond)
			synctest.Wait()
		}
	})
	if err != nil || len(results) != 4 {
		t.Fatalf("%+v %v", results, err)
	}
	for _, r := range results {
		if r.status != "Match" {
			t.Error(r)
		}
	}
}

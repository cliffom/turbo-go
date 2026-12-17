package ide

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

// Return a late success even after cancellation, like a read that raced Stop.
func delayedClipboard(ctx context.Context, _ *string) (string, error) {
	<-ctx.Done()
	return "late", nil
}

func clipboardReply(t *testing.T, ch <-chan clipResult) clipResult {
	t.Helper()
	select {
	case result := <-ch:
		return result
	case <-time.After(time.Second):
		t.Fatal("clipboard read did not finish")
		return clipResult{}
	}
}

func TestInterruptedPaste(t *testing.T) {
	for _, action := range []string{"left", "window", "selector", "dialog", "mouse"} {
		t.Run(action, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			a.clip.access = delayedClipboard
			d := a.current()
			base := d.Text()
			other := newDocument("other.go", "other")
			a.add(other)
			a.raise(d)
			press(a, tcell.KeyCtrlV)
			late := a.clip.reading
			typeText(a, "a")
			press(a, tcell.KeyEnter)
			typeText(a, "b")
			switch action {
			case "left":
				press(a, tcell.KeyLeft)
				if d.Row() != 1 || d.Col() != 0 {
					t.Error("Left moved before the queued edits")
				}
			case "window":
				press(a, tcell.KeyCtrlQ, tcell.KeyDown)
				if a.current() != other || other.dirty() {
					t.Fatal(screenText(a))
				}
			case "selector":
				a.key(tcell.NewEventKey(tcell.KeyRune, '.', tcell.ModCtrl))
				press(a, "2")
				if a.current() != other || other.dirty() || a.prompt != "" {
					t.Fatal(screenText(a))
				}
			case "dialog":
				press(a, tcell.KeyCtrlP, "fn")
				if a.prompt != "new" || len(a.input) != 0 {
					t.Fatal(screenText(a))
				}
			case "mouse":
				click(a, 2, 0)
				if a.menu != 0 {
					t.Fatal(screenText(a))
				}
			}
			clipboardReply(t, late)
			if a.clip.reading != nil || d.Text() != "a\nb"+base {
				t.Fatalf("after interruption: %q", d.Text())
			}
		})
	}
}

func TestQueuedPasteEdits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result clipResult
	}{
		{"empty", clipResult{}},
		{"invalid UTF-8", clipResult{text: "\xff"}},
		{"NUL", clipResult{text: "bad\x00text"}},
		{"timeout", clipResult{err: context.DeadlineExceeded}},
		{"read error", clipResult{err: errors.New("read failed")}},
		{"interrupted", clipResult{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 132, 43)
			a.clip.access = func(context.Context, *string) (string, error) {
				return tc.result.text, tc.result.err
			}
			d := newDocument("test.go", "xyz")
			a.add(d)
			press(a, tcell.KeyCtrlV)
			reply := a.clip.reading
			typeText(a, "界ab")
			press(a, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyEnter, tcell.KeyTab, tcell.KeyDelete)
			typeText(a, "é")
			if d.dirty() {
				t.Fatal("edited before resolving Paste")
			}
			if tc.name == "interrupted" {
				press(a, tcell.KeyCtrlP)
				clipboardReply(t, reply)
				press(a, tcell.KeyEsc)
			} else {
				a.pasted(clipboardReply(t, reply))
			}
			if d.Text() != "界\n\téyz" || d.Row() != 1 || d.Col() != 2 {
				t.Fatalf("got %q at %d:%d", d.Text(), d.Row(), d.Col())
			}
			for range 9 {
				if !d.CanUndo() {
					t.Fatal("missing undo step")
				}
				press(a, tcell.KeyCtrlZ)
			}
			if d.dirty() || d.CanUndo() {
				t.Fatal("expected exactly nine edits", d.Text())
			}
		})
	}
}

func TestRepeatedPasteEdits(t *testing.T) {
	for _, mode := range []string{"success", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			isolateState(t)
			a := setupWithProgram(t, 80, 25)
			if mode == "fallback" {
				a.clip.text = "東京"
			}
			a.clip.access = func(context.Context, *string) (string, error) {
				if mode == "fallback" {
					return "", errors.New("read failed")
				}
				return "東京", nil
			}
			d := a.current()
			base := d.Text()
			press(a, tcell.KeyCtrlA, tcell.KeyCtrlV)
			typeText(a, "é")
			press(a, tcell.KeyCtrlV, tcell.KeyEnter, tcell.KeyTab)
			a.pasted(clipboardReply(t, a.clip.reading))
			if d.Text() != "東京é" || d.Selected() || a.clip.reading == nil {
				t.Fatal("expected second paste after selection replacement", d.Text())
			}
			a.pasted(clipboardReply(t, a.clip.reading))
			if d.Text() != "東京é東京\n\t" || d.Row() != 1 || d.Col() != 1 || a.clip.reading != nil {
				t.Fatal(screenText(a))
			}
			for _, want := range []string{"東京é東京\n", "東京é東京", "東京é", "東京", base} {
				press(a, tcell.KeyCtrlZ)
				if d.Text() != want {
					t.Fatalf("undo: got %q, want %q", d.Text(), want)
				}
			}
		})
	}
}

func TestUserScreenPasteFailure(t *testing.T) {
	for _, tc := range []struct {
		name   string
		result clipResult
	}{
		{"empty", clipResult{}},
		{"controls only", clipResult{text: "\r\n\t"}},
		{"invalid", clipResult{text: "\xff"}},
		{"timeout", clipResult{err: context.DeadlineExceeded}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 132, 43)
			j := &job{input: make(chan string, 1), running: true}
			a.job, a.view = j, "User Screen"
			defer func() { a.job = nil }()
			a.clip.access = func(context.Context, *string) (string, error) {
				return tc.result.text, tc.result.err
			}
			typeText(a, "draft")
			// Ctrl+U would clear the next line if Enter had succeeded.
			press(a, tcell.KeyCtrlV, tcell.KeyEnter, tcell.KeyCtrlU, tcell.KeyCtrlD, tcell.KeyCtrlV)
			typeText(a, "é")
			a.pasted(clipboardReply(t, a.clip.reading))
			if j.eof || len(j.input) != 0 || a.output != "" || a.clip.reading != nil || string(j.line.input) != "drafté" {
				t.Fatal(screenText(a))
			}
		})
	}
}

func TestStopPendingPaste(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.clip.access = delayedClipboard
	stopped := false
	j := &job{input: make(chan string, 1), running: true, cancel: func() { stopped = true }}
	a.job, a.view = j, "User Screen"
	defer func() { a.job = nil }()
	press(a, tcell.KeyCtrlV)
	late := a.clip.reading
	typeText(a, "abc")
	press(a, tcell.KeyEnter, tcell.KeyCtrlD, tcell.KeyCtrlC)
	if !stopped || !j.stopping || len(j.input) != 0 || j.eof || a.clip.reading != nil {
		t.Fatal(screenText(a))
	}
	a.finishJob(update{err: context.Canceled})
	a.job, a.view = &job{running: true}, "User Screen"
	clipboardReply(t, late)
	if len(a.job.line.input) != 0 || a.current().dirty() || a.clip.reading != nil {
		t.Fatal(screenText(a))
	}
}

func TestExitPendingPaste(t *testing.T) {
	isolateState(t)
	a := create(nil)
	a.clip.access = delayedClipboard
	press(a, tcell.KeyCtrlV)
	late := a.clip.reading
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	if !a.exiting {
		t.Error("pending paste prevented exit")
	}
	a.shutdown()
	clipboardReply(t, late)
	if a.clip.reading != nil || a.current().dirty() {
		t.Fatal("paste survived shutdown")
	}
}

package terminal

import (
	"errors"
	"io"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

func TestChunks(t *testing.T) {
	const stream = "\x1b[31;44;1mGo界e\u0301\x1b[0m\x1b[?1;2004h\x1b[?25l\x1b[6n\x1b]52;c;YQ==\a"
	run := func(chunk int) (*Frame, string) {
		var out strings.Builder
		s := New(40, 14, func(p string) error { out.WriteString(p); return nil })
		defer func() { _ = s.Close() }()
		for i := 0; i < len(stream); i += chunk {
			if err := s.Feed(stream[i:min(len(stream), i+chunk)]); err != nil {
				t.Fatal(err)
			}
		}
		f := s.Snapshot()
		f.Revision = 0
		return f, out.String()
	}
	want, reply := run(len(stream))
	if reply != "\x1b[1;6R" || !want.Hidden || !want.Modes.CursorKeys || !want.Modes.BracketedPaste || want.Cells[2].Width != 2 || want.Cells[4].Text != "e\u0301" || want.Cells[0].Style.Fg == nil || want.Cells[0].Style.Bg == nil {
		t.Fatalf("reply %q cursor %d modes %+v cells %+v", reply, want.X, want.Modes, want.Cells[:6])
	}
	for _, chunk := range []int{1, 2, 3, 5, 11} {
		got, r := run(chunk)
		if r != reply || !reflect.DeepEqual(got, want) {
			t.Fatalf("chunk %d reply=%q cells=%+v", chunk, r, got.Cells[:6])
		}
	}
}

func TestFrozen(t *testing.T) {
	s := New(80, 25, nil)
	defer func() { _ = s.Close() }()
	feed := func(p string) {
		t.Helper()
		if err := s.Feed(p); err != nil {
			t.Fatal(err)
		}
	}
	feed(strings.Repeat("line\r\n", historyLines*2))
	if n := s.vt.ScrollbackLen(); n != historyLines {
		t.Fatal(n)
	}
	feed("\x1b[?1049h\x1b[Hone\x1b[")
	s.Freeze()
	first := s.Snapshot()
	if !first.Alternate || first.Cells[0].Text != "o" {
		t.Fatal("missing alternate screen")
	}
	if err := s.Resize(40, 14); err != nil {
		t.Fatal(err)
	}
	feed("Htwo")
	if s.Snapshot() != first || first.Cols != 80 || first.Cells[0].Text != "o" {
		t.Fatal("mutated frozen frame")
	}
	s.Resume()
	second := s.Snapshot()
	if second.Cols != 40 || second.Cells[0].Text != "t" || second.Revision <= first.Revision {
		t.Fatal("stale resume")
	}
	feed("\x1b[?1049l")
	if s.Snapshot().Alternate {
		t.Fatal("still on alternate screen")
	}
}

func TestReplyShutdown(t *testing.T) {
	for range 10 {
		s := New(40, 14, func(string) error { return io.ErrShortWrite })
		if !errors.Is(s.Feed("\x1b[6n"), io.ErrShortWrite) {
			t.Fatal("lost enqueue error")
		}
		if err := s.Feed(strings.Repeat("\x1b[6n", maxReply/4)); err == nil || errors.Is(err, io.ErrShortWrite) {
			t.Fatal("missing overflow")
		}
		if err := s.Close(); err != nil {
			t.Fatal(err)
		}
		if !errors.Is(s.Feed("late"), io.ErrClosedPipe) || s.Snapshot() != nil {
			t.Fatal("closed state retained")
		}
	}
}

func TestSplitAcrossStop(t *testing.T) {
	s := New(80, 25, nil)
	defer func() { _ = s.Close() }()
	for _, p := range []string{"\xe7", "\x95", "\x8c"} {
		if err := s.Feed(p); err != nil {
			t.Fatal(err)
		}
		s.Freeze()
		_ = s.Snapshot()
		s.Resume()
	}
	if c := s.Snapshot().Cells[0]; c.Text != "界" {
		t.Fatal(c)
	}
	if err := s.Feed("\xff\x1b[0m\x1b[HOK"); err != nil {
		t.Fatal(err)
	}
	if s.Snapshot().Cells[0].Text != "O" {
		t.Fatal("lost parser synchronization")
	}
}

func TestConcurrentClose(t *testing.T) {
	s := New(40, 14, func(string) error { return nil })
	done := make(chan error, 1)
	go func() {
		for {
			if err := s.Feed("\x1b[6n"); err != nil {
				done <- err
				return
			}
		}
	}()
	for range 20 {
		_ = s.Snapshot()
		if err := s.Resize(80, 25); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(<-done, io.ErrClosedPipe) {
		t.Fatal("producer survived close")
	}
}

func BenchmarkFeed(b *testing.B) {
	data := strings.Repeat("\x1b[HGo界e\u0301\x1b[2;3H\x1b[31mhello\x1b[0m", 128)
	for _, size := range []int{17, len(data)} {
		b.Run(strconv.Itoa(size), func(b *testing.B) {
			s := New(80, 25, nil)
			defer func() { _ = s.Close() }()
			b.ReportAllocs()
			b.SetBytes(int64(len(data)))
			for b.Loop() {
				for i := 0; i < len(data); i += size {
					if err := s.Feed(data[i:min(len(data), i+size)]); err != nil {
						b.Fatal(err)
					}
				}
			}
		})
	}
}

func TestClusterContinuity(t *testing.T) {
	for _, op := range []string{"snapshot", "freeze", "resize", "long"} {
		t.Run(op, func(t *testing.T) {
			s := New(200, 14, nil)
			defer func() { _ = s.Close() }()
			prefix := ""
			if op == "long" {
				prefix = strings.Repeat("界", 86)
			}
			x := len([]rune(prefix)) * 2
			if err := s.Feed(prefix + "é"); err != nil {
				t.Fatal(err)
			}
			var prev *Frame
			switch op {
			case "snapshot":
				prev = s.Snapshot()
			case "freeze":
				s.Freeze()
				prev = s.Snapshot()
				s.Resume()
			case "resize":
				if err := s.Resize(201, 15); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Feed("\u0301X"); err != nil {
				t.Fatal(err)
			}
			f := s.Snapshot()
			if f.Cells[x].Text != "é\u0301" || f.Cells[x+1].Text != "X" || prev != nil && prev.Cells[x].Text != "é" {
				t.Fatalf("cells %+v", f.Cells[x:x+2])
			}
		})
	}
}

func TestClusterWidth(t *testing.T) {
	for _, prefix := range []string{"", "123", "1234", "12345"} {
		run := func(split bool) *Frame {
			s := New(5, 3, nil)
			defer func() { _ = s.Close() }()
			data := prefix + "❤"
			if split {
				if err := s.Feed(data); err != nil {
					t.Fatal(err)
				}
				s.Freeze()
				s.Resume()
				data = ""
			}
			if err := s.Feed(data + "\ufe0fX"); err != nil {
				t.Fatal(err)
			}
			f := s.Snapshot()
			f.Revision = 0
			return f
		}
		got, want := run(true), run(false)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("prefix %q cursor (%d,%d) want (%d,%d)", prefix, got.X, got.Y, want.X, want.Y)
		}
	}
}

func TestRecall(t *testing.T) {
	s := New(12, 3, nil)
	if err := s.Feed("gone\r\n" + strings.Repeat("kept\r\n", historyLines+8) + "\x1b[?1049hALT\x1b[?1049lEND"); err != nil {
		t.Fatal(err)
	}
	r := s.Recall()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if len(r.Final.History) != historyLines || r.Final.Rows != 3 || r.Other == nil || !r.Other.Alternate || !r.Final.Hidden || !r.Other.Hidden {
		t.Fatal(r.Final.Rows, r.Other)
	}
	var b strings.Builder
	for _, row := range r.Final.History {
		for _, c := range row {
			b.WriteString(c.Text)
		}
	}
	for _, c := range r.Final.Cells {
		b.WriteString(c.Text)
	}
	if strings.Contains(b.String(), "gone") || !strings.Contains(b.String(), "END") || r.Other.Cells[0].Text != "A" {
		t.Fatal(b.String())
	}
	if s.Recall().Final != nil {
		t.Fatal("closed screen retained")
	}
}

func TestRecallWideHistory(t *testing.T) {
	s := New(132, 14, nil)
	defer func() { _ = s.Close() }()
	if err := s.Feed(strings.Repeat("x", 131) + "Z" + strings.Repeat("\r\n", 15)); err != nil {
		t.Fatal(err)
	}
	if err := s.Resize(40, 14); err != nil {
		t.Fatal(err)
	}
	history := s.Recall().Final.History
	if len(history) == 0 || len(history[0]) != 132 || history[0][131].Text != "Z" {
		t.Fatal("lost original row width")
	}
}

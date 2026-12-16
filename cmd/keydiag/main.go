// Command keydiag compares prompted physical keys with tcell events.
package main

import (
	"bytes"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

// tap observes only the bounded sample window. tcell remains the sole reader.
type tap struct {
	tcell.Tty
	mu    sync.Mutex
	armed bool
	raw   []byte
}

func (t *tap) Read(buf []byte) (int, error) {
	n, err := t.Tty.Read(buf)
	t.mu.Lock()
	if t.armed {
		if len(t.raw)+n > 32 {
			t.raw = nil
			t.armed = false
		} else {
			t.raw = append(t.raw, buf[:n]...)
		}
	}
	t.mu.Unlock()
	return n, err
}

func (t *tap) window(start bool) ([]byte, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	raw, ok := t.raw, t.armed
	t.raw, t.armed = nil, start
	return raw, ok
}

type result struct {
	status, hex, event, note string
}

var notes = []string{"", "System action", "Dead key", "Character", "No visible response", "Terminal action"}

// A system shortcut can change focus without delivering a key. Don't
// attribute focus reports to the chord or count their bytes as key input.
func (t *tap) finish(p probe, event *tcell.EventKey, invalid bool) *result {
	raw, ok := t.window(false)
	if invalid || !ok {
		return nil
	}
	raw = bytes.ReplaceAll(raw, []byte("\x1b[I"), nil)
	raw = bytes.ReplaceAll(raw, []byte("\x1b[O"), nil)
	switch {
	case event == nil && len(raw) == 0:
		return &result{status: "No input"}
	case event == nil || len(raw) == 0:
		return nil
	default:
		return &result{status: p.match(event), hex: fmt.Sprintf("% X", raw), event: describe(event)}
	}
}

func (r *result) automatic(e *tcell.EventKey) bool {
	if r.status == "Match" || r.status == "Alias" {
		return true
	}
	if e != nil && e.Key() == tcell.KeyRune && e.Modifiers() == 0 && unicode.IsPrint(e.Rune()) {
		r.note = "Character"
		return true
	}
	return false
}

func draw(s tcell.Screen, tests []probe, armed bool, review *result, message string, results []result) {
	index := len(results)
	p := tests[index]
	lines := []string{fmt.Sprintf("Turbo Go keyboard check   %d/%d", index+1, len(tests)), p.section(), "", p.chord, "Expected: " + p.action, ""}
	switch {
	case armed:
		lines = append(lines, "Press once now. Wait for next prompt.", "No key? Wait 4 seconds.", "Tab Skip   Backspace Undo   Esc Finish", "", message)
	case review != nil:
		lines = append(lines, review.status+"  "+review.hex, review.event, "What happened? Press one number.",
			"1 System   2 Dead key   3 Character", "4 Nothing  5 Terminal action",
			"Enter Keep   r Retry   Tab Skip", "Esc Finish   Clear dead key with Space")
	default:
		lines = append(lines, "Enter Start   Esc Finish", "Tab Skip   Backspace Undo", "", message)
	}
	if review == nil && message == "" && index > 0 {
		last := results[index-1]
		lines = append(lines, tests[index-1].chord+"  "+last.status+" "+last.note, last.event, last.hex)
	}
	s.Clear()
	for i, line := range lines {
		s.PutStr(0, i, line)
	}
	s.Show()
}

func session(ctx context.Context, s tcell.Screen, t *tap, tests []probe) ([]result, error) {
	if err := s.Init(); err != nil {
		_ = t.Close()
		return nil, err
	}
	defer s.Fini()
	defer t.window(false)
	s.EnablePaste()
	if s.HasMouse() {
		s.EnableMouse(tcell.MouseDragEvents)
		s.EnableFocus()
	}
	events := make(chan tcell.Event, 32)
	quit := make(chan struct{})
	defer func() {
		close(quit)
		for range events {
		}
	}()
	go s.ChannelEvents(events, quit)
	var results []result
	var pending *tcell.EventKey
	var timeout <-chan time.Time
	var pasting, invalid bool
	var review *result
	message := ""
	arm := func() {
		pending, invalid = nil, false
		t.window(true)
		timeout = time.After(4 * time.Second)
	}
	accept := func(r result) {
		i := len(results)
		results = append(results, r)
		review, timeout = nil, nil
		message = ""
		t.window(false)
		if i+1 < len(tests) && tests[i+1].section() == tests[i].section() {
			arm()
		}
	}
	for len(results) < len(tests) {
		draw(s, tests, timeout != nil, review, message, results)
		select {
		case <-ctx.Done():
			return results, ctx.Err()
		case <-timeout:
			timeout = nil
			review = t.finish(tests[len(results)], pending, invalid)
			if review == nil {
				message = "Unclear input discarded. Try again."
			} else if review.automatic(pending) {
				accept(*review)
			}
		case event, open := <-events:
			if !open {
				return results, fmt.Errorf("terminal closed")
			}
			switch e := event.(type) {
			case *tcell.EventError:
				return results, e
			case *tcell.EventPaste:
				pasting = e.Start()
				if pasting {
					t.window(false)
					timeout = nil
					message = "Paste discarded. Try again."
				}
			case *tcell.EventMouse:
				if timeout != nil {
					invalid = true
				}
			case *tcell.EventKey:
				if pasting {
					continue
				}
				if e.Key() == tcell.KeyCtrlC || e.Key() == tcell.KeyEsc {
					return results, nil
				}
				if e.Key() == tcell.KeyTab {
					accept(result{status: "Skipped"})
					continue
				}
				if e.Key() == tcell.KeyBackspace || e.Key() == tcell.KeyBackspace2 {
					if len(results) > 0 {
						results = results[:len(results)-1]
					}
					timeout, review = nil, nil
					t.window(false)
					message = "Enter to repeat this chord."
					continue
				}
				if timeout != nil {
					if pending != nil {
						invalid = true
						continue
					}
					pending = e
					timeout = time.After(150 * time.Millisecond)
					continue
				}
				if review == nil {
					if e.Key() == tcell.KeyEnter {
						arm()
					}
					continue
				}
				switch {
				case e.Key() == tcell.KeyRune && e.Rune() == 'r':
					review = nil
					arm()
					continue
				case e.Key() == tcell.KeyRune && e.Rune() >= '1' && e.Rune() <= '5':
					review.note = notes[e.Rune()-'0']
				case e.Key() != tcell.KeyEnter:
					continue
				}
				accept(*review)
			}
		}
	}
	return results, nil
}

func run() error {
	quick := flag.Bool("quick", false, "run the eight-chord prefix and navigation audit")
	resume := flag.String("resume", "", "continue from a previous Markdown report")
	from := flag.String("from", "", "rewind -resume to this chord, e.g. F1")
	only := flag.String("only", "", "comma-separated chords from -list")
	list := flag.Bool("list", false, "list supported chords")
	var info environment
	flag.StringVar(&info.layout, "layout", "unknown", "keyboard layout")
	flag.StringVar(&info.fn, "fn", "unknown", "function row setting")
	flag.StringVar(&info.option, "option", "unknown", "Option/Meta setting")
	flag.StringVar(&info.terminal, "terminal", "", "terminal name/version override")
	flag.BoolVar(&info.injected, "injected", false, "label synthetic input")
	flag.Parse()
	if flag.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", flag.Arg(0))
	}
	tests, err := plan(*quick, *only, *resume, *from)
	if err != nil {
		return err
	}
	if *list {
		for i, p := range tests {
			if i == 0 || tests[i-1].section() != p.section() {
				fmt.Println(p.section())
			}
			fmt.Println(" ", p.chord, p.action)
		}
		return nil
	}
	info.detect()
	if *resume != "" {
		info.previous = filepath.Base(*resume)
	}
	tty, err := tcell.NewDevTty()
	if err != nil {
		return err
	}
	t := &tap{Tty: tty}
	s, err := tcell.NewTerminfoScreenFromTty(t)
	if err != nil {
		_ = tty.Close()
		return err
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGHUP, syscall.SIGTERM)
	defer cancel()
	results, sessionErr := session(ctx, s, t, tests)
	if len(results) > 0 {
		if err := save(info, tests, results); err != nil {
			return err
		}
	}
	return sessionErr
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

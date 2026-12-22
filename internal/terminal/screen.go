// Package terminal isolates the embedded emulator from process and UI state.
package terminal

import (
	"errors"
	"io"
	"strings"
	"sync"
	"unicode/utf8"

	"charm.land/cvt"
	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/charmbracelet/x/ansi/parser"
	"github.com/rivo/uniseg"
)

const (
	historyLines = 256
	maxReply     = 64 << 10
)

// Modes describes input protocols enabled by the child.
type Modes struct {
	MouseUTF8, MouseUrxvt                                  bool
	CursorKeys, BracketedPaste                             bool
	MouseX10, MouseNormal, MouseButton, MouseAny, MouseSGR bool
}

// Cell contains display data only. In particular it never carries hyperlinks.
type Cell struct {
	Text  string
	Width int
	Style uv.Style
}

// Frame owns a row-major copy of the display. Revision changes on any
// potential damage, including cursor and mode changes.
type Frame struct {
	Cols, Rows        int
	X, Y              int
	Hidden, Alternate bool
	Modes             Modes
	Revision          uint64
	Cells             []Cell
	History           [][]Cell // trimmed primary rows, only for recall
}

// Screen serializes output, resize and snapshots. The caller owns the
// transport. reply must enqueue without waiting for a PTY write.
type Screen struct {
	covered   uv.Cell
	last      string
	position  uv.Position
	tail      string
	state     parser.State
	mu        sync.Mutex
	vt        *cvt.Emulator
	modes     Modes
	revision  uint64
	frozen    *Frame
	alternate *Frame
	reply     func(string) error
	done      chan struct{}
	// The reader alone writes these fields. A zero-byte pipe write joins
	// prior reads before the producer inspects or resets them.
	replies  []byte
	overflow bool
}

// New creates a screen with bounded history and starts its reply reader.
func New(cols, rows int, reply func(string) error) *Screen {
	s := &Screen{vt: cvt.NewEmulator(max(cols, 1), max(rows, 1)), reply: reply, done: make(chan struct{})}
	s.vt.SetScrollbackSize(historyLines)
	// CVT does not emit reset callbacks for extended modes 1005 and 1015.
	s.vt.RegisterEscHandler('c', func() bool {
		s.modes = Modes{}
		s.alternate = nil
		return false // let CVT apply the full terminal reset
	})
	// The AltScreen callback runs after CVT has switched screens. Capture
	// before the reset, including when output and the reset share one read.
	s.vt.RegisterCsiHandler(ansi.Command('?', 0, 'l'), func(params ansi.Params) bool {
		if s.vt.IsAltScreen() {
			for _, p := range params {
				switch ansi.DECMode(p.Param(0)) {
				case ansi.ModeAltScreen, ansi.ModeAltScreenSaveCursor:
					s.alternate = s.copyGrid(new(Frame))
					return false
				}
			}
		}
		return false
	})
	s.vt.SetCallbacks(cvt.Callbacks{
		EnableMode:  func(m ansi.Mode) { s.mode(m, true) },
		DisableMode: func(m ansi.Mode) { s.mode(m, false) },
	})
	go s.readReplies()
	return s
}

func (s *Screen) mode(m ansi.Mode, on bool) {
	switch m {
	case ansi.ModeCursorKeys:
		s.modes.CursorKeys = on
	case ansi.ModeBracketedPaste:
		s.modes.BracketedPaste = on
	case ansi.ModeMouseX10:
		s.modes.MouseX10 = on
	case ansi.ModeMouseNormal:
		s.modes.MouseNormal = on
	case ansi.ModeMouseButtonEvent:
		s.modes.MouseButton = on
	case ansi.ModeMouseAnyEvent:
		s.modes.MouseAny = on
	case ansi.ModeMouseExtUtf8:
		s.modes.MouseUTF8 = on
	case ansi.ModeMouseExtUrxvt:
		s.modes.MouseUrxvt = on
	case ansi.ModeMouseExtSgr:
		s.modes.MouseSGR = on
	}
}

func (s *Screen) readReplies() {
	defer close(s.done)
	buf := make([]byte, 4096)
	for {
		n, err := s.vt.Read(buf)
		if n == 0 && err == nil {
			continue
		}
		if n > maxReply-len(s.replies) {
			s.overflow = true
		} else if n > 0 && !s.overflow {
			s.replies = append(s.replies, buf[:n]...)
		}
		if err != nil {
			return
		}
	}
}

func (s *Screen) flush(send func(string) error) error {
	if _, err := s.vt.InputPipe().Write(nil); err != nil {
		return err
	}
	data, overflow := string(s.replies), s.overflow
	s.replies = s.replies[:0]
	s.overflow = false
	if overflow {
		return errors.New("terminal reply limit exceeded")
	}
	if data == "" {
		return nil
	}
	if send == nil {
		return io.ErrClosedPipe
	}
	return send(data)
}

// Feed applies a complete ordered chunk, even while the screen is hidden.
// A reply failure is fatal to the session.
func (s *Screen) Feed(data string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil {
		return io.ErrClosedPipe
	}
	s.revision++
	data = s.extend(s.tail + data)
	split := clusterBoundary(data)
	// Never delay a control sequence terminator. A child can be waiting
	// for the reply even when there will be no more output or redraws.
	// ESC starts a new sequence regardless of earlier parser state.
	start := strings.LastIndexByte(data, ansi.ESC)
	if start >= 0 {
		s.state = parser.GroundState
	} else {
		start = 0
	}
	for i := start; i < len(data); i++ {
		b := data[i]
		if s.state == parser.GroundState && b >= 32 && b < 127 {
			continue
		}
		if b >= 0xc2 && s.state == parser.GroundState {
			if i >= split {
				break
			}
			_, n := utf8.DecodeRuneInString(data[i:])
			i += n - 1
			continue
		}
		s.state, _ = parser.Table.Transition(s.state, b)
		if i >= split {
			split = len(data)
		}
	}
	s.tail = strings.Clone(data[split:])
	if split == 0 {
		return nil
	}
	if _, err := s.vt.WriteString(data[:split]); err != nil {
		return err
	}
	return s.flush(s.reply)
}

// CVT commits its last grapheme at each Write. Hold a trailing cluster
// until the next chunk or presentation, including any incomplete UTF-8.
// Bound the carry even for a stream consisting only of combining marks.
const maxClusterBytes = 256

func clusterBoundary(data string) int {
	end := len(data)
	if end == 0 || data[end-1] < 32 {
		return end
	}
	start := end - 1
	for start > 0 && end-start < utf8.UTFMax && !utf8.RuneStart(data[start]) {
		start--
	}
	if !utf8.FullRuneInString(data[start:]) {
		end = start
	}
	if end == 0 || data[end-1] < 32 {
		return end
	}
	if data[end-1] < utf8.RuneSelf {
		return end - 1
	}
	start = end
	for start > 0 && end-start < maxClusterBytes && data[start-1] >= utf8.RuneSelf {
		start--
	}
	for start < end && !utf8.RuneStart(data[start]) {
		start++
	}
	if start > 0 && end-start < maxClusterBytes && data[start-1] >= 32 && data[start-1] < utf8.RuneSelf {
		start--
	}
	g := uniseg.NewGraphemes(data[start:end])
	last := start
	for g.Next() {
		i, _ := g.Positions()
		last = start + i
	}
	return last
}

// A redraw can expose the base before its combining marks arrive.
// Extend only the live cell, leaving the cursor and earlier frames alone.
func (s *Screen) extend(data string) string {
	if s.last == "" || len(data) == 0 || !utf8.FullRuneInString(data) {
		return data
	}
	base := s.last
	s.last = ""
	if data[0] < utf8.RuneSelf || len(base) >= maxClusterBytes {
		return data
	}
	end := min(len(data), maxClusterBytes-len(base))
	cluster, _, _, _ := uniseg.FirstGraphemeClusterInString(base+data[:end], -1)
	if len(cluster) <= len(base) {
		return data
	}
	x, y := s.position.X, s.position.Y
	if x >= s.vt.Width() || y >= s.vt.Height() {
		return data
	}
	cell := s.vt.CellAt(x, y)
	if cell == nil || cell.Content != base {
		return data
	}
	// Replay from the original column so CVT recomputes the width,
	// continuation cells and pending wrap. Restore what was covered in
	// case the wider grapheme now has to start on the following row.
	s.vt.SetCell(x, y, &s.covered)
	_, _ = s.vt.WriteString(ansi.CursorHorizontalAbsolute(x + 1))
	s.paint(cluster)
	rest := data[len(cluster)-len(base):]
	if len(rest) > 0 && utf8.FullRuneInString(rest) {
		s.last = ""
	}
	return rest
}

func (s *Screen) present() {
	if s.tail == "" {
		return
	}
	end := len(s.tail)
	for i := end - 1; i >= 0 && end-i <= utf8.UTFMax; i-- {
		if utf8.RuneStart(s.tail[i]) {
			if !utf8.FullRuneInString(s.tail[i:]) {
				end = i
			}
			break
		}
	}
	if end == 0 {
		return
	}
	s.paint(s.tail[:end])
	s.tail = s.tail[end:]
}

func (s *Screen) paint(cluster string) {
	before := s.vt.CursorPosition()
	s.covered = uv.EmptyCell
	if c := s.vt.CellAt(before.X, before.Y); c != nil {
		s.covered = *c
	}
	_, _ = s.vt.WriteString(cluster)
	s.last = cluster
	s.position = before
	after := s.vt.CursorPosition()
	if after.Y != before.Y || after.X < before.X {
		s.position = uv.Position{Y: after.Y}
		s.covered = uv.EmptyCell
	}
}

// Resize updates the live grid only. Inspection clips the original frame.
func (s *Screen) Resize(cols, rows int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil {
		return io.ErrClosedPipe
	}
	if s.vt.Width() == cols && s.vt.Height() == rows {
		return nil
	}
	s.present()
	s.vt.Resize(max(cols, 1), max(rows, 1))
	s.revision++
	return s.flush(s.reply)
}

// Freeze records the frame after the runner drains bytes at a stop.
func (s *Screen) Freeze() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt != nil {
		s.frozen = s.capture(new(Frame))
	}
}

// Resume releases the stop snapshot without resetting the live emulator.
func (s *Screen) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.frozen = nil
}

// Snapshot returns a read-only frame independent of future output.
func (s *Screen) Snapshot() *Frame {
	return s.FrameForDraw(new(Frame))
}

// FrameForDraw reuses caller-owned storage for live frames. While paused
// it returns the immutable stop snapshot instead. Never pass a stop
// snapshot as scratch storage.
func (s *Screen) FrameForDraw(scratch *Frame) *Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.frozen != nil {
		return s.frozen
	}
	if s.vt == nil {
		return nil
	}
	return s.capture(scratch)
}

func (s *Screen) capture(f *Frame) *Frame {
	s.present()
	return s.copyGrid(f)
}

func (s *Screen) copyGrid(f *Frame) *Frame {
	v := s.vt
	p := v.CursorPosition()
	cells := f.Cells
	*f = Frame{Cols: v.Width(), Rows: v.Height(), X: p.X, Y: p.Y, Hidden: v.CursorHidden(), Alternate: v.IsAltScreen(), Modes: s.modes, Revision: s.revision}
	if len(cells) != f.Cols*f.Rows {
		cells = make([]Cell, f.Cols*f.Rows)
	}
	f.Cells = cells
	for y := range f.Rows {
		for x := range f.Cols {
			if c := v.CellAt(x, y); c != nil {
				f.Cells[y*f.Cols+x] = Cell{Text: c.Content, Width: c.Width, Style: c.Style}
			} else {
				f.Cells[y*f.Cols+x] = Cell{}
			}
		}
	}
	return f
}

// Close joins the reply reader and releases the grid and history.
func (s *Screen) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil {
		return nil
	}
	err := s.vt.Close()
	<-s.done
	s.vt = nil
	s.alternate = nil
	s.frozen = nil
	s.replies = nil
	s.reply = nil
	return err
}

// Recall holds the final display and, when available, the other screen.
// Scrollback precedes the primary grid. Neither frame references the emulator.
type Recall struct {
	Final, Other *Frame
}

// Recall snapshots the drained display even if a frozen frame is still open.
func (s *Screen) Recall() Recall {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.vt == nil {
		return Recall{}
	}
	f := s.capture(new(Frame))
	f.Hidden = true
	if f.Alternate {
		return Recall{Final: f}
	}
	f.History = make([][]Cell, s.vt.ScrollbackLen())
	for y := range f.History {
		line := s.vt.Scrollback().Line(y)
		row := make([]Cell, min(f.Cols, len(line)))
		for x := range row {
			c := line[x]
			row[x] = Cell{Text: c.Content, Width: c.Width, Style: c.Style}
		}
		f.History[y] = row
	}
	if s.alternate != nil {
		s.alternate.Hidden = true
		for _, c := range f.Cells {
			if c.Text != "" && c.Text != " " {
				return Recall{Final: f, Other: s.alternate}
			}
		}
		return Recall{Final: s.alternate, Other: f}
	}
	return Recall{Final: f}
}

package debug

import (
	"slices"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/google/go-dap"
)

// Delve recycles frame and variable handles at every stop.
var sessions atomic.Uint64

// PauseID names one suspended execution in one connection.
type PauseID struct {
	Session, Number uint64
}

// FrameID only has meaning within its PauseID.
type FrameID int

// Frame is a stack entry in the stopped goroutine.
type Frame struct {
	ID       FrameID
	Function string
	Location
}

// Value holds display data only. Variable handles never leave serve.
type Value struct{ Name, Text string }

// Scope holds the selected frame's local values.
type Scope struct {
	Frame  FrameID
	Values []Value
}

// Inspection selects an existing frame or extends the current stack.
// Revision increases with each change of interest, even when revisiting a frame.
type Inspection struct {
	Pause       PauseID
	Revision    uint64
	Frame       FrameID
	More        bool
	Expressions []string
}

const (
	stackRequest      = "stackTrace"
	scopesRequest     = "scopes"
	variablesRequest  = "variables"
	initialFrames     = 2 // Execution and its immediate caller on the stepping path.
	stackPage         = 16
	maxFrames         = 256
	maxLocals         = 512
	maxScopeBytes     = 64 << 10
	maxDisplayBytes   = 4096
	inspectionTimeout = 3 * time.Second
)

func display(s string) string {
	if len(s) <= maxDisplayBytes {
		return s
	}
	end := maxDisplayBytes
	for !utf8.RuneStart(s[end]) {
		end--
	}
	return strings.Clone(s[:end]) + "… (truncated)"
}

// Only the current request can advance an inspection. Replacing this
// slot abandons its timer and makes replies from old selections inert.
type pendingRequest struct {
	command string
	seq     int
	timeout <-chan time.Time
}

func (p pendingRequest) accepts(msg dap.Message) bool {
	r, ok := msg.(dap.ResponseMessage)
	return ok && p.seq != 0 && r.GetResponse().RequestSeq == p.seq && r.GetResponse().Command == p.command
}

func (s *Stop) pageSize() int {
	if len(s.Frames) == 0 {
		return initialFrames
	}
	return min(stackPage, maxFrames-len(s.Frames))
}

func (s *Stop) extend(body dap.StackTraceResponseBody) {
	frames := slices.Clone(s.Frames)
	count, limit := len(frames), s.pageSize()
	for _, f := range body.StackFrames[:min(len(body.StackFrames), limit)] {
		id := FrameID(f.Id)
		if id <= 0 || slices.ContainsFunc(frames, func(v Frame) bool { return v.ID == id }) {
			s.Problem = "Invalid frame from Delve"
			break
		}
		entry := Frame{ID: id, Function: display(f.Name), Location: Location{Line: f.Line}}
		if f.Source != nil {
			entry.Path = f.Source.Path
		}
		frames = append(frames, entry)
	}
	s.Frames = frames
	s.More = s.Problem == "" && len(frames) > count && len(frames) < maxFrames && (body.TotalFrames > len(frames) || body.TotalFrames == 0 && len(frames)-count == limit)
	if len(frames) == count {
		s.More = false
		s.Problem = "No more frames available"
	}
}

func (s *Stop) selectFrame(frame Frame) {
	s.Selected = frame.ID
	s.Path, s.Line = frame.Path, frame.Line
	s.Scope = Scope{Frame: frame.ID}
	s.Locals = nil
}

type localSnapshot struct {
	scope   Scope
	lines   []string
	problem string
}

func (s *Stop) variables(vars []dap.Variable) {
	remaining := maxScopeBytes
	for _, v := range vars[:min(len(vars), maxLocals)] {
		val := Value{display(v.Name), display(v.Value)}
		if val.Text == "" {
			val.Text = "(unavailable)"
		}
		remaining -= len(val.Name) + len(val.Text)
		if remaining < 0 {
			break
		}
		s.Scope.Values = append(s.Scope.Values, val)
		s.Locals = append(s.Locals, val.Name+" = "+val.Text)
	}
	if len(vars) > len(s.Scope.Values) {
		s.Locals = append(s.Locals, "… (truncated)")
	}
}

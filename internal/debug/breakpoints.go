package debug

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/google/go-dap"
)

// Breakpoints is one source's complete set of one-based lines for a launch.
type Breakpoints struct {
	Path  string
	Lines []int
}

// Keep errors short enough to see the line number in Messages. Resolve
// them against the same command directory as compiler diagnostics.
func (b Breakpoints) relativeTo(dir string) Breakpoints {
	if path, err := filepath.Rel(dir, b.Path); err == nil && len(path) < len(b.Path) {
		b.Path = path
	}
	return b
}

func (b Breakpoints) arguments() args {
	points := make([]dap.SourceBreakpoint, len(b.Lines))
	for i, line := range b.Lines {
		points[i].Line = line
	}
	return args{"source": dap.Source{Path: b.Path}, "breakpoints": points}
}

// Keep each failure navigable from Messages, even when the adapter rejects
// the whole request or omits the tail of the ordered response.
func (b Breakpoints) failure(reason string) error {
	var lines []error
	for _, line := range b.Lines {
		lines = append(lines, fmt.Errorf("%s:%d: breakpoint rejected: %s", b.Path, line, reason))
	}
	return errors.Join(lines...)
}

func (b Breakpoints) verify(points []dap.Breakpoint) error {
	if len(points) > len(b.Lines) {
		return fmt.Errorf("%s: unexpected breakpoint count from Delve (%d for %d)", b.Path, len(points), len(b.Lines))
	}
	var problems []error
	for i, point := range points {
		if !point.Verified {
			reason := point.Message
			if reason == "" {
				reason = "choose an executable line"
			}
			problems = append(problems, fmt.Errorf("%s:%d: unverified breakpoint: %s", b.Path, b.Lines[i], reason))
		}
	}
	if len(points) < len(b.Lines) {
		reason := fmt.Sprintf("incomplete response from Delve (%d of %d)", len(points), len(b.Lines))
		b.Lines = b.Lines[len(points):]
		problems = append(problems, b.failure(reason))
	}
	return errors.Join(problems...)
}

package runner

import (
	"regexp"
	"strconv"
	"strings"
)

var testLocation = regexp.MustCompile(`(?m)^\s*(.+?\.go):([0-9]+)(?::([0-9]+))?(?::|\s+\+0x|$)`)

func (s *testStream) output(e TestEvent, item *testState) {
	if item != nil && e.OutputType == "frame" && strings.HasPrefix(strings.TrimSpace(e.Output), "--- ") {
		// A normal test summary follows recovered panic logging. A
		// fatal testing panic emits its stack after this summary.
		if s.crashTest == e.Test {
			s.resetCrash()
		}
		item.summary = true
	}
	if strings.HasPrefix(e.Output, "*** Test killed") && strings.Contains(e.Output, ": ran too long (") {
		// cmd/go can kill a test binary before testing starts its alarm.
		s.crash, s.crashTest = TimedOut, e.Test
	} else if e.OutputType == "" {
		s.observeCrash(e, item)
	} else {
		s.header = ""
	}
	if item == nil || item.summary || e.OutputType == "frame" {
		return
	}
	if e.OutputType == "error" {
		if !item.assertion {
			item.TestCase = TestCase{Name: item.Name}
			item.assertion = true
		}
		item.partial = ""
		// A later testing assertion proves execution continued after
		// any panic-like output printed by this test.
		if e.Test == s.crashTest {
			s.resetCrash()
		}
	}
	if e.OutputType == "error" || e.OutputType == "error-continue" || e.OutputType == "skip" || e.OutputType == "" {
		item.locate(e)
	}
}

func (c *TestCase) locate(e TestEvent) {
	if c.File != "" && c.priority {
		return
	}
	text := e.Output
	if c.partial != "" {
		text = c.partial + text
		c.partial = ""
	}
	if !strings.HasSuffix(text, "\n") && len(text) < 8192 {
		c.partial = text
		return
	}
	m := testLocation.FindStringSubmatch(text)
	if m == nil || len(m[1]) > 4096 {
		return
	}
	priority := e.OutputType == "error" || e.OutputType == "error-continue" || e.Action == "build-output"
	testFrame := strings.HasSuffix(m[1], "_test.go") && strings.Contains(text, " +0x")
	if !priority && c.File != "" && !testFrame {
		return
	}
	priority = priority || testFrame
	line, err := strconv.Atoi(m[2])
	if err != nil || line <= 0 {
		return
	}
	c.File, c.Line, c.priority = strings.Clone(m[1]), line, priority
	c.Column, _ = strconv.Atoi(m[3])
	detail := strings.TrimSpace(text)
	c.Detail = strings.Clone(detail[:min(len(detail), 1024)])
}

// A runtime header can follow unterminated stdout and span JSON records.
// Keep stack evidence separate from normal output and parent assertions.
func (s *testStream) observeCrash(e TestEvent, item *testState) {
	line := s.header + e.Output
	s.header = ""
	if !strings.HasSuffix(line, "\n") {
		s.header = strings.Clone(line[max(0, len(line)-64):])
	}
	if s.crash == "" {
		switch {
		case strings.Contains(line, "panic: test timed out after "):
			s.pending, s.crashTest = TimedOut, e.Test
		case strings.Contains(line, "panic: "), strings.Contains(line, "fatal error: "):
			s.pending, s.crashTest = Panicked, e.Test
		}
		if s.pending != "" && (strings.HasPrefix(line, "goroutine ") && strings.Contains(line, "[") ||
			item != nil && item.summary && strings.Contains(line, "[recovered, repanicked]")) {
			s.crash = s.pending
			s.childFrame = item != nil && item.childFailed
		}
	}
	if s.crash == "" || s.stackDone {
		return
	}
	// An ordinary callback need not be a closure. Inspect the enclosing
	// calls back to tRunner, keeping a parent or cleanup panic separate.
	if s.crash == Panicked && s.childFrame {
		top, _, _ := strings.Cut(s.crashTest, "/")
		// The Cleanup wrapper alone does not identify its owner.
		// Keep a separate diagnostic unless a nested callback like
		// TestX.func1.1 links this cleanup to the failed child.
		if _, tail, ok := strings.Cut(line, "."+top+".func"); ok {
			symbol, _, _ := strings.Cut(tail, "(")
			s.nestedClosure = strings.Contains(symbol, ".")
		}
		if strings.Contains(line, "."+top+"(") || (!s.nestedClosure && strings.HasPrefix(line, "testing.(*common).Cleanup.")) {
			s.childFrame = false
		}
	}
	if s.crashFrame.priority {
		if strings.HasPrefix(line, "testing.tRunner(") || strings.HasPrefix(line, "goroutine ") {
			s.stackDone = true
		}
		return
	}
	switch {
	case strings.HasPrefix(line, "goroutine "):
		s.waiting = false
	case strings.HasPrefix(line, "testing.(*T).Run("), strings.HasPrefix(line, "testing.(*T).Parallel("):
		s.waiting = true
	case !s.waiting && strings.HasPrefix(line, "\t") && strings.Contains(line, " +0x"):
		s.crashFrame.locate(TestEvent{Output: line})
	}
}

func (s *testStream) applyFrame(c *TestCase) {
	f := s.crashFrame
	c.File, c.Line, c.Column, c.Detail, c.priority = f.File, f.Line, f.Column, f.Detail, f.priority
}

func (s *testStream) resetCrash() {
	s.pending, s.crash, s.crashTest, s.header = "", "", "", ""
	s.crashFrame = TestCase{}
	s.nestedClosure = false
	s.childFrame, s.waiting, s.stackDone, s.crashReported = false, false, false, false
}

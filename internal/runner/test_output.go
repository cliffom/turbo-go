package runner

import (
	"regexp"
	"strconv"
	"strings"
)

var testLocation = regexp.MustCompile(`(?m)^\s*(.+?\.go):([0-9]+)(?::([0-9]+))?(?::|\s+\+0x|$)`)

func (s *testStream) output(e TestEvent, item *testState) {
	// A normal testing summary ends any provisional crash text, such
	// as a literal panic message in an example's expected output.
	if e.OutputType == "frame" && e.Test == "" && (e.Output == "FAIL\n" || e.Output == "PASS\n") {
		s.resetCrash()
	}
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
	// A previous traceback may be a recovered panic printed by the
	// program. A fresh alarm starts a new dump even without a summary.
	if strings.Contains(line, "panic: test timed out after ") {
		s.resetCrash()
		s.pending, s.crashTest = TimedOut, e.Test
	} else if s.pending != TimedOut && (strings.Contains(line, "panic: ") || strings.Contains(line, "fatal error: ")) {
		s.resetCrash()
		s.pending, s.crashTest = Panicked, e.Test
	}
	if !strings.HasSuffix(line, "\n") {
		s.header = strings.Clone(line[max(0, len(line)-64):])
	}
	if s.pending != "" && s.crash == "" {
		// test2json may leave a sibling's name on a worker panic.
		// Keep the candidate until the testing re-panic marker (which
		// may span records) or a bare goroutine dump disambiguates it.
		marker := item != nil && item.summary && strings.Contains(line, "[recovered, repanicked]")
		stack := strings.HasPrefix(line, "goroutine ") && strings.Contains(line, "[")
		if marker || stack {
			s.crash = s.pending
			s.childFrame = item != nil && item.childFailed
			if s.crash == Panicked && item != nil && item.summary && !marker {
				s.crashTest = ""
				s.crashReported = true
			}
		}
	}
	if s.crash == "" || s.stackDone {
		return
	}
	// An ordinary callback need not be a closure. Inspect the enclosing
	// calls back to tRunner, keeping a parent or cleanup panic separate.
	if s.crash == TimedOut {
		s.timeoutFrame(line)
		return
	}
	if s.crash == Panicked && s.childFrame {
		top, _, _ := strings.Cut(s.crashTest, "/")
		if strings.HasPrefix(line, "testing.(*common).Cleanup.") {
			s.cleanup = true
		}
		if strings.Contains(line, "."+top+"(") {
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
	s.crashFrame, s.stackCandidate = TestCase{}, TestCase{}
	s.cleanup = false
	s.childFrame, s.waiting, s.stackDone, s.crashReported = false, false, false, false
}

// Timeout dumps contain all goroutines. Commit a candidate only after
// seeing the test runner itself on that stack, skipping waiting ancestors.
func (s *testStream) timeoutFrame(line string) {
	switch {
	case strings.HasPrefix(line, "goroutine "):
		s.waiting = false
		s.stackCandidate = TestCase{}
	case strings.HasPrefix(line, "testing.(*T).Run("), strings.HasPrefix(line, "testing.(*T).Parallel("):
		s.waiting = true
	case s.waiting:
		return
	case strings.HasPrefix(line, "testing.tRunner("):
		if s.stackCandidate.priority {
			s.crashFrame = s.stackCandidate
			s.stackDone = true
		}
	case strings.HasPrefix(line, "\t") && strings.Contains(line, " +0x"):
		s.stackCandidate.locate(TestEvent{Output: line})
	}
}

// Successful dependencies may emit compiler notes. Only promote the
// diagnostics for a package Go actually reports as a failed build.
func (s *testStream) buildEvent(e TestEvent) {
	if e.Action == "build-fail" {
		s.build = true
		if d := s.buildNotes[e.ImportPath]; d != nil {
			s.diagnostic = *d
		}
		return
	}
	if len(e.ImportPath) > nameLimit {
		return
	}
	if s.buildNotes == nil {
		s.buildNotes = make(map[string]*TestCase)
	}
	d := s.buildNotes[e.ImportPath]
	// A new tool (for example vet after compilation) starts its
	// own batch under the same import path.
	if d == nil || strings.HasPrefix(e.Output, "# ") {
		if len(s.buildNotes) >= 64 {
			// Compiler output arrives in package batches. Keep recent
			// batches bounded even under verbose compiler flags.
			clear(s.buildNotes)
		}
		d = &TestCase{}
		s.buildNotes[e.ImportPath] = d
	}
	d.locate(e)
}

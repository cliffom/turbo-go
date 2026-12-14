package runner

import (
	"regexp"
	"strconv"
	"strings"
)

var testLocation = regexp.MustCompile(`(?m)^\s*(.+?\.go):([0-9]+)(?::([0-9]+))?(?::|\s+\+0x|$)`)

func (s *testStream) output(e TestEvent, item *testState) {
	if item != nil && e.OutputType == "frame" && strings.HasPrefix(strings.TrimSpace(e.Output), "--- FAIL:") {
		item.failureFrame = true
	}
	if e.OutputType == "" {
		switch {
		case strings.HasPrefix(e.Output, "panic: test timed out after "):
			s.pending, s.crashTest = TimedOut, e.Test
		case strings.HasPrefix(e.Output, "panic: "), strings.HasPrefix(e.Output, "fatal error: "):
			s.pending, s.crashTest = Panicked, e.Test
			if item != nil && item.failureFrame && strings.Contains(e.Output, "[recovered, repanicked]") {
				s.crash = Panicked
			}
		case s.pending != "" && strings.HasPrefix(e.Output, "goroutine ") && strings.Contains(e.Output, "["):
			s.crash = s.pending
		}
	}
	if item == nil || e.OutputType == "frame" {
		return
	}
	if item.failureFrame && s.pending == Panicked && !item.priority && e.OutputType == "" && strings.HasPrefix(e.Output, "panic: ") {
		item.File, item.Detail, item.partial = "", "", ""
		item.Line, item.Column = 0, 0
	}
	if e.OutputType == "error" {
		item.partial = ""
		item.assertion = true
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

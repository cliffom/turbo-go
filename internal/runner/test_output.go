package runner

import (
	"regexp"
	"strconv"
	"strings"
)

var testLocation = regexp.MustCompile(`(?m)^\s*(.+?\.go):([0-9]+)(?::([0-9]+))?(?::|\s+\+0x|$)`)

func (s *testStream) output(e TestEvent, item *testState) {
	if e.OutputType == "" {
		switch {
		case strings.HasPrefix(e.Output, "panic: test timed out after "):
			s.crash = TimedOut
		case strings.HasPrefix(e.Output, "panic: "), strings.HasPrefix(e.Output, "fatal error: "):
			if s.crash == "" {
				s.crash = Panicked
			}
		}
	}
	if item == nil || e.OutputType == "frame" {
		return
	}
	if e.OutputType == "error" || e.OutputType == "skip" || e.OutputType == "" {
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
	}
	m := testLocation.FindStringSubmatch(text)
	if m == nil || len(m[1]) > 4096 {
		return
	}
	priority := e.OutputType == "error" || e.Action == "build-output" || strings.HasSuffix(m[1], "_test.go")
	if !priority && c.File != "" {
		return
	}
	line, err := strconv.Atoi(m[2])
	if err != nil || line <= 0 {
		return
	}
	c.File, c.Line, c.priority = strings.Clone(m[1]), line, priority
	c.Column, _ = strconv.Atoi(m[3])
	detail := strings.TrimSpace(text)
	c.Detail = strings.Clone(detail[:min(len(detail), 1024)])
}

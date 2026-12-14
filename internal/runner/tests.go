package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// TestRequest runs one prepared package, optionally restricted to a test path.
// Single is explicit so a missing selection can never turn into a package run.
type TestRequest struct {
	Dir    string
	Env    []string
	Single bool
	Name   string
}

// TestFilter quotes each component separately for testing's slash matcher.
func TestFilter(name string) (string, error) {
	if name == "" || strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\x00\n\r") {
		return "", errors.New("select a named test first")
	}
	// Go rewrites whitespace and non-printing runes in filters. Only
	// accept exact names as reported by the test event stream.
	if !utf8.ValidString(name) || strings.IndexFunc(name, func(r rune) bool { return unicode.IsSpace(r) || !unicode.IsPrint(r) }) >= 0 {
		return "", errors.New("select the exact name from Test Results")
	}
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	return strings.Join(parts, "/"), nil
}

// TestEvent is a single ordered go test -json record. Elapsed is in seconds.
type TestEvent struct {
	Action, Package, Test   string
	Output, OutputType      string
	ImportPath, FailedBuild string
	Key, Value, Path        string
	Time                    time.Time
	Elapsed                 float64
}

// TestOutcome describes a completed request or test case.
type TestOutcome string

// Distinct outcomes keep selection and infrastructure errors separate from assertions.
const (
	Passed       TestOutcome = "Passed"
	Failed       TestOutcome = "Failed"
	Skipped      TestOutcome = "Skipped"
	Canceled     TestOutcome = "Canceled"
	NoTests      TestOutcome = "No tests"
	NoMatch      TestOutcome = "No matching test"
	BuildFailed  TestOutcome = "Build failed"
	Panicked     TestOutcome = "Panic"
	TimedOut     TestOutcome = "Timeout"
	RunnerFailed TestOutcome = "Runner failed"
)

// TestCase retains the first actionable location independently of the log tail.
type TestCase struct {
	Name, File, Detail string
	partial            string
	priority           bool
	Line, Column       int
	Outcome            TestOutcome
	Elapsed            float64
}

// TestResult is transferred once, after the process and both streams finish.
type TestResult struct {
	Outcome                          TestOutcome
	Package, Output, Stderr, Problem string
	Elapsed                          float64
	Passed, Failed, Skipped          int
	Cases                            []TestCase
	Truncated, CasesOmitted          bool
	unfinished                       bool
	parents                          map[string]string
}

// SelectionProblem checks the observed run tree, including successful
// parents omitted from the rows. A slash may be part of a sibling name.
func (r TestResult) SelectionProblem(name string) string {
	if !strings.Contains(name, "/") {
		return ""
	}
	if r.CasesOmitted || r.unfinished || r.Outcome == Canceled || r.Outcome == RunnerFailed || r.Outcome == TimedOut || r.Outcome == Panicked {
		return "Incomplete results, run the parent from source"
	}
	return r.RerunProblem(name)
}

// RerunProblem checks for conflicts with a previously validated request
// without requiring a canceled or timed-out retry to finish.
func (r TestResult) RerunProblem(name string) string {
	if !strings.Contains(name, "/") {
		return ""
	}
	const overlap = "ambiguous subtest path, run the parent"
	// Only leaf results can be isolated by matching exactly this many
	// slash components. Multiple locations for one leaf are harmless.
	for other := range r.parents {
		if strings.HasPrefix(other, name+"/") {
			return overlap
		}
	}
	if r.parents == nil && !r.unfinished {
		for _, c := range r.Cases {
			if strings.Contains(c.Name, "/") && (strings.HasPrefix(c.Name, name+"/") || strings.HasPrefix(name, c.Name+"/")) {
				return overlap
			}
		}
	}
	// If setup stopped before the selected leaf ran, observing only a
	// prefix is consistent with the previously validated request.
	owner, completed := r.parents[name]
	if !completed {
		return ""
	}
	for i := strings.LastIndexByte(name, '/'); i > 0; i = strings.LastIndexByte(name[:i], '/') {
		prefix := name[:i]
		if prefix == owner {
			owner = r.parents[owner]
			continue
		}
		if _, seen := r.parents[prefix]; seen {
			return overlap
		}
	}
	return ""
}

// testSkip excludes deeper slash paths for a selected leaf. Go otherwise
// runs newly added siblings such as "a/b" when the user reruns "a".
func testSkip(name, filter string) string {
	if strings.Contains(name, "/") {
		return filter + "/.*"
	}
	return ""
}

// Run streams events synchronously. Call from a worker and keep emit cancellable.
func (r TestRequest) Run(ctx context.Context, emit func(TestEvent)) TestResult {
	if ctx.Err() != nil {
		return TestResult{Outcome: Canceled}
	}
	if r.Dir == "" || (!r.Single && r.Name != "") {
		return TestResult{Outcome: RunnerFailed, Problem: "invalid test request"}
	}
	// A package run must not inherit a narrower selection from GOFLAGS.
	// Keep -fullpath locations navigable even with GOFLAGS=-trimpath.
	args := []string{"test", "-json", "-trimpath=false", "-count=1", "-fullpath", "-list=", "-bench=", "-fuzz=", "-failfast=false"}
	filter := ""
	if r.Single {
		var err error
		filter, err = TestFilter(r.Name)
		if err != nil {
			return TestResult{Outcome: RunnerFailed, Problem: err.Error()}
		}
	}
	args = append(args, "-run="+filter, "-skip="+testSkip(r.Name, filter))
	child, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := goCommand(child, r.Dir, r.Env, append(args, ".")...)
	// Ask for JSON build diagnostics even when the parent Go command
	// uses the legacy text mode. Preserve other per-process settings.
	for i, entry := range cmd.Env {
		if strings.HasPrefix(entry, "GODEBUG=") {
			cmd.Env[i] = entry + ",gotestjsonbuildtext=0"
		}
	}
	s := newTestStream(r.Name, emit, cancel)
	var stderr logTail
	cmd.Stdout, cmd.Stderr = s, &stderr
	err := cmd.Run()
	return s.finish(ctx, err, &stderr)
}

const (
	recordLimit = 1 << 20
	logLimit    = 64 << 10
	caseLimit   = 2048
	nameLimit   = 4096
)

type logTail struct {
	bytes     []byte
	truncated bool
}

func (l *logTail) Write(p []byte) (int, error) {
	n := len(p)
	if n >= logLimit {
		l.truncated = l.truncated || n > logLimit || len(l.bytes) > 0
		l.bytes = append(l.bytes[:0], p[n-logLimit:]...)
		return n, nil
	}
	// Compact in batches so tiny writes do not copy the entire log.
	if len(l.bytes)+n > 2*logLimit {
		l.bytes = append(l.bytes[:0], l.bytes[len(l.bytes)-logLimit:]...)
	}
	l.bytes = append(l.bytes, p...)
	l.truncated = l.truncated || len(l.bytes) > logLimit
	return n, nil
}

func (l *logTail) String() string {
	return string(l.bytes[max(0, len(l.bytes)-logLimit):])
}

type testStream struct {
	launchError                                   string
	ran                                           bool
	selectedSkip, noTests                         bool
	buildNotes                                    map[string]*TestCase
	stackCandidate                                TestCase
	cleanup                                       bool
	result                                        TestResult
	want                                          string
	emit                                          func(TestEvent)
	cancel                                        context.CancelFunc
	line                                          []byte
	log                                           logTail
	active                                        map[string]*testState
	started, matched, build                       bool
	terminal                                      string
	crash, pending                                TestOutcome
	crashTest, header                             string
	crashFrame                                    TestCase
	childFrame, waiting, stackDone, crashReported bool
	diagnostic                                    TestCase
}

// Preserve the failing ancestry even when a summary adds no result row.
type failure struct {
	name   string
	index  int
	nested bool
}

type testState struct {
	lastFailure *failure
	TestCase
	owner                                           *testState
	parent, childFailed, assertion, paused, summary bool
}

func newTestStream(name string, emit func(TestEvent), cancel context.CancelFunc) *testStream {
	return &testStream{want: name, emit: emit, cancel: cancel, active: make(map[string]*testState)}
}

// Keep draining on a decoding error while cancellation tears down the group.
func (s *testStream) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 && s.result.Problem == "" {
		line, rest, complete := bytes.Cut(p, []byte{'\n'})
		if len(s.line)+len(line) > recordLimit {
			s.invalid("go test JSON record exceeds 1 MiB")
			break
		}
		s.line = append(s.line, line...)
		p = rest
		if !complete {
			break
		}
		var event TestEvent
		if err := json.Unmarshal(s.line, &event); err != nil {
			s.invalid("malformed go test JSON: " + err.Error())
			break
		}
		s.line = s.line[:0]
		s.consume(event)
	}
	return n, nil
}

func (s *testStream) invalid(problem string) {
	s.result.Problem = problem
	s.cancel()
}

func (s *testStream) consume(e TestEvent) {
	if len(e.Test) > nameLimit || s.terminal != "" {
		s.invalid("invalid test name or event after package completion")
		return
	}
	if e.Package == "" {
		e.Package = e.ImportPath
	}
	if s.emit != nil {
		s.emit(e)
	}
	if e.Output != "" {
		_, _ = s.log.Write([]byte(e.Output))
	}
	switch e.Action {
	case "build-output", "build-fail":
		s.buildEvent(e)
		return
	case "start":
		if s.started || e.Package == "" || e.Test != "" {
			s.invalid("invalid package start")
			return
		}
		s.started = true
		s.result.Package = e.Package
		return
	}
	if !s.started || e.Package != s.result.Package {
		s.invalid("missing or inconsistent package start")
		return
	}
	item := s.active[e.Test]
	switch e.Action {
	case "run":
		s.ran = true
		s.resetCrash()
		if item != nil || e.Test == "" || len(s.active) >= caseLimit {
			s.invalid("invalid test start or too many simultaneous tests")
			return
		}
		s.matched = s.matched || s.want == e.Test
		parent := s.parent(e.Test)
		s.active[e.Test] = &testState{TestCase: TestCase{Name: e.Test}, owner: parent}
	case "attr", "artifacts":
		// Metadata is already delivered to emit in stream order.
		return
	case "pause", "cont":
		if item == nil {
			s.invalid("unexpected parallel test event")
			return
		}
		item.paused = e.Action == "pause"
	case "output":
		// A former leaf can now have children excluded by -skip. Go
		// reports PASS for the parent even when no test body ran.
		if e.Test == "" && strings.HasPrefix(e.Output, "ok  \t"+e.Package+"\t") {
			s.noTests = strings.HasSuffix(e.Output, " [no tests to run]\n")
		}
		if !s.ran && e.Test == "" && (strings.HasPrefix(e.Output, "fork/exec ") || strings.HasPrefix(e.Output, "exec: ")) {
			s.launchError = strings.TrimSpace(e.Output)
		}
		s.output(e, item)
	case "pass", "skip", "fail":
		if e.Test == "" {
			s.terminal = e.Action
			if e.FailedBuild != "" {
				s.buildEvent(TestEvent{Action: "build-fail", ImportPath: e.FailedBuild})
			}
			s.result.Elapsed = e.Elapsed
			return
		}
		if item == nil {
			s.invalid("test completed without a start")
			return
		}
		delete(s.active, e.Test)
		// A slash is legal in a sibling's name. An inferred owner
		// which completed first cannot be the actual parent.
		s.reconcile(item)
		if item.owner != nil {
			item.owner.parent = true
		}
		s.complete(e, item)
	default:
		s.invalid("unknown go test action: " + e.Action)
	}
}

// A slash can occur inside the name passed to t.Run.
func (s *testStream) parent(name string) *testState {
	for {
		i := strings.LastIndexByte(name, '/')
		if i < 0 {
			return nil
		}
		name = name[:i]
		if p := s.active[name]; p != nil && !p.paused {
			return p
		}
	}
}

func (s *testStream) reconcile(item *testState) {
	for item.owner != nil && s.active[item.owner.Name] != item.owner {
		item.owner = item.owner.owner
	}
}

func (s *testStream) complete(e TestEvent, item *testState) {
	// Keep only completed relationships, including hidden parents.
	// An interrupted tree cannot validate a new selection.
	if strings.Contains(e.Test, "/") {
		if s.result.parents == nil {
			s.result.parents = make(map[string]string)
		}
		switch {
		case len(s.result.parents) >= 2*caseLimit:
			s.result.Truncated, s.result.CasesOmitted = true, true
		case item.owner != nil:
			s.result.parents[e.Test] = item.owner.Name
		default:
			s.result.parents[e.Test] = ""
		}
	}
	// Timeout output can be tagged with a sibling whose terminal
	// action was delayed. Attribute it only after all summaries.
	if e.Test == s.crashTest && e.Action == "fail" && s.crash == Panicked {
		s.crashReported = true
	}
	if s.crashTest == e.Test && !item.summary {
		s.pending = ""
		if e.Action != "fail" {
			s.resetCrash()
		}
	}
	// A real ancestor cannot pass or skip after a child failure.
	// Reparent the failure when concurrent siblings share a prefix.
	if item.childFailed && e.Action != "fail" {
		// This apparent parent cannot establish which of its observed
		// descendants really belonged to it. Reject overlapping paths.
		for child, parent := range s.result.parents {
			if parent == e.Test {
				s.result.parents[child] = ""
			}
		}
		if item.owner != nil {
			item.owner.childFailed = true
			item.owner.lastFailure = item.lastFailure
		}
		item.parent, item.childFailed = false, false
	}
	if e.Action != "fail" && strings.HasPrefix(s.want, e.Test+"/") {
		// Testing runs ancestors even when the selected child disappeared.
		return
	}
	if e.Action == "fail" && item.owner != nil {
		item.owner.childFailed = true
		item.owner.lastFailure = &failure{name: e.Test, index: -1, nested: item.childFailed}
	}
	if e.Action == "fail" && e.Test == s.crashTest && s.crash == Panicked && item.childFailed && s.childFrame {
		s.attributeCrash(item.lastFailure)
	}
	ownCrash := e.Action == "fail" && e.Test == s.crashTest && s.crash == Panicked && !s.childFrame
	if item.parent && (e.Action == "pass" || e.Action == "fail" && item.childFailed && !item.assertion && !ownCrash) {
		return
	}
	if ownCrash && !item.assertion {
		s.applyFrame(&item.TestCase)
	}
	item.Elapsed = e.Elapsed
	switch e.Action {
	case "fail":
		item.Outcome = Failed
		s.result.Failed++
	case "skip":
		if e.Test == s.want {
			s.selectedSkip = true
		}
		item.Outcome = Skipped
		s.result.Skipped++
	default:
		item.Outcome = Passed
		s.result.Passed++
	}
	idx := s.keep(item.TestCase)
	if item.owner != nil && e.Action == "fail" {
		item.owner.lastFailure.index = idx
	}
}

// A traceback can arrive after every subtest has completed. A callback
// may be defined at any lexical depth and then passed to a different
// t.Run, so never infer a path through several failed levels from its name.
func (s *testStream) attributeCrash(f *failure) {
	if f == nil || f.nested || s.cleanup {
		s.crashTest = ""
		return
	}
	s.crashTest = f.name
	if f.index >= 0 {
		c := &s.result.Cases[f.index]
		if !c.priority {
			s.applyFrame(c)
		}
	}
}

func (s *testStream) keep(c TestCase) int {
	if len(s.result.Cases) < caseLimit {
		s.result.Cases = append(s.result.Cases, c)
		return len(s.result.Cases) - 1
	}
	s.result.Truncated, s.result.CasesOmitted = true, true
	if c.Outcome != Passed && c.Outcome != Skipped {
		for i := len(s.result.Cases) - 1; i >= 0; i-- {
			if s.result.Cases[i].Outcome == Passed || s.result.Cases[i].Outcome == Skipped {
				s.result.Cases[i] = c
				return i
			}
		}
	}
	return -1
}

func (s *testStream) finish(ctx context.Context, err error, stderr *logTail) TestResult {
	r := &s.result
	// os.Exit can produce an ordinary package failure without completing
	// the enclosing test or discovering the rest of its subtests.
	r.unfinished = len(s.active) != 0
	r.Output, r.Stderr = s.log.String(), stderr.String()
	r.Truncated = r.Truncated || s.log.truncated || stderr.truncated
	var exit *exec.ExitError
	switch {
	case ctx.Err() != nil:
		r.Outcome = Canceled
	case r.Problem != "":
		r.Outcome = RunnerFailed
	case len(s.line) != 0:
		r.Outcome, r.Problem = RunnerFailed, "truncated go test JSON record"
	case err != nil && !errors.As(err, &exit):
		r.Outcome, r.Problem = RunnerFailed, err.Error()
	case s.build:
		r.Outcome = BuildFailed
		s.diagnostic.Outcome = BuildFailed
		s.keep(s.diagnostic)
	case s.terminal == "fail" && !s.ran && s.launchError != "":
		r.Outcome, r.Problem = RunnerFailed, s.launchError
	case s.terminal == "fail":
		r.Outcome = Failed
		if s.crash != "" {
			r.Outcome = s.crash
		} else if s.pending != "" && (len(s.active) > 0 || s.crashTest == "") {
			r.Outcome = s.pending
		}
	case err != nil:
		r.Outcome, r.Problem = RunnerFailed, fmt.Sprintf("go test: %v", err)
	case s.terminal == "" || len(s.active) > 0 || r.Failed != 0:
		r.Outcome, r.Problem = RunnerFailed, "incomplete or inconsistent go test results"
	case s.noTests && strings.Contains(s.want, "/") && r.Passed > 0:
		r.Outcome, r.Problem = NoMatch, "No tests ran, select the parent from source"
		r.Passed, r.Cases = 0, nil
	case s.want != "" && !s.matched:
		r.Outcome = NoMatch
	case r.Passed+r.Skipped == 0:
		r.Outcome = NoTests
	case s.selectedSkip || r.Passed == 0:
		r.Outcome = Skipped
	default:
		r.Outcome = Passed
	}
	// Edits since selection can introduce a second callback that Go runs
	// as a partial match. Never report that as an isolated success.
	if problem := r.RerunProblem(s.want); problem != "" && r.Problem == "" {
		r.Problem = problem
		if r.Outcome == Passed || r.Outcome == Skipped || r.Outcome == NoMatch || r.Outcome == NoTests {
			r.Outcome = RunnerFailed
		}
	}
	// A timeout or kill may omit individual terminal records. Preserve
	// actual assertions without declaring every parallel test a failure.
	// A sequential subtest leaves the ancestors waiting in t.Run.
	// Only competing leaves make the active test ambiguous.
	waiting := make(map[*testState]bool)
	for _, item := range s.active {
		s.reconcile(item)
		if !item.paused {
			waiting[item.owner] = true
		}
	}
	var leaf *testState
	leaves := 0
	for _, item := range s.active {
		if !item.paused && !waiting[item] {
			leaves++
			leaf = item
		}
	}
	if r.Outcome == TimedOut {
		s.crashTest = ""
	}
	if s.crashReported {
		leaf = nil
	}
	if leaves == 1 && leaf != nil && (r.Outcome == TimedOut || r.Outcome == Panicked) {
		s.crashTest = leaf.Name
	}
	for _, item := range s.active {
		if !item.assertion {
			if item != leaf || leaves != 1 || (r.Outcome != TimedOut && r.Outcome != Panicked) {
				continue
			}
			s.applyFrame(&item.TestCase)
		}
		item.Outcome = Failed
		r.Failed++
		s.keep(item.TestCase)
	}
	if (r.Outcome == TimedOut || r.Outcome == Panicked) && s.crashFrame.File != "" {
		s.keepCrash(leaves)
	}
	return *r
}

// Preserve an independent diagnostic when an earlier assertion already
// occupies the case, or the interrupted test cannot be identified.
func (s *testStream) keepCrash(leaves int) {
	frame := s.crashFrame
	for _, c := range s.result.Cases {
		if c.Outcome == Failed && c.File == frame.File && c.Line == frame.Line {
			return
		}
	}
	frame.Outcome = s.result.Outcome
	if leaves <= 1 {
		frame.Name = s.crashTest
	}
	s.keep(frame)
}

package runner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fixture(t *testing.T, src string) TestRequest {
	t.Helper()
	dir := t.TempDir()
	for name, data := range map[string]string{"go.mod": "module example.org/demo\ngo 1.25\n", "demo_test.go": "package demo\n" + src} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return TestRequest{Dir: dir, Env: []string{"GOWORK=off"}}
}

func TestRunSelected(t *testing.T) {
	req := fixture(t, `import("testing";"os";"strings")
func TestOne(t *testing.T) {
	t.Run("a.+[x]",func(t *testing.T){
		f,err:=os.OpenFile("runs",os.O_CREATE|os.O_APPEND|os.O_WRONLY,0600)
		if err!=nil {t.Fatal(err)}
		defer f.Close()
		f.WriteString("x")
	})
	t.Run("abx",func(t *testing.T){t.Fatal("broadened")})
}
func TestOneExtra(t *testing.T){t.Fatal("wrong")}
func TestSkip(t *testing.T){t.Skip("skipped")}
func TestCrash(t *testing.T){panic("bad")}
func TestParallel(t *testing.T){
	t.Run("a",func(t *testing.T){t.Parallel(); t.Error("useful");t.Log(strings.Repeat("x",200000))})
	t.Run("b",func(t *testing.T){t.Parallel()})
}
`)
	req.Single = true
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	for _, tc := range []struct {
		name    string
		outcome TestOutcome
	}{
		{"", RunnerFailed}, {"TestOne/a.+[x]", Passed}, {"TestOne/a.+[x]", Passed}, {"TestOne/missing", NoMatch},
		{"TestGone", NoMatch}, {"TestSkip", Skipped}, {"TestCrash", Panicked}, {"TestParallel", Failed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req.Name = tc.name
			var run []string
			result := req.Run(ctx, func(e TestEvent) {
				if e.Action == "run" {
					run = append(run, e.Test)
				}
			})
			if result.Outcome != tc.outcome {
				t.Fatalf("%s %s %s %.400s", result.Outcome, result.Problem, result.Stderr, result.Output)
			}
			if tc.outcome == Passed && (result.Passed != 1 || len(run) != 2 || run[1] != req.Name) {
				t.Fatal(result, run)
			}
			if tc.outcome == Failed {
				if result.Failed != 1 || result.Passed != 1 || !result.Truncated || len(result.Output) > logLimit {
					t.Fatal(result.Failed, result.Passed, result.Truncated)
				}
				for _, c := range result.Cases {
					if c.Outcome == Failed && (c.Name != "TestParallel/a" || !filepath.IsAbs(c.File) || !strings.Contains(c.Detail, "useful")) {
						t.Fatal(c)
					}
				}
			}
		})
	}
	if data, err := os.ReadFile(filepath.Join(req.Dir, "runs")); err != nil || string(data) != "xx" {
		t.Fatal(string(data), err)
	}
}

func TestPackageOutcomes(t *testing.T) {
	for _, tc := range []struct {
		src  string
		want TestOutcome
	}{
		{"", NoTests},
		{"var x=missing", BuildFailed},
		{`import "testing";func TestOK(t *testing.T){}`, Passed},
		{`import "testing";func TestBad(t *testing.T){t.Error("failure")}`, Failed},
	} {
		r := fixture(t, tc.src).Run(t.Context(), nil)
		if r.Outcome != tc.want || tc.want == BuildFailed && (len(r.Cases) != 1 || r.Cases[0].Line != 2 || !strings.Contains(r.Cases[0].Detail, "missing")) {
			t.Fatal(r)
		}
	}
}

func TestCancelTestProcessGroup(t *testing.T) {
	req := fixture(t, `import("testing";"os";"os/exec";"fmt";"time")
func TestWait(t *testing.T){
	child:=exec.Command("sleep","90")
	if err:=child.Start();err!=nil{t.Fatal(err)}
	fmt.Printf("pids %d %d\n",os.Getpid(),child.Process.Pid)
	time.Sleep(90*time.Second)
}`)
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	var parent, child int
	result := req.Run(ctx, func(e TestEvent) {
		if strings.HasPrefix(e.Output, "pids ") {
			_, _ = fmt.Sscanf(e.Output, "pids %d %d", &parent, &child)
			cancel()
		}
	})
	if result.Outcome != Canceled || parent <= 0 || child <= 0 {
		t.Fatal(result)
	}
	for _, pid := range []int{parent, child} {
		deadline := time.Now().Add(3 * time.Second)
		for syscall.Kill(pid, 0) == nil {
			if time.Now().After(deadline) {
				t.Fatalf("process %d survived cancellation", pid)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestRecordedTestStream(t *testing.T) {
	const start = "{\"Action\":\"start\",\"Package\":\"p\"}\n"
	const run = "{\"Action\":\"run\",\"Package\":\"p\",\"Test\":\"TestA\"}\n"
	const pass = "{\"Action\":\"pass\",\"Package\":\"p\"}\n"
	for _, tc := range []struct {
		data string
		want TestOutcome
	}{
		{start + run + pass, RunnerFailed}, {start, RunnerFailed}, {start + "{", RunnerFailed},
		{start + "bad\n", RunnerFailed}, {start + strings.Repeat("x", recordLimit+1), RunnerFailed},
		{start + run + `{"Action":"output","Test":"TestA","Output":"panic: test timed out after 1s\n","Package":"p"}
{"Action":"fail","Package":"p"}
`, TimedOut},
	} {
		s := newTestStream("", nil, func() {})
		for i := 0; i < len(tc.data); i += 13 {
			_, _ = s.Write([]byte(tc.data[i:min(len(tc.data), i+13)]))
		}
		var errlog logTail
		_, _ = errlog.Write([]byte("diagnostic"))
		r := s.finish(t.Context(), nil, &errlog)
		if r.Outcome != tc.want || r.Stderr != "diagnostic" || tc.want == RunnerFailed && r.Problem == "" {
			t.Fatal(r)
		}
	}
}

func TestTestTimeout(t *testing.T) {
	req := fixture(t, `import("testing";"time")
func TestWait(t *testing.T) { time.Sleep(10*time.Second) }`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=200ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut {
		t.Fatal(r)
	}
}

func TestNoTestFiles(t *testing.T) {
	req := fixture(t, "")
	if err := os.Rename(filepath.Join(req.Dir, "demo_test.go"), filepath.Join(req.Dir, "demo.go")); err != nil {
		t.Fatal(err)
	}
	if r := req.Run(t.Context(), nil); r.Outcome != NoTests {
		t.Fatal(r)
	}
}

func TestParallelReports(t *testing.T) {
	s := newTestStream("", nil, func() {})
	send := func(action, name, text string) {
		s.consume(TestEvent{Action: action, Package: "example", Test: name, Output: text})
	}
	send("start", "", "")
	send("run", "TestParent", "")
	send("run", "TestParent/a", "")
	send("pause", "TestParent/a", "")
	send("run", "TestParent/b", "")
	send("cont", "TestParent/a", "")
	send("output", "TestParent/a", "    /tmp/p/helper.g")
	send("pass", "TestParent/b", "")
	send("output", "TestParent/a", "o:38:12: problem\n")
	send("fail", "TestParent/a", "")
	send("fail", "TestParent", "")
	send("fail", "", "")
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Outcome != Failed || r.Passed != 1 || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[1].Line != 38 || r.Cases[1].Column != 12 {
		t.Fatal(r)
	}
}

func TestTestMetadataAndAssertions(t *testing.T) {
	req := fixture(t, `import("testing";"fmt")
func TestAttr(t *testing.T){ t.Attr("key","value") }
func TestParent(t *testing.T){
	t.Log("setup")
	t.Run("child",func(t *testing.T){
		t.Log("before")
		t.Error("assertion")
	})
}
func TestPrefix(t *testing.T){
	fmt.Print("prefix")
	t.Fatal("assertion")
}
func TestPrint(t *testing.T){ fmt.Println("panic: example") }
`)
	req.Single = true
	for _, name := range []string{"TestAttr", "TestParent", "TestPrefix", "TestParent/missing"} {
		req.Name = name
		r := req.Run(t.Context(), nil)
		switch name {
		case "TestAttr":
			if r.Outcome != Passed {
				t.Error(r)
			}
		case "TestParent/missing":
			if r.Outcome != NoMatch || r.Passed != 0 || len(r.Cases) != 0 {
				t.Error(r)
			}
		default:
			if r.Failed != 1 || len(r.Cases) != 1 || !filepath.IsAbs(r.Cases[0].File) || !strings.Contains(r.Cases[0].Detail, "assertion") {
				t.Error(r)
			}
		}
	}
	req = fixture(t, `import("testing";"fmt")
func TestPrint(t *testing.T){ fmt.Println("panic: example") }
func TestFail(t *testing.T){ t.Error("assertion") }`)
	if r := req.Run(t.Context(), nil); r.Outcome != Failed {
		t.Error(r)
	}
}

func TestInterruptedDiagnostic(t *testing.T) {
	s := newTestStream("", nil, func() {})
	for _, e := range []TestEvent{
		{Action: "start"},
		{Action: "run", Test: "TestOne"},
		{Action: "attr", Test: "TestOne"},
		{Action: "artifacts", Test: "TestOne"},
		{Action: "output", Test: "TestOne", OutputType: "error", Output: "    /tmp/p/helper.g"},
		{Action: "output", Test: "TestOne", OutputType: "error-continue", Output: "o:32: bad\n"},
		{Action: "output", Test: "TestOne", Output: strings.Repeat("x", 2*logLimit)},
		{Action: "output", Test: "TestOne", Output: "panic: test timed out after 1s\n"},
		{Action: "fail"},
	} {
		e.Package = "example"
		s.consume(e)
	}
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Line != 32 {
		t.Fatal(r.Problem, r.Outcome, r.Cases)
	}
}

func TestRunnerSubtestPanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){
		t.Log("first")
		panic("failure")
	})
}`)
	for _, trace := range []string{"single", "none"} {
		req.Env = []string{"GOWORK=off", "GOTRACEBACK=" + trace}
		r := req.Run(t.Context(), nil)
		if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 1 || r.Cases[0].Name != "TestParent/child" || trace == "single" && r.Cases[0].Line != 6 {
			t.Error(r)
		}
	}
}

func TestRunnerParallelSlash(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("a",func(t *testing.T){t.Parallel()})
	t.Run("a/b",func(t *testing.T){})
}`)
	r := req.Run(t.Context(), nil)
	if r.Passed != 2 || len(r.Cases) != 2 {
		t.Fatal(r)
	}
}

func TestSplitTestCoordinates(t *testing.T) {
	var c TestCase
	c.locate(TestEvent{OutputType: "error", Output: "  /tmp/helper.go:3"})
	c.locate(TestEvent{OutputType: "error-continue", Output: "2: bad\n"})
	if c.Line != 32 {
		t.Fatal(c)
	}
}

func TestRunnerTimeoutAfterPrint(t *testing.T) {
	req := fixture(t, `import("testing";"time";"fmt")
func TestWait(t *testing.T) {
	fmt.Print("waiting...")
	time.Sleep(10*time.Second)
}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=200ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Name != "TestWait" || r.Cases[0].Line != 5 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerRecoveredStack(t *testing.T) {
	req := fixture(t, `import("testing";"runtime/debug";"fmt")
func TestPrint(t *testing.T){ fmt.Println("panic: example");debug.PrintStack() }
func TestFail(t *testing.T){ t.Error("assertion") }`)
	if r := req.Run(t.Context(), nil); r.Outcome != Failed {
		t.Error(r.Outcome)
	}
}

func TestRunnerParentErrorAndPanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Error("setup")
	t.Run("child",func(t *testing.T){
		t.Log("first")
		panic("failure")
	})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 2 || len(r.Cases) != 2 || r.Cases[0].Line != 7 || r.Cases[1].Line != 4 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerPrintThenError(t *testing.T) {
	req := fixture(t, `import("testing";"runtime/debug";"fmt")
func TestPrint(t *testing.T){
	fmt.Println("panic: example")
	debug.PrintStack()
	t.Error("assertion")
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Failed || len(r.Cases) != 1 || r.Cases[0].Line != 6 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerParentPanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){t.Error("child")})
	panic("teardown")
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 2 || len(r.Cases) != 2 || r.Cases[0].Line != 4 || r.Cases[1].Line != 5 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerRetainsCrash(t *testing.T) {
	s := newTestStream("", nil, func() {})
	for range caseLimit {
		s.keep(TestCase{Outcome: Passed})
	}
	s.keep(TestCase{Outcome: TimedOut, Line: 12})
	s.keep(TestCase{Outcome: Panicked, Line: 14})
	if s.result.Cases[caseLimit-1].Line != 12 || s.result.Cases[caseLimit-2].Line != 14 {
		t.Fatal("lost crash evidence")
	}
}

func TestNestedTimeout(t *testing.T) {
	req := fixture(t, `import("testing";"time")
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){
		time.Sleep(10*time.Second)
	})
}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=200ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Failed != 1 || r.Cases[0].Name != "TestParent/child" || r.Cases[0].Line != 5 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestTeardownAfterFail(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){t.Fail()})
	panic("teardown")
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 2 || len(r.Cases) != 2 || r.Cases[0].Line != 0 || r.Cases[1].Name != "TestParent" || r.Cases[1].Line != 5 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerLogTail(t *testing.T) {
	s := newTestStream("", nil, func() {})
	_, _ = s.log.Write([]byte(strings.Repeat("a", logLimit)))
	_, _ = s.log.Write([]byte("b"))
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Output != strings.Repeat("a", logLimit-1)+"b" || !r.Truncated {
		t.Fatal(len(r.Output))
	}
}

func TestRunnerParentTimeout(t *testing.T) {
	req := fixture(t, `import("testing";"time")
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){})
	time.Sleep(10*time.Second)
}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=200ms", "GOTRACEBACK=none")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || r.Failed != 1 || r.Passed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "TestParent" {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerSurvivedPanic(t *testing.T) {
	req := fixture(t, `import("testing";"runtime/debug";"fmt")
func TestRecovered(t *testing.T){
	fmt.Println("panic: example")
	debug.PrintStack()
	t.Fail()
}
func TestAfter(t *testing.T){}
`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Failed || r.Passed != 1 || r.Failed != 1 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerDeferredTimeout(t *testing.T) {
	for _, tc := range []struct{ src, name string }{
		{`func TestA(t *testing.T){t.Parallel();time.Sleep(10*time.Second)}
func TestB(t *testing.T){t.Parallel();time.Sleep(10*time.Millisecond)}`, "TestA"},
		{`func TestParent(t *testing.T){t.Run("child",func(t *testing.T){t.Parallel()});time.Sleep(10*time.Second)}`, "TestParent"},
	} {
		req := fixture(t, "import(\"testing\";\"time\")\n"+tc.src)
		req.Env = append(req.Env, "GOFLAGS=-timeout=300ms -parallel=2")
		r := req.Run(t.Context(), nil)
		if r.Outcome != TimedOut || r.Failed != 1 || len(r.Cases) == 0 || r.Cases[len(r.Cases)-1].Name != tc.name {
			t.Error(r.Outcome, r.Failed, r.Cases)
		}
	}
}

func TestRunnerCleanupCrash(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Cleanup(func(){panic("cleanup")})
	t.Run("child",func(t *testing.T){t.Fail()})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[0].Name != "TestParent/child" || r.Cases[0].Line != 0 || r.Cases[1].Outcome != Panicked || r.Cases[1].Name != "" || r.Cases[1].Line != 4 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerPanicNoTrace(t *testing.T) {
	req := fixture(t, `import "testing"
func TestAsync(t *testing.T) {
	go func(){panic("worker")}()
	select{}
}`)
	req.Env = append(req.Env, "GOTRACEBACK=none")
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerParallelPanic(t *testing.T) {
	req := fixture(t, `import("testing";"time")
var ready=make(chan struct{})
func TestWaiting(t *testing.T){t.Parallel();close(ready);time.Sleep(5*time.Second)}
func TestCrash(t *testing.T){t.Parallel();<-ready;panic("bad")}
`)
	req.Env = append(req.Env, "GOFLAGS=-parallel=2")
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 1 || r.Cases[0].Name != "TestCrash" {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerNamedCallback(t *testing.T) {
	req := fixture(t, `import "testing"
func child(t *testing.T){ panic("inside") }
func TestParent(t *testing.T){ t.Run("child",child) }`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || len(r.Cases) != 1 || r.Cases[0].Line != 3 || r.Cases[0].Name != "TestParent/child" {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerInitCrash(t *testing.T) {
	req := fixture(t, `func init(){panic("init")}`)
	req.Env = append(req.Env, "GOTRACEBACK=none")
	if r := req.Run(t.Context(), nil); r.Outcome != Panicked {
		t.Error(r)
	}
}

func TestRunnerChildAssertionAndPanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T){
	t.Run("child",func(t *testing.T) {
		t.Error("error")
		panic("panic")
	})
}`)
	r := req.Run(t.Context(), nil)
	if len(r.Cases) != 2 || r.Cases[1].Name != "TestParent/child" || r.Cases[1].Line != 6 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerOverflowOrder(t *testing.T) {
	s := newTestStream("", nil, func() {})
	for range caseLimit {
		s.keep(TestCase{Outcome: Passed})
	}
	send := func(action, name string) { s.consume(TestEvent{Action: action, Package: "p", Test: name}) }
	send("start", "")
	send("run", "TestParent")
	for _, name := range []string{"TestParent/first", "TestParent/last"} {
		send("run", name)
		send("fail", name)
	}
	s.crash, s.crashTest, s.childFrame = Panicked, "TestParent", true
	s.crashFrame = TestCase{File: "file.go", Line: 6}
	send("fail", "TestParent")
	send("fail", "")
	r := s.finish(t.Context(), nil, &logTail{})
	for _, c := range r.Cases {
		if c.Name == "TestParent/last" && c.Line == 6 {
			return
		}
	}
	t.Fatal("lost last child location")
}

func TestRunnerGoTimeout(t *testing.T) {
	for _, line := range []string{"*** Test killed: ran too long (1m0s)\n", "*** Test killed with quit: ran too long (1m0s)\n"} {
		s := newTestStream("", nil, func() {})
		s.consume(TestEvent{Action: "start", Package: "p"})
		s.consume(TestEvent{Action: "output", Package: "p", Output: line})
		s.consume(TestEvent{Action: "fail", Package: "p"})
		if r := s.finish(t.Context(), nil, &logTail{}); r.Outcome != TimedOut {
			t.Error(r)
		}
	}
}

func TestRunnerChildCleanupCrash(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){
		t.Cleanup(func(){panic("cleanup")})
	})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[0].Name != "TestParent/child" || r.Cases[0].Line != 0 || r.Cases[1].Outcome != Panicked || r.Cases[1].Name != "" || r.Cases[1].Line != 5 {
		t.Error(r.Outcome, r.Failed, r.Cases)
	}
}

func TestRunnerPausedStack(t *testing.T) {
	req := fixture(t, `import ("testing";"time")
func TestA(t *testing.T){t.Parallel()}
func TestB(t *testing.T){time.Sleep(10*time.Second)}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=300ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Name != "TestB" || r.Cases[0].Line != 4 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerNamedCleanup(t *testing.T) {
	req := fixture(t, `import "testing"
func cleanup(){panic("teardown")}
func TestParent(t *testing.T){
	t.Cleanup(cleanup)
	t.Run("child",func(t *testing.T){t.Fail()})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || len(r.Cases) != 2 || r.Cases[0].Line != 0 || r.Cases[1].Line != 3 || r.Cases[1].Name == "TestParent/child" {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerNamedChildCleanup(t *testing.T) {
	req := fixture(t, `import "testing"
func cleanup(){panic("teardown")}
func TestParent(t *testing.T){
	t.Run("child",func(t *testing.T){t.Cleanup(cleanup)})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "" || r.Cases[1].Line != 3 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerIntermediatePanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestTop(t *testing.T){
	t.Run("middle",func(t *testing.T){
		t.Run("leaf",func(t *testing.T){t.Fail()})
		panic("middle")
	})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[0].Name != "TestTop/middle/leaf" || r.Cases[0].Line != 0 || r.Cases[1].Name != "" || r.Cases[1].Outcome != Panicked || r.Cases[1].Line != 6 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerNamedIntermediate(t *testing.T) {
	req := fixture(t, `import "testing"
func middle(t *testing.T){
	t.Run("leaf",func(t *testing.T){t.Fail()})
	panic("middle")
}
func TestTop(t *testing.T){t.Run("middle",middle)}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || len(r.Cases) != 2 || r.Cases[0].Line != 0 || r.Cases[1].Name != "" || r.Cases[1].Line != 5 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerBuildText(t *testing.T) {
	t.Setenv("GODEBUG", "gotestjsonbuildtext=1")
	r := fixture(t, "var x=missing").Run(t.Context(), nil)
	if r.Outcome != BuildFailed || len(r.Cases) != 1 || r.Cases[0].Line != 2 {
		t.Error(r)
	}
}

func TestRunnerAmbientFilters(t *testing.T) {
	req := fixture(t, `import "testing"
func TestGood(t *testing.T){}
func TestBad(t *testing.T){ t.Fail() }`)
	req.Env = append(req.Env, "GOFLAGS=-run=^TestGood$ -skip=^TestBad$")
	if r := req.Run(t.Context(), nil); r.Outcome != Failed || r.Failed != 1 || r.Passed != 1 {
		t.Error(r)
	}
	req.Single, req.Name = true, "TestBad"
	if r := req.Run(t.Context(), nil); r.Outcome != Failed || r.Failed != 1 {
		t.Error(r)
	}
}

func TestRunnerBackgroundTimeout(t *testing.T) {
	req := fixture(t, `import("testing";"time";"os")
func TestMain(m *testing.M){
	go func(){time.Sleep(5*time.Second)}()
	os.Exit(m.Run())
}
func TestWait(t *testing.T){time.Sleep(10*time.Second)}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=300ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Line != 7 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerBuildDiagnosticPackage(t *testing.T) {
	s := newTestStream("", nil, func() {})
	for _, e := range []TestEvent{
		{Action: "build-output", ImportPath: "p/helper", Output: "helper/ok.go:2:4: can inline\n"},
		{Action: "build-output", ImportPath: "p", Output: "./demo.go:3:4: undefined: missing\n"},
		{Action: "build-fail", ImportPath: "p"},
		{Action: "start", Package: "p"},
		{Action: "fail", Package: "p", FailedBuild: "p"},
	} {
		s.consume(e)
	}
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Outcome != BuildFailed || len(r.Cases) != 1 || r.Cases[0].File != "./demo.go" {
		t.Fatal(r)
	}
}

func TestRunnerParallelHarness(t *testing.T) {
	req := fixture(t, `import("testing";"time")
func TestWait(t *testing.T){
	t.Parallel()
	time.Sleep(10*time.Second)
}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=300ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Line != 5 || !strings.HasSuffix(r.Cases[0].File, "demo_test.go") {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerReusedClosure(t *testing.T) {
	req := fixture(t, `import "testing"
func TestTop(t *testing.T){
	leaf:=func(t *testing.T){ panic("leaf") }
	t.Run("middle",func(t *testing.T){t.Run("leaf",leaf)})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "" || r.Cases[1].Line != 4 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerSharedCleanup(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T){
	cleanup:=func(){panic("teardown")}
	t.Run("child",func(t *testing.T){t.Cleanup(cleanup)})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "" || r.Cases[1].Line != 4 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerDeferredFailure(t *testing.T) {
	req := fixture(t, `import("testing";"time")
var ready=make(chan struct{})
func TestWait(t *testing.T){t.Parallel();close(ready);time.Sleep(10*time.Second)}
func TestFail(t *testing.T){t.Parallel();<-ready;t.Error("failure")}
`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=300ms -parallel=2")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || r.Failed != 2 || len(r.Cases) != 2 || r.Cases[0].Name != "TestFail" || r.Cases[0].Line != 5 || r.Cases[1].Name != "TestWait" || r.Cases[1].Line != 4 {
		t.Error(r.Outcome, r.Failed, r.Cases)
	}
}

func TestRunnerRecoveredBeforeTimeout(t *testing.T) {
	req := fixture(t, `import ("testing";"time";"fmt";"runtime/debug")
func TestWait(t *testing.T){
	fmt.Println("panic: recovered")
	debug.PrintStack()
	time.Sleep(10*time.Second)
}`)
	req.Env = append(req.Env, "GOFLAGS=-timeout=300ms")
	r := req.Run(t.Context(), nil)
	if r.Outcome != TimedOut || len(r.Cases) != 1 || r.Cases[0].Name != "TestWait" || r.Cases[0].Line != 6 {
		t.Error(r.Outcome, r.Cases)
	}
}

func TestRunnerDeferredWorkerCrash(t *testing.T) {
	req := fixture(t, `import("testing";"time")
var ready=make(chan struct{})
func TestWait(t *testing.T){t.Parallel();close(ready);go func(){time.Sleep(150*time.Millisecond);panic("worker")}();time.Sleep(10*time.Second)}
func TestFail(t *testing.T){t.Parallel();<-ready;t.Error("failure")}
`)
	req.Env = append(req.Env, "GOFLAGS=-parallel=2")
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || len(r.Cases) != 2 || r.Cases[0].Name != "TestFail" || r.Cases[0].Line != 5 || r.Cases[1].Name == "TestFail" || r.Cases[1].Line != 4 {
		t.Error(r.Outcome, r.Failed, r.Cases)
	}
}

func TestRunnerVetAfterCompiler(t *testing.T) {
	s := newTestStream("", nil, func() {})
	for _, line := range []string{"# p\n./p.go:2:4: can inline\n", "# p\n", "./p.go:42:4: bad format\n"} {
		s.consume(TestEvent{Action: "build-output", ImportPath: "p", Output: line})
	}
	s.consume(TestEvent{Action: "build-fail", ImportPath: "p"})
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Outcome != BuildFailed || len(r.Cases) != 1 || r.Cases[0].Line != 42 {
		t.Fatal(r)
	}
}

func TestRunnerNoncanonicalSelection(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T){ t.Run("one two",func(t *testing.T){}) }`)
	req.Name, req.Single = "TestParent/one two", true
	started := false
	r := req.Run(t.Context(), func(TestEvent) { started = true })
	if r.Outcome != RunnerFailed || started {
		t.Error(r)
	}
	req.Name = "TestParent/one_two"
	if r := req.Run(t.Context(), nil); r.Outcome != Passed {
		t.Error(r)
	}
}

func TestRunnerSelectedParentSkip(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T){
	t.Run("child",func(t *testing.T){})
	t.Skip("no fixture")
}`)
	req.Name, req.Single = "TestParent", true
	r := req.Run(t.Context(), nil)
	if r.Outcome != Skipped || r.Skipped != 1 || r.Passed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "TestParent" {
		t.Error(r)
	}
}

func TestRunnerExampleWithPanicText(t *testing.T) {
	req := fixture(t, `import "fmt"
func Example() {
	fmt.Println("actual")
	// Output: panic: expected
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Failed || r.Failed != 1 {
		t.Error(r)
	}
}

func TestRunnerConcurrentSlashSiblings(t *testing.T) {
	s := newTestStream("", nil, func() {})
	s.consume(TestEvent{Action: "start", Package: "p"})
	for _, pair := range [][2]string{{"run", "TestP"}, {"run", "TestP/a"}, {"run", "TestP/a/b"}, {"pass", "TestP/a"}, {"fail", "TestP/a/b"}, {"fail", "TestP"}} {

		s.consume(TestEvent{Action: pair[0], Test: pair[1], Package: "p"})
	}
	s.consume(TestEvent{Action: "fail", Package: "p"})
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Passed != 1 || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[0].Name != "TestP/a" || r.Cases[1].Name != "TestP/a/b" {
		t.Fatal(r)
	}
}

func TestRunnerSlashFailureFirst(t *testing.T) {
	s := newTestStream("", nil, func() {})
	s.consume(TestEvent{Action: "start", Package: "p"})
	for _, pair := range [][2]string{{"run", "TestP"}, {"run", "TestP/a"}, {"run", "TestP/a/b"}, {"fail", "TestP/a/b"}, {"pass", "TestP/a"}, {"fail", "TestP"}} {
		s.consume(TestEvent{Action: pair[0], Test: pair[1], Package: "p"})
	}
	s.consume(TestEvent{Action: "fail", Package: "p"})
	r := s.finish(t.Context(), nil, &logTail{})
	if r.Passed != 1 || r.Failed != 1 || len(r.Cases) != 2 || r.Cases[1].Name != "TestP/a" || r.Cases[0].Name != "TestP/a/b" {
		t.Fatal(r)
	}
	if r.SelectionProblem("TestP/a/b") == "" {
		t.Fatal("accepted unrelated prefix")
	}
}

func TestRunnerLaunchFailure(t *testing.T) {
	req := fixture(t, `import "testing";func TestReady(t *testing.T){}`)
	for _, launcher := range []string{"nonexistent-test-launcher", "/nonexistent-test-launcher"} {
		req.Env = []string{"GOWORK=off", "GOFLAGS=-exec=" + launcher}
		r := req.Run(t.Context(), nil)
		if r.Outcome != RunnerFailed || !strings.Contains(r.Problem, launcher) {
			t.Fatal(r)
		}
	}
}

func TestRunnerMultilinePanic(t *testing.T) {
	req := fixture(t, `import "testing"
func TestParent(t *testing.T) {
	t.Run("child",func(t *testing.T){t.Error("child")})
	panic("teardown\nfailed")
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.Failed != 2 || len(r.Cases) != 2 || r.Cases[1].Name != "TestParent" || r.Cases[1].Line != 5 {
		t.Error(r.Failed, r.Cases)
	}
}

func TestRunnerKeepsSourcePaths(t *testing.T) {
	req := fixture(t, `import "testing"
func TestFailure(t *testing.T) {t.Error("failure")}`)
	req.Env = append(req.Env, "GOFLAGS=-trimpath")
	r := req.Run(t.Context(), nil)
	if r.Failed != 1 || len(r.Cases) != 1 || !filepath.IsAbs(r.Cases[0].File) {
		t.Fatal(r)
	}
}

func TestRerunLeafAfterSlashSiblingAdded(t *testing.T) {
	req := fixture(t, `import "testing"
func TestP(t *testing.T) {
	t.Run("a",func(t *testing.T){})
	t.Run("a/b",func(t *testing.T){t.Fatal("unrelated")})
}`)
	req.Single, req.Name = true, "TestP/a"
	if r := req.Run(t.Context(), nil); r.Outcome != Passed || r.Passed != 1 {
		t.Fatal(r)
	}
}

func TestRerunAfterParentSetupFailure(t *testing.T) {
	for _, action := range []string{"fail", "skip"} {
		s := newTestStream("TestP/group/leaf", nil, func() {})
		send := func(action, name string) { s.consume(TestEvent{Action: action, Package: "p", Test: name}) }
		send("start", "")
		send("run", "TestP")
		send("run", "TestP/group")
		send(action, "TestP/group")
		outcome := "pass"
		if action == "fail" {
			outcome = "fail"
		}
		send(outcome, "TestP")
		send(outcome, "")
		r := s.finish(t.Context(), nil, &logTail{})
		if reason := r.RerunProblem("TestP/group/leaf"); reason != "" {
			t.Errorf("%s: %s", action, reason)
		}
	}
}

func TestNewSlashPrefix(t *testing.T) {
	req := fixture(t, `import "testing"
func TestP(t *testing.T) {
	t.Run("a/b",func(t *testing.T){})
	t.Run("a",func(t *testing.T){})
}`)
	req.Single, req.Name = true, "TestP/a/b"
	if r := req.Run(t.Context(), nil); r.Outcome == Passed || !strings.Contains(r.Problem, "ambiguous") {
		t.Fatal(r)
	}
}

func TestPanicBeforePrefix(t *testing.T) {
	req := fixture(t, `import "testing"
func TestP(t *testing.T) {
	t.Run("a/b",func(t *testing.T){panic("failure")})
	t.Run("a",func(t *testing.T){})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Panicked || r.SelectionProblem("TestP/a/b") == "" || r.RerunProblem("TestP/a/b") != "" {
		t.Fatal(r)
	}
}

func TestExitBeforePrefix(t *testing.T) {
	req := fixture(t, `import ("testing"; "os")
func TestP(t *testing.T) {
	t.Run("a/b",func(t *testing.T){})
	t.Run("quit",func(t *testing.T){os.Exit(1)})
	t.Run("a",func(t *testing.T){})
}`)
	r := req.Run(t.Context(), nil)
	if r.Outcome != Failed || r.SelectionProblem("TestP/a/b") == "" || r.RerunProblem("TestP/a/b") != "" {
		t.Fatal(r)
	}
}

func TestLeafBecomesParent(t *testing.T) {
	req := fixture(t, `import "testing"
func TestP(t *testing.T) {
 t.Run("a",func(t *testing.T){t.Run("child",func(t *testing.T){t.Fatal("unseen")})})
}`)
	req.Single, req.Name = true, "TestP/a"
	r := req.Run(t.Context(), nil)
	if r.Outcome != NoMatch || r.Passed != 0 || len(r.Cases) != 0 {
		t.Fatal(r)
	}
}

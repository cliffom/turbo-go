package debug

import (
	"strings"
	"testing"
	"time"

	"github.com/google/go-dap"
)

func TestReadOnlyExpression(t *testing.T) {
	for _, s := range []string{"x", `urls["https://example.org"]`, "patterns[`/*`]", "s.Field", "items[i+1]", "(*p).Name", "n * 2 + 1", "値 != 0", "m[\"a\"]", "a && !b"} {
		if err := ValidateExpression(s); err != nil {
			t.Error(s, err)
		}
	}
	for _, s := range []string{"", "_", "x++", "x=1", "f()", "a[b()]", "<-ch", "a[<-ch]", "call f()", "dlv config", "dlv + 1", " call\t+ 1", "dlv\n+1", "a/*x*/", "x//x", "x;f()", "x << 999999", "s[0:1]", strings.Repeat("x", MaxExpressionBytes+1)} {
		if ValidateExpression(s) == nil {
			t.Error(s)
		}
	}
}

func TestEvaluationProtocol(t *testing.T) {
	requests := make(chan Inspection, 1)
	results := make(chan Stop, 2)
	a := scripted(t, Session{Inspect: requests, Inspected: func(p Stop) { results <- p }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}, {Id: 2}}})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	q := Inspection{Pause: p.Pause, Revision: 1, Frame: 2, Expressions: []string{"dlv + 1", "x=9", "call f()", "<-c", "x", "missing", "n"}}
	requests <- q
	a.reply(a.read(scopesRequest), args{})
	read := func(name string) *dap.EvaluateRequest {
		req := a.read(evaluateRequest).(*dap.EvaluateRequest)
		if req.Arguments.Expression != name || req.Arguments.FrameId != 2 || req.Arguments.Context != "watch" {
			t.Fatal(req)
		}
		return req
	}
	x := read("x")
	select {
	case r := <-results:
		if !r.Evaluating || r.Selected != 2 || r.Scope.Frame != 2 {
			t.Fatal(r)
		}
	default:
		t.Fatal("missing caller before evaluation")
	}
	a.reply(x, args{"result": "7"})
	bad := read("missing")
	a.reply(x, args{"result": "stale"})
	a.send(args{"type": "response", "command": evaluateRequest, "request_seq": bad.Seq, "success": false, "message": "out of scope"})
	a.reply(read("n"), args{"result": strings.Repeat("n", maxDisplayBytes+2)})
	select {
	case r := <-results:
		if len(r.Results) != 7 || r.Results[4].Text != "7" || r.Results[5].Text != "out of scope" || !strings.HasSuffix(r.Results[6].Text, "(truncated)") {
			t.Fatal(r.Results)
		}
	case <-time.After(time.Second):
		t.Fatal("missing values")
	}
	q.Revision++
	q.Expressions = []string{"x", "pending"}
	requests <- q
	late := read("pending")
	select {
	case partial := <-results:
		if !partial.Evaluating || partial.Selected != 2 {
			t.Fatal(partial)
		}
	default:
		t.Fatal("cached caller missing before watch")
	}
	a.commands <- StepOver
	a.read(string(StepOver))
	a.stop(1)
	trace := a.read(stackRequest)
	a.reply(late, args{"result": "stale"})
	a.reply(trace, args{})
	if next := a.pause(); len(next.Results) != 0 || len(results) != 0 {
		t.Fatal(next)
	}
}

func TestEvaluationTimeout(t *testing.T) {
	q := make(chan Inspection, 1)
	results := make(chan Stop, 1)
	a := scripted(t, Session{Inspect: q, Inspected: func(p Stop) { results <- p }})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}}})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	q <- Inspection{Pause: p.Pause, Frame: 1, Revision: 1, Expressions: []string{"slow", "n"}}
	slow := a.read(evaluateRequest)
	select {
	case r := <-results:
		if !r.Evaluating || r.Selected != 1 {
			t.Fatal(r)
		}
	default:
		t.Fatal("cached execution frame missing before watch")
	}
	next := a.read(evaluateRequest)
	a.reply(slow, args{"result": "late"})
	a.reply(next, args{"result": "7"})
	select {
	case r := <-results:
		if len(r.Results) != 2 || !strings.Contains(r.Results[0].Text, "timed out") || r.Results[1].Text != "7" {
			t.Fatal(r)
		}
	case <-time.After(time.Second):
		t.Fatal("later expression blocked")
	}
}

func TestNewCallerSupersedesPendingWatches(t *testing.T) {
	q := make(chan Inspection, 1)
	a := scripted(t, Session{Inspect: q, Inspected: func(Stop) {}})
	a.stop(1)
	a.reply(a.read(stackRequest), args{"stackFrames": []dap.StackFrame{{Id: 1}, {Id: 2}}})
	a.reply(a.read(scopesRequest), args{})
	p := a.pause()
	q <- Inspection{Pause: p.Pause, Frame: 1, Revision: 1, Expressions: []string{"x", "y"}}
	x := a.read(evaluateRequest)
	q <- Inspection{Pause: p.Pause, Frame: 2, Revision: 2}
	a.reply(x, args{"result": "1"})
	a.read(scopesRequest)
}

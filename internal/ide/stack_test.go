package ide

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
)

func nestedPause(t *testing.T, w, h int) (*app, *job) {
	t.Helper()
	isolateState(t)
	a := setupWithProgram(t, w, h)
	if a.disabled(cmdStack) == "" {
		t.Fatal("enabled before pause")
	}
	d := a.current()
	d.path = "main.go"
	j := simulatedJob(t, a)
	j.inspect = make(chan debug.Inspection, 1)
	frames := []debug.Frame{{ID: 1, Function: "main.add", Location: debug.Location{Path: d.path, Line: 7}}, {ID: 2, Function: "main.main", Location: debug.Location{Path: d.path, Line: 5}}, {ID: 3, Function: "missing"}}
	p := &debug.Stop{Path: d.path, Line: 7, Frames: frames, Selected: 1, Execution: frames[0].Location, Thread: 1, Pause: debug.PauseID{Session: 1, Number: 1}, Locals: []string{"n = 42"}}
	a.update(update{Event: runner.Event{Paused: p}})
	return a, j
}

func TestCallerSelection(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a, j := nestedPause(t, size[0], size[1])
			a.source.Move(3, 1)
			before := a.bookmark()
			press(a, tcell.KeyCtrlP, "dc", tcell.KeyPgDn, tcell.KeyHome, tcell.KeyDown)
			if a.prompt != promptStack || !strings.Contains(screenText(a), "main.main") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEnter)
			if !a.inspectingCaller() || a.paused.Line != 5 || len(j.commands) != 0 || strings.Contains(screenText(a), "n = 42") {
				t.Fatal(screenText(a))
			}
			response := *a.paused
			response.Locals = []string{"n = 7"}
			a.update(update{Event: runner.Event{Inspected: &response}})
			if got := screenText(a); !strings.Contains(got, "n = 7") || !strings.Contains(got, "◆") {
				t.Fatal(got)
			}
			press(a, tcell.KeyCtrlP, "dc", tcell.KeyEnd, tcell.KeyEnter)
			if a.source != nil || a.paused.Selected != 3 {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			a.update(update{Event: runner.Event{Inspected: &response}})
			if a.bookmark() != before || a.inspectingCaller() || len(j.inspect) != 1 || (<-j.inspect).Frame != 1 || strings.Contains(screenText(a), "n = 7") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "dc", tcell.KeyDown, tcell.KeyEnter, "o")
			if a.paused != nil || j.execution.doc != nil || len(j.commands) != 1 || <-j.commands != debug.StepOver {
				t.Fatal(screenText(a))
			}
		})
	}
}

func TestStackMouse(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	clickModalText(t, a, "Debug")
	clickModalText(t, a, "Call Stack")
	clickModalText(t, a, "main.main")
	clickModalText(t, a, "Inspect")
	if !a.inspectingCaller() || len(j.commands) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyCtrlC)
	if j.execution.doc != nil || !j.stopping || a.prompt != "" || a.paused != nil {
		t.Fatal(screenText(a))
	}
}

func TestStepOutFromCaller(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyDown, tcell.KeyEnter, tcell.KeyCtrlP, "du", "io")
	if a.paused != nil || a.disabled(cmdStepOut) == "" || len(j.commands) != 1 || <-j.commands != debug.StepOut {
		t.Fatal(screenText(a))
	}
}

func TestStackPageSelectionDuringWatchRefresh(t *testing.T) {
	a, _ := nestedPause(t, 80, 25)
	a.paused.More = true
	a.watches = []string{"n"}
	a.requestInspection(false)
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyEnd)
	r := *a.paused
	a.update(update{Event: runner.Event{Inspected: &r}})
	if a.localIndex != len(r.Frames) {
		t.Fatal(screenText(a))
	}
}

func TestStackPageGesture(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	a.paused.More = true
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyEnd, tcell.KeyEnter)
	if !j.loading {
		t.Fatal(screenText(a))
	}
	x, y := modalPosition(t, a, "Inspect")
	mouse(a, x, y, tcell.Button1)
	r := *a.paused
	r.More = false
	r.Frames = append(r.Frames, debug.Frame{ID: 4, Function: "main.new"})
	a.update(update{Event: runner.Event{Inspected: &r}})
	_ = screenText(a)
	mouse(a, x, y, tcell.ButtonNone)
	if a.prompt != promptStack || a.inspectingCaller() {
		t.Fatal(screenText(a))
	}
}

func TestUnresolvedPauseControls(t *testing.T) {
	a, _ := nestedPause(t, 80, 25)
	a.paused = &debug.Stop{MissingThread: true}
	_, help := a.helpContent()
	for _, s := range []string{help, footerText(a)} {
		if strings.Contains(s, "Step") || !strings.Contains(s, "Continue") || !strings.Contains(s, "Stop") {
			t.Fatal(s)
		}
	}
}

func TestMoreDuringWatchRefresh(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	a.paused.More = true
	a.watches = []string{"n"}
	a.requestInspection(false)
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyEnd, tcell.KeyEnter)
	if len(j.inspect) != 1 || !(<-j.inspect).More {
		t.Fatal(screenText(a))
	}
}

func TestStackLongFilename(t *testing.T) {
	a, _ := nestedPause(t, 40, 14)
	a.paused.Frames[0].Path = strings.Repeat("長", 40) + ".go"
	press(a, tcell.KeyCtrlP, "dc")
	if !strings.Contains(screenText(a), ":7") || !strings.Contains(screenText(a), "main.") {
		t.Fatal(screenText(a))
	}
}

func TestCompactInspectionReasons(t *testing.T) {
	a, _ := nestedPause(t, 40, 14)
	press(a, tcell.KeyCtrlP, "d")
	check := func(id commandID, want string) {
		t.Helper()
		for i, c := range a.activeMenu().commands {
			if c.id == id {
				a.item = i
				if !strings.Contains(footerText(a), want) {
					t.Error(id, footerText(a))
				}
				return
			}
		}
		t.Fatal(id)
	}
	a.source = nil
	check(cmdWatch, "No frame source")
	a.navigation = make(chan navigation)
	check(cmdWatch, "Loading source")
	a.navigation = nil
	a.paused.MissingThread = true
	check(cmdStepOut, "Continue or Stop")
	a.paused = nil
	check(cmdEvaluate, "Pause to inspect")
}

func TestStackClickDuringWatchRefresh(t *testing.T) {
	a, _ := nestedPause(t, 80, 25)
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyDown)
	x, y := modalPosition(t, a, "Inspect")
	mouse(a, x, y, tcell.Button1)
	r := *a.paused
	a.update(update{Event: runner.Event{Inspected: &r}})
	_ = screenText(a)
	mouse(a, x, y, tcell.ButtonNone)
	if !a.inspectingCaller() {
		t.Fatal(screenText(a))
	}
}

func TestRetireCallerWhileInspecting(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyDown, tcell.KeyEnter, tcell.KeyCtrlP, "dl")
	if a.prompt != promptLocals {
		t.Fatal(screenText(a))
	}
	a.update(update{Event: runner.Event{Retired: a.paused.Pause}})
	if a.paused != nil || a.source != nil || j.execution.doc != nil || a.prompt != "" || j.commands != nil {
		t.Fatal(screenText(a))
	}
}

func TestSupersededTerminalSnapshot(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	p := newProgramScreen(80, 25, func(err error) { t.Error(err) })
	defer p.close()
	j.program = p
	next := a.paused.Pause
	next.Number++
	p.freeze(next)
	before := p.screen.Snapshot()
	press(a, "o")
	if p.screen.Snapshot() != before {
		t.Fatal("stale step released a different pause's screen")
	}
}

func TestSnapshotIgnoresCallerInspection(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	before := j.positions[0]
	press(a, tcell.KeyCtrlP, "dc", tcell.KeyDown, tcell.KeyEnter)
	if !a.inspectingCaller() || a.source.Row() == before.row {
		t.Fatal(screenText(a))
	}
	if got := a.snapshot().Windows[0]; got.Row != before.row || got.Col != before.col || got.Top != before.top || got.Left != before.left {
		t.Fatal(got, before)
	}
}

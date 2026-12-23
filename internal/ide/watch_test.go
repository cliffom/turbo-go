package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestWatchLifetime(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	a.source.Move(6, 2)
	before := a.bookmark()
	press(a, tcell.KeyCtrlP, "dw")
	if string(a.input) != "answer" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.bookmark() != before || len(j.inspect) > 0 {
		t.Fatal("cancel changed the pause")
	}
	press(a, tcell.KeyCtrlP, "dw", tcell.KeyCtrlU, "call f()", tcell.KeyEnter)
	if a.prompt != promptWatch || len(j.inspect) != 0 || len(a.watches) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "n", tcell.KeyEnter)
	if len(a.watches) != 1 || len(j.inspect) != 1 {
		t.Fatal(screenText(a))
	}
	result := *a.paused
	result.Results = []debug.Value{{Name: "n", Text: "42"}}
	a.update(update{Event: runner.Event{Inspected: &result}})
	press(a, tcell.KeyCtrlP, "de", tcell.KeyCtrlU, "n + 1", tcell.KeyEnter)
	if a.prompt != promptResult || len(j.inspect) != 1 || len((<-j.inspect).Expressions) != 2 {
		t.Fatal(screenText(a))
	}
	one := *a.paused
	one.Results = []debug.Value{{Name: "n", Text: "42"}, {Name: "n + 1", Text: "43"}}
	a.update(update{Event: runner.Event{Inspected: &one}})
	if !strings.Contains(screenText(a), "n + 1 = 43") || len(a.watches) != 1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "dc", tcell.KeyDown, tcell.KeyEnter)
	a.update(update{Event: runner.Event{Inspected: &one}})
	if strings.Contains(screenText(a), "n = 42") || len(a.paused.Results) > 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlC)
	if a.paused != nil || len(a.watches) != 1 {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true})
	j = simulatedJob(t, a)
	j.inspect = make(chan debug.Inspection, 1)
	next := result
	next.Results = nil
	next.Pause.Session++
	next.Revision = 0
	a.update(update{Event: runner.Event{Paused: &next}})
	a.update(update{Event: runner.Event{Inspected: &result}})
	if len(j.inspect) != 1 || len(a.paused.Results) > 0 {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true})
	a.reset()
	if len(a.watches) != 1 {
		t.Fatal("closing windows lost watches")
	}
	a.switching = true
	if err := a.applyStartup(startup{}); err != nil {
		t.Fatal(err)
	}
	if len(a.watches) != 0 {
		t.Fatal("watches crossed workspaces")
	}
}

func TestWatchControls(t *testing.T) {
	a, _ := nestedPause(t, 132, 43)
	clickHint(t, a, "Add Watch")
	if a.prompt != promptWatch {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "n", tcell.KeyEnter, tcell.KeyCtrlP, "dl", tcell.KeyTab, tcell.KeyTab, tcell.KeyEnter)
	if a.prompt != promptWatches {
		t.Fatal(screenText(a))
	}
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if !strings.Contains(screenText(a), "Remove") {
			t.Fatal(screenText(a))
		}
	}
	clickModalText(t, a, "« Edit")
	if title, body := a.helpContent(); title != "Edit Watch" || !strings.Contains(body, "replace") {
		t.Fatal(title, body)
	}
	press(a, tcell.KeyCtrlU, "m", tcell.KeyEnter)
	if a.prompt != promptWatches || a.watches[0] != "m" {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "Remove")
	if len(a.watches) != 0 || !strings.Contains(screenText(a), "no watches") {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "Locals")
	if a.prompt != promptLocals {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	for w := 80; w <= 132; w++ {
		a.screen.(tcell.SimulationScreen).SetSize(w, 25)
		line := footerText(a)
		if !strings.Contains(line, "O Step Over") || !strings.Contains(line, "Ctrl+C Stop") {
			t.Fatal(w, line)
		}
		for _, h := range a.mouse.nextFooter {
			if h.binding.id == cmdWatch && !strings.Contains(line, "Add Watch") {
				t.Fatal(w, line)
			}
		}
	}
}

func TestWatchPaste(t *testing.T) {
	a, j := nestedPause(t, 80, 25)
	press(a, tcell.KeyCtrlP, "dw", tcell.KeyCtrlU, "n")
	for _, key := range []tcell.Key{tcell.KeyEnter, tcell.KeyTab} {
		a.inputEvent(tcell.NewEventPaste(true))
		press(a, "x", key, "y")
		a.inputEvent(tcell.NewEventPaste(false))
		press(a, tcell.KeyEnter)
		if a.prompt != promptWatch || string(a.input) != "n" || a.problem == "" || len(j.inspect) != 0 {
			t.Fatal(screenText(a))
		}
	}
}

func TestExpressionPasteDuringSourceLoad(t *testing.T) {
	for _, prompt := range []promptID{promptEvaluate, promptWatch} {
		a, _ := nestedPause(t, 80, 25)
		a.source = nil
		a.watches = []string{"n"}
		if prompt == promptWatch {
			a.expressionDialog(promptWatch, 0)
		} else {
			press(a, tcell.KeyCtrlP, "de")
		}
		press(a, tcell.KeyCtrlU)
		a.inputEvent(tcell.NewEventPaste(true))
		a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
		a.navigate(location{path: a.current().path, line: 5, byteCol: 1})
		a.validateInput()
		a.inputEvent(tcell.NewEventPaste(false))
		if a.source == nil || a.prompt != prompt || string(a.input) != "x" {
			t.Error(prompt, screenText(a))
		}
	}
}

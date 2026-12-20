package ide

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestPausedLocals(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	if a.disabled("locals") == "" {
		t.Fatal("Locals enabled before pause")
	}
	j := simulatedJob(t, a)
	d := a.current()
	d.path = "main.go"
	values := make([]string, 36)
	for i := range values {
		values[i] = fmt.Sprintf("item%d = %d", i, i)
	}
	values[35] = "last = " + strings.Repeat("東京e\u0301", 35) + "end"
	a.paused = &debug.Stop{Path: d.path, Line: 1, Locals: values}
	a.source = d
	press(a, tcell.KeyDown)
	before := screenText(a)
	if !strings.Contains(before, "1–4 of 36") || strings.Contains(before, "item4 = ") {
		t.Fatal(before)
	}
	press(a, tcell.KeyCtrlP, "dl")
	if a.prompt != "locals" || !strings.Contains(screenText(a), "1 / 36") {
		t.Fatal(screenText(a))
	}
	x, y := modalPosition(t, a, "item1 = 1")
	mouse(a, x, y, tcell.WheelDown)
	if !strings.Contains(screenText(a), "2 / 36") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyHome, tcell.KeyPgDn)
	if !strings.Contains(screenText(a), "› item10 = 10") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyHome, tcell.KeyEnd)
	for _, size := range [][2]int{{132, 43}, {40, 14}, {80, 25}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if !strings.Contains(screenText(a), "36 / 36") || !strings.Contains(screenText(a), "last = ") {
			t.Fatal(screenText(a))
		}
		for range 25 {
			press(a, tcell.KeyRight)
		}
		if !strings.Contains(screenText(a), "end") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlP, "?")
		if a.topic == nil || !strings.Contains(screenText(a), "Read the values") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if !strings.Contains(screenText(a), "36 / 36") || !strings.Contains(screenText(a), "end") {
			t.Fatal(screenText(a))
		}
		for range 25 {
			press(a, tcell.KeyLeft)
		}
	}
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "biho", tcell.KeyEnter)
	a.inputEvent(tcell.NewEventPaste(false))
	for range 2 {
		press(a, tcell.KeyTab)
		if got := screenText(a); strings.Contains(got, "←→ Scroll") || strings.Contains(got, "↑↓ Select") {
			t.Fatal(got)
		}
	}
	press(a, tcell.KeyBacktab, tcell.KeyBacktab)
	if got := screenText(a); !strings.Contains(got, "←→ Scroll") {
		t.Fatal(got)
	}
	press(a, "io", tcell.KeyCtrlR)
	if a.prompt != "locals" || len(j.commands) != 0 || len(j.input) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if screenText(a) != before {
		t.Fatal(screenText(a))
	}
	press(a, "o")
	if len(j.commands) != 1 || <-j.commands != debug.StepOver || a.disabled("locals") == "" {
		t.Fatal(screenText(a))
	}
}

func TestLocalsLifetime(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	j := simulatedJob(t, a)
	pause := func(values ...string) { a.update(update{Event: runner.Event{Paused: &debug.Stop{Locals: values}}}) }
	pause()
	press(a, tcell.KeyCtrlP, "dl", tcell.KeyRight, tcell.KeyEnd)
	if !strings.Contains(screenText(a), "0 / 0") || !strings.Contains(screenText(a), "no local variables") {
		t.Fatal(screenText(a))
	}
	a.source = a.current() // Frame source arrives while inspecting its variables.
	a.draw()
	if a.prompt != "locals" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?")
	queued := tcell.NewEventKey(tcell.KeyRune, 'i', 0)
	pause("x = 7")
	a.key(queued)
	if a.prompt != "" || a.topic != nil || len(j.commands) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "dl", tcell.KeyCtrlP, "??")
	clickHint(t, a, "Ctrl+C Stop")
	if !j.stopping || a.paused != nil || a.prompt != "" || a.topic != nil || strings.Contains(screenText(a), "x = 7") {
		t.Fatal(screenText(a))
	}
}

func TestLocalsMouse(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	simulatedJob(t, a)
	a.paused = &debug.Stop{Locals: []string{"a = 1", "b = 2", "c = 3", "d = 4", "e = 5", "f = 6"}}
	clickModalText(t, a, "Debug")
	clickModalText(t, a, "Locals")
	clickModalText(t, a, "f = 6")
	if !strings.Contains(screenText(a), "6 / 6") {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true})
	if a.prompt != "" || strings.Contains(screenText(a), "f = 6") {
		t.Fatal(screenText(a))
	}
}

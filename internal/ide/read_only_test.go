package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestMissingSourceCommands(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	origin := a.bookmark()
	a.lastFind = search{query: "main", all: true}
	simulatedJob(t, a)
	a.paused = &debug.Stop{Path: "missing.go", Line: 7}
	for _, id := range []string{"find", "findNext", "findPrevious", "goToLine", "matchBracket"} {
		c := commandByID(id)
		reason := a.disabled(id)
		if !strings.Contains(reason, "No source") {
			t.Errorf("%s: %q", id, reason)
		}
		for _, seq := range sequences {
			if seq.id == id {
				if _, why := a.resolveSequence(seq); why != reason {
					t.Errorf("%s: %q vs %q", id, why, reason)
				}
				press(a, seq.first, seq.second)
				if a.prefix.notice != reason || a.prefix.repeat != single {
					t.Errorf("%s: %q", seq.name(), a.prefix.notice)
				}
			}
		}
		if c.key != 0 {
			press(a, c.key)
			if a.status != reason {
				t.Errorf("%s: %q", id, a.status)
			}
		}
		press(a, tcell.KeyCtrlP, "s", string(c.mnemonic), "?")
		if _, help := a.helpTopic(); a.menu < 0 || !strings.Contains(help, reason) {
			t.Fatal(id, help)
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlP)
		if a.prompt != "" || a.bookmark() != origin {
			t.Fatal("navigated launch document")
		}
	}
	press(a, tcell.KeyCtrlQ, "u", tcell.KeyEsc, "i")
	if a.paused != nil || <-a.job.commands != debug.StepInto {
		t.Fatal(screenText(a))
	}
}

func TestNavigationDialogOwner(t *testing.T) {
	isolateState(t)
	for _, key := range []tcell.Key{tcell.KeyCtrlF, tcell.KeyCtrlJ} {
		a := setup(t, 80, 25)
		first := a.current()
		press(a, key, "2")
		other := newDocument("other.go", "one\n2")
		a.add(other)
		press(a, tcell.KeyEnter)
		if a.prompt != "" || other.Row() != 0 || other.dirty() || first.Row() != 0 {
			t.Fatal("stale submission", screenText(a))
		}
	}
}

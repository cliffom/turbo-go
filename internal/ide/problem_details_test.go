package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestProblemDetails(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	d.Insert(strings.Repeat("// unsaved\n", 30))
	text := d.Text()
	line := d.Row()
	msg := "deprecated " + strings.Repeat("日本語 ", 100) + "\n\tlast word"
	d.problems = []lsp.Diagnostic{{Range: lsp.Range{Start: lsp.Position{Line: line}}, Message: msg}}
	before := screenText(a)
	position := a.bookmark()
	if !strings.Contains(before, "! ") || !strings.Contains(before, "deprecated ") || !strings.Contains(before, "…") || !strings.Contains(before, "Ctrl+U Details") || !strings.Contains(before, "Ctrl+B Build") {
		t.Fatal(before)
	}
	press(a, tcell.KeyCtrlU)
	if screen := screenText(a); !strings.Contains(screen, " Problem Details ") || !strings.Contains(screen, "↑↓ Scroll") || strings.Contains(screen, "last word") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyDown)
	if a.lang.popup.scroll != 1 {
		t.Fatal("arrow did not scroll")
	}
	for range 5 {
		press(a, tcell.KeyPgDn)
	}
	if screen := screenText(a); !strings.Contains(screen, "    last word") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyEsc)
	if after := screenText(a); after != before || a.bookmark() != position || d.Text() != text || !d.dirty() {
		t.Fatal(after)
	}
	clickHint(t, a, "Ctrl+U Details")
	if !a.lang.popup.visible() {
		t.Fatal("footer did not open popup")
	}
	sim := a.screen.(tcell.SimulationScreen)
	sim.SetSize(35, 12)
	if screen := screenText(a); !strings.Contains(screen, "Resize to") {
		t.Fatal(screen)
	}
	sim.SetSize(80, 25)
	if screen := screenText(a); !strings.Contains(screen, " Problem Details ") || a.bookmark() != position {
		t.Fatal(screen)
	}
	press(a, tcell.KeyEsc, tcell.KeyUp, tcell.KeyCtrlU)
	if a.lang.popup.visible() || !strings.Contains(screenText(a), "No problems on this line") {
		t.Fatal(screenText(a))
	}
}

func TestProblemDetailsJump(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	d := a.current()
	a.lang.snapshotFile(d)
	d.problems = []lsp.Diagnostic{{Message: "first message"}, {Message: "second message\nnext line"}}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP, tcell.KeyDown, tcell.KeyEnter)
	if screen := screenText(a); !strings.Contains(screen, "second message…") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
	typeText(a, "d")
	screen := screenText(a)
	if !strings.Contains(screen, " Problem Details ") || !strings.Contains(screen, "next line") {
		t.Fatal(screen)
	}
	if first, second := strings.Index(screen, "first message"), strings.Index(screen, "second message"); second < 0 || first < second {
		t.Fatal(screen)
	}
	a.languageEvent(lsp.Event{Version: d.snapshot.Version})
	if a.lang.popup.visible() || strings.Contains(screenText(a), "second message") {
		t.Fatal("obsolete problem still visible")
	}
}

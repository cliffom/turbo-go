package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestProblemsLayout(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	d.problems = []lsp.Diagnostic{
		{Severity: 2, Message: "rand.Seed is deprecated\nUse a local random generator."},
		{Severity: 1, Message: "undefined: missing"},
	}
	press(a, tcell.KeyCtrlK)
	for _, palette := range []palette{classicPalette(), limitedPalette()} {
		a.palette = palette
		screen := screenText(a)
		for _, want := range []string{"Level", "Location", "Message", "›Warning", "Use a local random generator.", "Error", "undefined: missing", "1 / 2"} {
			if !strings.Contains(screen, want) {
				t.Fatalf("missing %q\n%s", want, screen)
			}
		}
	}
	press(a, tcell.KeyDown)
	if screen := screenText(a); !strings.Contains(screen, "›Error") || !strings.Contains(screen, "deprecated…") || strings.Contains(screen, "local random") {
		t.Fatal(screen)
	}
	d.problems = nil
	if screen := screenText(a); !strings.Contains(screen, "No problems reported") || strings.Contains(screen, "›") || strings.Contains(screen, "Enter Jump") {
		t.Fatal(screen)
	}
}

func TestProblemsScrollAndResize(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := a.current()
	d.problems = []lsp.Diagnostic{{Severity: 3, Message: strings.Repeat("wide 日本語\n", 24) + "last word"}, {Severity: 4, Message: "another"}}
	press(a, tcell.KeyCtrlK)
	if screen := screenText(a); !strings.Contains(screen, "Scroll") || strings.Contains(screen, "last word") {
		t.Fatal(screen)
	}
	for range 30 {
		press(a, tcell.KeyRight)
	}
	if screen := screenText(a); !strings.Contains(screen, "last word") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyDown)
	a.screen.(tcell.SimulationScreen).SetSize(132, 43)
	if screen := screenText(a); !strings.Contains(screen, "›Hint") || !strings.Contains(screen, "2 / 2") {
		t.Fatal(screen)
	}
	press(a, tcell.KeyUp)
	if screen := screenText(a); !strings.Contains(screen, "›Info") || !strings.Contains(screen, "wide 日本語") {
		t.Fatal(screen)
	}
}

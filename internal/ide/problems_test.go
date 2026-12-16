package ide

import (
	"path/filepath"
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
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP)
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
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP)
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

func TestProblemsDistinguishLongLocations(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root := t.TempDir()
	for _, dir := range []string{"client", "server", "worker"} {
		d := newDocument(filepath.Join(root, dir, "internal", "handlers", "main.go"), "package main")
		d.problems = []lsp.Diagnostic{{Severity: 1, Message: "undefined: shared"}}
		a.add(d)
	}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP)
	screen := screenText(a)
	for _, want := range []string{"client/internal/", "handlers/main.go:1:1", "#3 …", "#4 …"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("missing %q\n%s", want, screen)
		}
	}
	press(a, tcell.KeyDown)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		screen := screenText(a)
		if !strings.Contains(screen, "server/") || !strings.Contains(screen, "main.go:1:1") {
			t.Fatal(screen)
		}
	}
	press(a, tcell.KeyEnter)
	if a.current() != a.windows[2] {
		t.Fatal("jumped to the wrong file")
	}
}

func TestProblemsScrollLongLocation(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := a.current()
	d.path = filepath.Join(t.TempDir(), strings.Repeat("a", 77)+"last.go")
	d.problems = []lsp.Diagnostic{{Message: "bad name"}}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP)
	if screen := screenText(a); !strings.Contains(screen, "Scroll") || strings.Contains(screen, "last.go:1:1") {
		t.Fatal(screen)
	}
	for range 8 {
		press(a, tcell.KeyRight)
	}
	if screen := screenText(a); !strings.Contains(screen, "last.go:1:1") || !strings.Contains(screen, "bad name") {
		t.Fatal(screen)
	}
}

func TestProblemPathWideBoundary(t *testing.T) {
	// Moving the text after the slash still leaves one cell too few for 界.
	lines := wrapText("/1234567890界.go:2:9", 11, "/")
	if len(lines) != 2 || lines[0] != "/1234567890" || lines[1] != "界.go:2:9" {
		t.Fatal(lines)
	}
}

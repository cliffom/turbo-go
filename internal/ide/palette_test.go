package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestPaletteChangePreservesLayout(t *testing.T) {
	a := setupWithProgram(t, 80, 25)
	s := a.screen.(tcell.SimulationScreen)
	// Use unique test styles to detect accidentally shared or cached roles.
	var alternate palette
	for i := range alternate {
		alternate[i] = tcell.StyleDefault.Foreground(tcell.PaletteColor(32 + i)).Background(tcell.ColorBlack)
	}
	check := func(x, y int, r role) {
		t.Helper()
		a.palette = classicPalette()
		before := screenText(a)
		cx, cy, visible := s.GetCursor()
		doc := a.current()
		a.palette = alternate
		after := screenText(a)
		if nx, ny, shown := s.GetCursor(); nx != cx || ny != cy || visible != shown || before != after || a.current() != doc {
			t.Fatal("palette changed focus or layout", after)
		}
		cells, w, _ := s.GetContents()
		if got := cells[y*w+x].Style; got != alternate[r] {
			t.Fatalf("wrong role %d at %d,%d: %v\n%s", r, x, y, got, after)
		}
	}
	check(defaultSourceX+2, 2, keyword)
	check(defaultSourceX+10, 2, sourceText)
	check(defaultSourceX+9, 4, literal)
	check(defaultSourceX+14, 7, numeric)
	check(defaultSourceX+5, 6, callName)
	a.current().Move(4, 9)
	check(defaultSourceX+10, 6, bracketMatch)
	check(0, 1, activeFrame)
	a.current().Move(6, 0)
	a.current().ToggleBreakpoint()
	check(2, 8, breakpoint)
	check(defaultSourceX+4, 8, sourceText)
	press(a, tcell.KeyCtrlP)
	check(1, 0, selection)
	check(0, 1, inactiveFrame)
	press(a, tcell.KeyEsc, tcell.KeyCtrlO)
	check(16, 6, inputText)
	press(a, tcell.KeyEsc)
	a.messages("main.go:1:1: first\nmain.go:3:2: second")
	check(5, 11, selectedDiagnostic)
	check(5, 12, diagnosticText)
	press(a, tcell.KeyEsc)
	a.paused = &debug.Stop{Path: a.current().path, Line: 8}
	check(1, 9, execution)
}

func TestLimitedColorCues(t *testing.T) {
	a := setupWithProgram(t, 80, 25)
	a.palette = limitedPalette()
	for i, style := range a.palette {
		fg, bg, _ := style.Decompose()
		if fg < tcell.ColorBlack || fg > tcell.ColorSilver || bg < tcell.ColorBlack || bg > tcell.ColorSilver ||
			(fg == bg && role(i) != dropShadow) {
			t.Fatalf("invalid ANSI role %d: %v", i, style)
		}
	}
	a.current().Move(6, 0)
	a.current().ToggleBreakpoint()
	a.paused = &debug.Stop{Path: a.current().path, Line: 8}
	text := screenText(a)
	if !strings.Contains(text, "●   7│    answer") || !strings.Contains(text, "▶    8│    fmt") {
		t.Fatal(text)
	}
	press(a, tcell.KeyCtrlP, tcell.KeyEnter)
	text = screenText(a)
	cells, w, _ := a.screen.(tcell.SimulationScreen).GetContents()
	_, _, attrs := cells[2].Style.Decompose()
	if attrs&tcell.AttrUnderline == 0 || !strings.Contains(text, "› New Project") || w != 80 {
		t.Fatal("lost non-color cues", text)
	}
}

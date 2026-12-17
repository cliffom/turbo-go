package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestPausedUnderlineContrast(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	a.paused = &debug.Stop{Path: d.path, Line: 1}
	for _, p := range []palette{classicPalette(), limitedPalette()} {
		a.palette = p
		for severity := 1; severity <= 4; severity++ {
			d.problems = []lsp.Diagnostic{underlineProblem(severity, 0, 0, 0, 7)}
			a.draw()
			_, st, _ := a.screen.Get(defaultSourceX, 2)
			_, bg, _ := st.Decompose()
			if st.GetUnderlineStyle() == tcell.UnderlineStyleNone || st.GetUnderlineColor() == bg {
				t.Errorf("invisible underline for severity %d on %v", severity, bg)
			}
		}
	}
}

func TestCoveredDiagnostic(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	back := a.current()
	back.problems = []lsp.Diagnostic{underlineProblem(1, 7, 1, 7, 4)}
	a.add(newDocument("front.go", "package main"))
	a.maximized = false
	a.draw()
	if flag, _, _ := a.screen.Get(3, 9); flag != "!" {
		t.Fatal("covered underline needs a gutter marker", screenText(a))
	}
	a.raise(back)
	a.draw()
	if flag, _, _ := a.screen.Get(3, 9); flag != " " {
		t.Fatal("stale marker after raising window")
	}
	if _, st, _ := a.screen.Get(defaultSourceX+4, 9); st.GetUnderlineStyle() == tcell.UnderlineStyleNone {
		t.Fatal("missing underline in raised window")
	}
}

func TestBreakpointOnlyChangesDot(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	d.Move(6, 0)
	for _, p := range []palette{classicPalette(), limitedPalette()} {
		a.palette = p
		_, bg, _ := p[sourceText].Decompose()
		if p[breakpoint].Background(bg) != p[breakpoint] {
			t.Fatal("breakpoint must use the source background")
		}
		for _, numbers := range []bool{true, false} {
			a.lineNumbers = numbers
			a.draw()
			row := func() []tcell.SimCell {
				cells, w, _ := a.screen.(tcell.SimulationScreen).GetContents()
				return cells[8*w+1 : 8*w+defaultSourceX+1]
			}
			before := append([]tcell.SimCell(nil), row()...)
			d.ToggleBreakpoint()
			a.draw()
			for i, cell := range row() {
				if i == 1 {
					if string(cell.Bytes) != "●" || cell.Style != p[breakpoint] {
						t.Fatalf("missing breakpoint dot: %v", cell)
					}
					continue
				}
				if cell.Style != before[i].Style || string(cell.Bytes) != string(before[i].Bytes) {
					t.Fatalf("breakpoint changed cell %d with numbers=%t", i+1, numbers)
				}
			}
			d.ToggleBreakpoint()
		}
	}
}

func TestSourceStartsBesideDivider(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 40, 14)
	d := a.current()
	for _, numbers := range []bool{true, false} {
		a.lineNumbers = numbers
		screen := screenText(a)
		if !strings.Contains(screen, "│package main") {
			t.Fatal(screen)
		}
		start := a.mouse.windows[0].start
		for _, col := range []int{1, 0, 2, -1} {
			click(a, start+col, 2)
			if d.Col() != max(0, col) || d.Row() != 0 {
				t.Fatalf("click offset %d placed cursor at %d,%d", col, d.Row(), d.Col())
			}
		}
	}
}

func TestGutterAndInlineStyles(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "\treturn bad\n}")
	a.add(d)
	d.problems = []lsp.Diagnostic{underlineProblem(1, 0, 8, 0, 11)}
	check := func(x, y int, text string, want tcell.Style) {
		t.Helper()
		if got, style, _ := a.screen.Get(x, y); got != text || style != want {
			t.Fatalf("cell %d,%d = %q %v, want %q %v\n%s", x, y, got, style, text, want, screenText(a))
		}
	}
	const bad = defaultSourceX + 11
	underlined := func(r role) tcell.Style {
		return a.palette[r].Underline(tcell.UnderlineStyleCurly, a.palette[diagnosticError].GetUnderlineColor())
	}
	a.draw()
	check(6, 2, "1", a.palette[currentLine])
	check(6, 3, "2", a.palette[lineNumber])
	for y := 2; y < 23; y++ {
		check(7, y, "│", a.palette[lineNumber])
	}
	d.ToggleBreakpoint()
	a.draw()
	check(2, 2, "●", a.palette[breakpoint])
	check(6, 2, "1", a.palette[currentLine])
	check(defaultSourceX+4, 2, "r", a.palette[keyword])
	check(bad-1, 2, " ", a.palette[sourceText])
	check(bad, 2, "b", underlined(sourceText))
	if err := d.Find("bad"); err != nil {
		t.Fatal(err)
	}
	a.draw()
	check(bad, 2, "b", underlined(selectedMnemonic))
	d.SelectFrom(editor.Position{Row: 0, Col: 11})
	a.draw()
	check(bad+2, 2, "d", underlined(selection))
	d.Move(1, 0)
	a.paused = &debug.Stop{Path: d.path, Line: 1}
	a.draw()
	check(1, 2, "▶", a.palette[execution])
	check(2, 2, "●", a.palette[execution])
	check(bad, 2, "b", underlined(execution))
	check(78, 2, " ", a.palette[execution])
	check(6, 3, "2", a.palette[currentLine])
}

func TestGutterClippedDiagnostics(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("main.go", "\t界e\u0301"+strings.Repeat("x", 23)+"界")
	a.add(d)
	d.problems = []lsp.Diagnostic{underlineProblem(2, 0, 0, 0, 4)}
	a.draw()
	for _, x := range []int{0, 1, 2, 3, 4, 6} {
		if _, st, _ := a.screen.Get(defaultSourceX+x, 2); st.GetUnderlineColor() != a.palette[diagnosticWarning].GetUnderlineColor() {
			t.Fatalf("missing diagnostic at display column %d", x)
		}
	}
	check := func(want string) {
		t.Helper()
		a.draw()
		if mark, _, _ := a.screen.Get(3, 2); mark != want {
			t.Fatal(screenText(a))
		}
	}
	check(" ")
	// Only half of the final wide glyph fits. Its underline cannot be drawn.
	d.problems = append(d.problems, underlineProblem(1, 0, 27, 0, 28))
	check("!")
	d.Move(0, 28)
	check(" ")
	a.underlineStyle = tcell.UnderlineStyleNone
	check("!")
}

func TestLivePreviewUnderline(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	d.path = "main.go"
	file := a.lang.snapshotFile(d)
	p := underlineProblem(1, 0, 8, 0, 12)
	p.Message = "check name"
	publish := func() {
		a.languageEvent(lsp.Event{Path: file.Path, Version: file.Version, Problems: []lsp.Diagnostic{p}})
	}
	publish()
	press(a, tcell.KeyCtrlK, "pp")
	if !strings.Contains(screenText(a), "›   1│package main") {
		t.Fatal(screenText(a))
	}
	if _, st, _ := a.screen.Get(15, 2); st.GetUnderlineStyle() != tcell.UnderlineStyleCurly {
		t.Fatal("missing preview underline")
	}
	p.Range.End = p.Range.Start
	publish()
	if !strings.Contains(screenText(a), "›!  1│package main") {
		t.Fatal(screenText(a))
	}
	if _, st, _ := a.screen.Get(15, 2); st.GetUnderlineStyle() != tcell.UnderlineStyleNone {
		t.Fatal("stale preview underline")
	}
}

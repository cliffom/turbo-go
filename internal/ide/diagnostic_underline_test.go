package ide

import (
	"slices"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func underlineProblem(severity, row, col, endRow, endCol int) lsp.Diagnostic {
	return lsp.Diagnostic{Severity: severity, Range: lsp.Range{
		Start: lsp.Position{Line: row, Character: col},
		End:   lsp.Position{Line: endRow, Character: endCol},
	}}
}

func needsMarker(line diagnosticLine, lo, hi int) bool {
	visible := slices.Clone(line)
	if lo < hi {
		visible.reveal(lo, hi)
	}
	return visible.fallback()
}

func TestDiagnosticUnderlineGraphemes(t *testing.T) {
	isolateState(t)
	a := &app{palette: classicPalette(), underlineStyle: tcell.UnderlineStyleCurly}
	d := newDocument("", "🙂\t界e\u0301xyz")
	a.lang.snapshotFile(d)
	d.problems = []lsp.Diagnostic{
		underlineProblem(2, 0, 2, 0, 3), // tab after a surrogate pair
		underlineProblem(3, 0, 3, 0, 4),
		underlineProblem(4, 0, 4, 0, 9),
		underlineProblem(1, 0, 5, 0, 6), // just the combining mark
	}
	base := a.palette[selection].Bold(true)
	for range 2 {
		line := a.diagnosticLines(d, 0, 1)[0]
		if got, ok := line.style(base, 0, 1); ok || got != base {
			t.Fatal("diagnostic leaked onto emoji", got)
		}
		for _, tc := range []struct {
			lo, hi int
			color  role
			kind   tcell.UnderlineStyle
		}{
			{1, 2, diagnosticWarning, tcell.UnderlineStyleCurly},
			{2, 3, diagnosticInfo, tcell.UnderlineStyleCurly},
			{3, 5, diagnosticError, tcell.UnderlineStyleCurly},
			{5, 6, diagnosticHint, tcell.UnderlineStyleDotted},
		} {
			want := base.Underline(tc.kind, a.palette[tc.color].GetUnderlineColor())
			if got, ok := line.style(base, tc.lo, tc.hi); !ok || got != want {
				t.Fatalf("runes %d–%d: got %v, want %v", tc.lo, tc.hi, got, want)
			}
		}
		if needsMarker(line, 1, 5) || !needsMarker(line, 2, 8) {
			t.Fatal("expected a flag only when a whole diagnostic is hidden")
		}
		slices.Reverse(d.problems)
	}
	d.Insert("new")
	a.lang.snapshotFile(d)
	if len(a.diagnosticLines(d, 0, 1)) != 0 {
		t.Fatal("stale diagnostic survived a source edit")
	}
}

func TestDiagnosticUnderlineMultiline(t *testing.T) {
	isolateState(t)
	a := &app{palette: limitedPalette(), underlineStyle: tcell.UnderlineStyleSolid}
	d := newDocument("", "abc\nxy\nz\nlast")
	d.problems = []lsp.Diagnostic{underlineProblem(4, 0, 1, 2, 1)}
	line := a.diagnosticLines(d, 0, 1)[0]
	if !needsMarker(line, 0, 1) || needsMarker(line, 2, 3) || !line.fallback() {
		t.Fatal("unexpected fallback for clipped first row")
	}
	lines := a.diagnosticLines(d, 1, 3)
	if len(lines) != 2 || lines[1].fallback() {
		t.Fatal("viewport should contain only the two continuation rows", lines)
	}
	for _, row := range []int{1, 2} {
		got, ok := lines[row].style(tcell.StyleDefault, 0, 1)
		if !ok || got.GetUnderlineStyle() != tcell.UnderlineStyleSolid {
			t.Fatal("missing straight underline", row, got)
		}
	}
	d.problems[0].Range.End.Character = 0
	if len(a.diagnosticLines(d, 1, 3)) != 1 {
		t.Fatal("included exclusive end row")
	}
	a.underlineStyle = tcell.UnderlineStyleNone
	lines = a.diagnosticLines(d, 0, 3)
	if _, ok := lines[0].style(tcell.StyleDefault, 1, 2); ok || !needsMarker(lines[0], 0, 3) || len(lines) != 1 {
		t.Fatal("expected a single start marker without underline support", lines)
	}
}

func TestDiagnosticUnderlineInvalidRanges(t *testing.T) {
	isolateState(t)
	a := &app{palette: classicPalette(), underlineStyle: tcell.UnderlineStyleCurly}
	d := newDocument("", "🙂abc")
	for _, p := range []lsp.Diagnostic{
		underlineProblem(1, 0, 2, 0, 2), // empty
		underlineProblem(1, 0, 3, 0, 2), // reversed
		underlineProblem(1, 0, 1, 0, 2), // split surrogate pair
		underlineProblem(1, 0, 2, 0, 6), // beyond line
		underlineProblem(1, 0, 2, 1, 0), // beyond file
	} {
		d.problems = []lsp.Diagnostic{p}
		line := a.diagnosticLines(d, 0, 1)[0]
		if _, ok := line.style(tcell.StyleDefault, 0, 4); ok || !needsMarker(line, 0, 4) {
			t.Fatal("expected only a fallback marker", p)
		}
	}
}

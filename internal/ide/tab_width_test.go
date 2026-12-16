package ide

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestTabWidth(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := newDocument("tabs.go", "\t界e\u0301\tx")
		a.add(d)
		d.Move(0, 1)
		d.SelectFrom(editor.Position{})
		d.ToggleBreakpoint()
		version := d.Version()
		check := func(width int) {
			t.Helper()
			s := screenText(a)
			x, _, shown := a.screen.(tcell.SimulationScreen).GetCursor()
			if !shown || x != defaultSourceX+width || d.Col() != 1 || d.Selection() != "\t" || d.dirty() || !d.Marked(1) || d.CanUndo() || d.Version() != version {
				t.Fatal(s)
			}
			for i := range width {
				if _, st, _ := a.screen.Get(defaultSourceX+i, 2); st != a.palette[selection] {
					t.Fatal("missing selection", s)
				}
			}
		}
		check(4)
		press(a, tcell.KeyCtrlP, "ot", tcell.KeyRight)
		if s := screenText(a); !strings.Contains(s, "Tab Width") || !strings.Contains(s, "|        name") {
			t.Fatal(s)
		}
		press(a, tcell.KeyCtrlP, "?")
		if !strings.Contains(screenText(a), "Help • Tab Width") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
		check(4)
		press(a, tcell.KeyCtrlP, "ot8", tcell.KeyEnter)
		check(8)
		press(a, tcell.KeyCtrlP, "ot2", tcell.KeyTab, tcell.KeyBacktab, tcell.KeyEnter)
		check(2)
		press(a, tcell.KeyCtrlP, "otr", tcell.KeyEsc)
		check(2)
		press(a, tcell.KeyCtrlP, "ot")
		clickModalText(t, a, "Reset")
		clickModalText(t, a, "Apply")
		check(4)
	}
}

func TestTabWidthGeometry(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ width, end int }{{2, 6}, {4, 8}, {8, 16}} {
		a := setup(t, 80, 25)
		d := newDocument("tabs.go", "\t界e\u0301\tx")
		a.add(d)
		press(a, tcell.KeyCtrlP, "wt", tcell.KeyCtrlP, fmt.Sprintf("ot%d", tc.width), tcell.KeyEnter)
		d.ShowMatch(editor.Match{Start: editor.Position{Col: 4}, End: editor.Position{Col: 5}})
		a.draw()
		v := a.mouse.windows[1]
		for col := tc.width + 3; col < tc.end; col++ {
			if _, style, _ := a.screen.Get(v.start+col, v.rect.Min.Y+1); style != a.palette[selectedMnemonic].Underline(true) {
				t.Fatal("missing search highlight", screenText(a))
			}
		}
		for _, hit := range [][2]int{{tc.width - 1, 0}, {tc.width + 1, 1}, {tc.width + 2, 2}, {tc.end - 1, 4}, {tc.end, 5}} {
			click(a, v.start+hit[0], v.rect.Min.Y+1)
			if d.Col() != hit[1] {
				t.Fatal(tc, hit, d.Col(), screenText(a))
			}
		}
		p := lsp.At(0, 5, d.Line(0))
		d.problems = []lsp.Diagnostic{{Range: lsp.Range{Start: p, End: p}, Message: "typo"}}
		press(a, tcell.KeyCtrlK, "pp")
		if s := screenText(a); !strings.Contains(s, fmt.Sprintf("1:%d  Read only", tc.end+1)) || !strings.Contains(s, fmt.Sprintf("tabs.go:1:%d", tc.end+1)) {
			t.Fatal(s)
		}
		press(a, tcell.KeyEnter)
		if d.Col() != 5 || d.Row() != 0 {
			t.Fatal(screenText(a))
		}
	}
}

func TestTabWidthReadOnly(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("other.go", "\tvalue")
	d.Move(0, 1)
	a.lang.preview = d
	press(a, tcell.KeyCtrlP, "ot8", tcell.KeyEnter)
	if a.lang.preview != d || !strings.Contains(screenText(a), "1:9 ") {
		t.Fatal(screenText(a))
	}
	a.lang.preview = nil
	simulatedJob(t, a)
	a.paused = &debug.Stop{Path: d.path, Line: 1}
	a.source = d
	press(a, tcell.KeyCtrlP, "ot2", tcell.KeyEnter)
	if s := screenText(a); !strings.Contains(s, "1:3 ") || !strings.Contains(s, "▶    1 │   value") {
		t.Fatal(s)
	}
}

func TestTabWidthScroll(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("long.go", strings.Repeat("\t", 15)+"界")
	a.add(d)
	press(a, tcell.KeyCtrlP, "ot8", tcell.KeyEnter, tcell.KeyEnd)
	a.draw()
	if d.left == 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ot2")
	a.screen.(tcell.SimulationScreen).SetSize(40, 14)
	press(a, tcell.KeyEsc)
	a.draw()
	v := a.mouse.windows[0]
	if v.left != 122-(40-v.start-2) {
		t.Fatal(v.left, screenText(a))
	}
	click(a, v.start, 2)
	if d.Col() != v.left/8 {
		t.Fatal(d.Col(), v.left)
	}
	press(a, tcell.KeyRight)
	if d.Col() != v.left/8+1 {
		t.Fatal(screenText(a))
	}
	d.Insert("x")
	press(a, tcell.KeyCtrlP, "ot2", tcell.KeyEnter)
	if !d.dirty() || !d.CanUndo() {
		t.Fatal("changed undo history")
	}
	press(a, tcell.KeyCtrlZ)
	if d.dirty() || d.CanUndo() {
		t.Fatal("undo did not restore saved source")
	}
}

func TestTabWidthAfterCombiningMark(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("tabs.go", "\t\u0301a\tx")
	a.add(d)
	press(a, tcell.KeyCtrlP, "ot2", tcell.KeyEnter)
	d.Move(0, 4)
	a.draw()
	x, y, _ := a.screen.(tcell.SimulationScreen).GetCursor()
	if glyph, _, _ := a.screen.Get(x, y); glyph != "x" {
		t.Fatalf("cursor at %d over %q, expected x\n%s", x, glyph, screenText(a))
	}
}

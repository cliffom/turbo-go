package ide

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/runner"
)

func (a *app) testKey(key tcell.Key) {
	w := &a.tests
	if key == tcell.KeyEsc {
		a.closeView()
		return
	}
	if a.job != nil {
		return
	}
	move := 0
	switch key {
	case tcell.KeyTab:
		w.log = !w.log && len(w.result.Cases) > 0
		w.offset = 0
	case tcell.KeyEnter:
		if !w.log && len(w.result.Cases) > 0 {
			a.gotoTest()
		}
	case tcell.KeyLeft:
		w.offset = max(0, w.offset-8)
	case tcell.KeyRight:
		w.offset = min(w.offset+8, 65536)
	case tcell.KeyUp:
		move = -1
	case tcell.KeyDown:
		move = 1
	case tcell.KeyPgUp:
		move = -8
	case tcell.KeyPgDn:
		move = 8
	case tcell.KeyHome:
		move = -1 << 20
	case tcell.KeyEnd:
		move = 1 << 20
	}
	if move != 0 {
		w.offset = 0
		if w.log || len(w.result.Cases) == 0 {
			w.scroll = max(0, w.scroll+move)
		} else {
			w.selected = max(0, min(len(w.result.Cases)-1, w.selected+move))
		}
	}
}

func (a *app) drawTests(width, height int) {
	w := &a.tests
	r := &w.result
	cols := min(74, width-4)
	rows := min(14, height-6)
	x, y := (width-cols)/2, (height-rows-2)/2
	style := a.palette[dialogText]
	a.box(x, y, cols, rows+2, " "+testResults+" ", style, raisedFrame)
	put := func(row int, text string) { a.put(x+2, y+row, cols-4, text, style) }
	if w.progress != "" {
		put(1, "Running tests")
		put(3, w.progress)
		return
	}
	title := fmt.Sprintf("%s  %d passed  %d failed  %d skipped", r.Outcome, r.Passed, r.Failed, r.Skipped)
	if r.Truncated {
		title += "  (truncated)"
	}
	put(1, title)
	if r.Problem != "" && len(r.Cases) > 0 && !w.log {
		put(2, r.Problem)
	} else {
		put(2, r.Package)
	}
	visible := func(line string) string {
		text := []rune(line)
		return string(text[min(w.offset, len(text)):])
	}
	if w.log || len(r.Cases) == 0 {
		lines := strings.Split(strings.TrimSpace(r.Problem+"\n"+r.Stderr+"\n"+r.Output), "\n")
		w.scroll = min(w.scroll, max(0, len(lines)-rows+2))
		for i, line := range lines[w.scroll:min(len(lines), w.scroll+rows-2)] {
			put(3+i, visible(line))
		}
		return
	}
	n := rows - 4
	start := max(0, w.selected-n+1)
	for i := start; i < min(len(r.Cases), start+n); i++ {
		c := r.Cases[i]
		name := c.Name
		if name == "" {
			name = filepath.Base(c.File)
		}
		line := fmt.Sprintf("%-10s %s", c.Outcome, name)
		st := style
		if c.Outcome != runner.Passed && c.Outcome != runner.Skipped {
			st = a.palette[diagnosticText]
		}
		if i == w.selected {
			st = a.palette[selectedDiagnostic]
			line = "›" + visible(line)
		} else {
			line = " " + line
		}
		row := y + 3 + i - start
		a.fill(x+1, row, cols-2, st)
		a.put(x+1, row, cols-2, line, st)
		if a.menu < 0 && a.prompt == "" {
			a.control(x+1, row, cols-2, func() {
				w.selected, w.offset = i, 0
			})
		}
	}
	c := w.current()
	info := fmt.Sprintf("%d/%d  %.3fs", w.selected+1, len(r.Cases), c.Elapsed)
	if c.File != "" {
		info += fmt.Sprintf("  %s:%d", filepath.Base(c.File), c.Line)
	}
	put(rows-1, info)
	detail := c.Detail
	if c.File != "" {
		if _, after, ok := strings.Cut(detail, fmt.Sprintf("%s:%d", c.File, c.Line)); ok {
			detail = strings.TrimLeft(after, ": ")
		}
	}
	put(rows, visible(detail))
}

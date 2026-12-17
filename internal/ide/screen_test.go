package ide

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

// Exercise the visible contract with deterministic stops. TestCrossFileWorkflow
// and the packaged acceptance script cover the actual debugger.
func TestWorkspaceScreen(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		w, h := size[0], size[1]
		t.Run(fmt.Sprintf("%dx%d", w, h), func(t *testing.T) {
			a := setup(t, w, h)
			s := a.screen.(tcell.SimulationScreen)
			root := t.TempDir()
			main := writeFixture(t, root, "cmd/tgo/main.go", "package main\n\tclean := false\n\tprintln(clean)\n//"+strings.Repeat("x", 160))
			caller := openPath(t, a, main)
			a.setTarget(project.Target{Root: root, Dir: root + "/cmd/tgo"})
			press(a, tcell.KeyDown, tcell.KeyCtrlK, "t")
			helper := openPath(t, a, writeFixture(t, root, "app.go", "package ide\n// draft"))
			press(a, tcell.KeyDown, tcell.KeyEnd)
			typeText(a, "!")
			press(a, tcell.KeyCtrlP, "wt")

			// Check text on its own row so a covered label elsewhere cannot pass.
			row := func(y int, parts ...string) {
				t.Helper()
				screen := screenText(a)
				line := strings.Split(screen, "\n")[y]
				for _, part := range parts {
					if !strings.Contains(line, part) {
						t.Fatalf("row %d missing %q\n%s", y, part, screen)
					}
				}
			}
			cursor := func(x, y int) {
				t.Helper()
				a.draw()
				cx, cy, visible := s.GetCursor()
				if visible != (x >= 0) || visible && (cx != x || cy != y) {
					t.Fatalf("cursor (%d,%d) visible=%t, want (%d,%d)\n%s", cx, cy, visible, x, y, screenText(a))
				}
			}
			row(1, "main.go ", " 1/2", "┐╔", "app.go *", " 2/2")
			row(3, "●   2│    clean := false", "// draft!")
			row(5, strings.Repeat("x", w/2-defaultSourceX-3)+"│║")
			row(h-2, "┘╚", "2:10")
			row(h-1, "│./cmd/tgo")
			row(h-1, "Ctrl+P Menu", "Ctrl+B Build", "Ctrl+Q, ↓ Next Window")
			cursor(w/2+defaultSourceX+9, 3)
			before := screenText(a)

			press(a, tcell.KeyCtrlP, tcell.KeyEnter)
			row(2, "› New Project")
			row(3, "New File", "Ctrl+N")
			row(h-1, "Enter Choose", "Esc Cancel")
			cursor(-1, -1)
			press(a, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyEnd, tcell.KeyUp)
			row(2, "Next Window", "Ctrl+Q, ↓")
			row(4, "Window Selector", "Ctrl+.")
			divider := 14
			if h > 25 {
				divider++
			}
			row(divider, "2 open")
			row(divider+1, "›   1  main.go")
			row(divider+2, "✓  2  app.go *")
			row(h-1, "Enter Switch", "Focus this window", "Esc Cancel")
			cursor(-1, -1)
			press(a, tcell.KeyEnter)
			row(1, "╗┌")
			cursor(defaultSourceX, 3)
			press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlF)
			typeText(a, "draft")
			row(h/2-8, " Find ")
			row(h/2-6, "▶ Text to find", "draft", "▼")
			row(h/2-4, "Options", "Direction")
			row(h/2-3, "[x] Case sensitive", "(•) Forward")
			row(h/2-2, "[ ] Whole words only", "( ) Backward")
			row(h/2, "Scope", "Origin")
			row(h/2+1, "(•) Current file", "(•) From cursor")
			row(h/2+6, "« OK »", "[ Cancel ]", "[ Help ]")
			row(h-1, "Tab Next", "Shift+Tab Back", "Enter OK", "Esc Cancel", "↑↓ History")
			cursor(w/2-7, h/2-6)
			press(a, tcell.KeyEsc, tcell.KeyCtrlQ)
			typeText(a, "q")
			row(h/2-3, "Unsaved • app.go *")
			row(h/2+1, "▶« Save »", "[ Discard ]")
			row(h-1, "S Save", "D Discard", "Esc Cancel")
			cursor(-1, -1)
			press(a, tcell.KeyEsc)
			if got := screenText(a); got != before || !a.editable() || a.current() != helper {
				t.Fatalf("dialog recovery\n%s", got)
			}
			cursor(w/2+defaultSourceX+9, 3)

			commands := make(chan debug.Command, 1)
			a.job = &job{action: "run", commands: commands, cancel: func() {}}
			defer func() { a.job = nil }()
			pause := func(line int, local string) {
				stop := &debug.Stop{Path: caller.path, Line: line, Locals: []string{local, strings.Repeat("L", 160)}}
				a.update(update{Event: runner.Event{Paused: stop}})
			}
			pause(2, "args = []")
			row(1, "main.go [read only]")
			row(3, "▶●   2│    clean := false")
			row(h-8, "╚══ 2:1 ")
			row(h-1, "│./cmd/tgo")
			row(h-7, " Locals ")
			row(h-6, "args = []")
			row(h-5, "║ "+strings.Repeat("L", w-4)+" ║")
			row(h-1, "I Step Into", "O Step Over", "Ctrl+R Continue", "Ctrl+C Stop")
			cursor(defaultSourceX, 3)
			press(a, "o")
			if len(commands) != 1 || <-commands != debug.StepOver {
				t.Fatal("O did not step over")
			}
			pause(3, "clean = false")
			row(3, "●   2│    clean := false")
			row(4, "▶    3│    println(clean)")
			row(h-6, "clean = false")
			cursor(defaultSourceX, 4)
			press(a, tcell.KeyCtrlC)
			a.update(update{done: true, err: context.Canceled})
			row(1, "┐╔", "app.go *", " 2/2")
			row(h-2, "Stopped")
			row(h-1, "Ctrl+B Build", "Ctrl+Q, ↓ Next Window")
			cursor(w/2+defaultSourceX+9, 3)
			if !a.editable() || a.current() != helper || !caller.Marked(2) || strings.Contains(screenText(a), " Locals ") {
				t.Fatal(screenText(a))
			}
		})
	}
}

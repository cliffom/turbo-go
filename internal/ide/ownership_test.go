package ide

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/uniseg"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

// Read the painted row, since a hint may have been clipped at this width.
func footerText(a *app) string {
	_, h := a.screen.Size()
	return strings.Split(screenText(a), "\n")[h-1]
}

func clickHint(t *testing.T, a *app, label string) {
	t.Helper()
	row := footerText(a)
	before, _, found := strings.Cut(row, label)
	if !found {
		t.Fatalf("missing %q in footer %q", label, row)
	}
	_, h := a.screen.Size()
	x := uniseg.StringWidth(before)
	// A hold and release over the redrawn footer must not run another action.
	mouse(a, x, h-1, tcell.Button1)
	mouse(a, x, h-1, tcell.Button1)
	mouse(a, x, h-1, tcell.ButtonNone)
}

// No worker runs in these simulations. Buffered channels let a duplicate
// dispatch fail a count assertion instead of blocking the UI goroutine.
func simulatedJob(t *testing.T, a *app) *job {
	j := &job{action: "run", running: true, cancel: func() {},
		positions: []cursorState{a.bookmark().cursorState},
		input:     make(chan string, 2), commands: make(chan debug.Command, 2)}
	a.job = j
	t.Cleanup(func() { a.job = nil })
	return j
}

func TestKeyboardOnlyPendingPaste(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.enableMouse(true)
	a.clip.access = func(context.Context, *string) (string, error) { return "paste", nil }
	d := a.current()
	base := d.Text()
	press(a, tcell.KeyCtrlV)
	reply := a.clip.reading
	typeText(a, "x")
	click(a, 2, 0)
	if a.clip.reading != reply || d.dirty() || a.menu >= 0 {
		t.Fatal("disabled mouse interrupted the clipboard read")
	}
	a.pasted(clipboardReply(t, reply))
	if d.Text() != "pastex"+base {
		t.Fatal(d.Text())
	}
	press(a, tcell.KeyCtrlP, tcell.KeyEnter, tcell.KeyEnter)
	if a.prompt != "new" {
		t.Fatal(screenText(a))
	}
}

func TestStoppingOwnership(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	stops := 0
	j.cancel = func() { stops++ }
	press(a, tcell.KeyCtrlC)
	if !j.stopping || stops != 1 {
		t.Fatal("Stop did not cancel the job exactly once")
	}
	for _, view := range []string{"", "User Screen"} {
		a.view = view
		if row := footerText(a); strings.Contains(row, "Ctrl+C Stop") || a.disabled("stop") == "" {
			t.Errorf("Stop still available during cancellation: %q", row)
		}
		press(a, tcell.KeyCtrlC)
		if stops != 1 || a.view != view {
			t.Errorf("repeated Stop ran again, calls=%d view=%q", stops, a.view)
		}
	}
}

func TestQueuedFooterPress(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct {
		name   string
		w, h   int
		label  string
		change func(*testing.T, *app) func()
	}{
		{"build finishes", 40, 14, "Stop", func(t *testing.T, a *app) func() {
			j := simulatedJob(t, a)
			j.action, j.running = cmdBuild, false
			return func() { a.update(update{done: true}) }
		}},
		{"diagnostic arrives", 80, 25, "Commands", func(_ *testing.T, a *app) func() {
			a.workspaceName = "example-project-name"
			file := a.lang.snapshotFile(a.current())
			return func() {
				a.languageEvent(lsp.Event{Path: file.Path, Version: file.Version, Problems: []lsp.Diagnostic{{Message: "problem"}}})
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := setupWithProgram(t, tc.w, tc.h)
			change := tc.change(t, a)
			before := footerText(a)
			x := strings.Index(before, tc.label)
			if x < 0 {
				t.Fatal(before)
			}
			down := tcell.NewEventMouse(x, tc.h-1, tcell.Button1, 0)
			up := tcell.NewEventMouse(x, tc.h-1, tcell.ButtonNone, 0)
			change()
			after := footerText(a)
			run := strings.Index(after, "Ctrl+R Run")
			if run < 0 || x < run || x >= run+len("Ctrl+R Run") {
				t.Fatalf("expected Run under the queued click: %q -> %q", before, after)
			}
			a.inputEvent(down)
			a.draw()
			a.inputEvent(up)
			if a.prompt != "" || a.job != nil || a.mouse.held {
				t.Fatal("stale click invoked Run", screenText(a))
			}
			click(a, x, tc.h-1)
			if a.prompt != promptProject || a.pending != cmdRun {
				t.Fatal("fresh click lost", screenText(a))
			}
		})
	}
}

func TestQueuedFooterPressOnUnchangedCommand(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 132, 43)
	before := footerText(a)
	x := strings.Index(before, "Commands")
	if x < 0 {
		t.Fatal(before)
	}
	down := tcell.NewEventMouse(x, 42, tcell.Button1, 0)
	a.current().problems = []lsp.Diagnostic{{Message: "problem"}}
	requireHint(t, a, "Ctrl+U Details")
	a.inputEvent(down)
	mouse(a, x, 42, tcell.ButtonNone)
	if a.prompt != promptPalette {
		t.Fatal("diagnostic canceled an unchanged command", screenText(a))
	}
}

func requireHint(t *testing.T, a *app, label string) {
	t.Helper()
	if row := footerText(a); !strings.Contains(row, label) {
		t.Fatalf("missing %q in footer %q", label, row)
	}
}

// Each interaction must unwind to the same document, caret, selection and
// build target. Escape in the editor itself clears a selection.
func TestInputOwnership(t *testing.T) {
	cases := []struct {
		name     string
		selected bool
		exercise func(*testing.T, *app)
	}{
		{"editor", false, func(t *testing.T, a *app) {
			requireHint(t, a, "Ctrl+/ Commands")
			if a.disabled("clipCopy") == "" || a.disabled("stop") == "" {
				t.Fatal("unexpected Copy or Stop")
			}
			typeText(a, "界")
			if a.current().Col() != 4 || a.current().Line(0) != "pac界kage main" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlZ, tcell.KeyEsc)
		}},
		{"selection", false, func(t *testing.T, a *app) {
			d := a.current()
			d.SelectFrom(editor.Position{})
			requireHint(t, a, "Ctrl+P Menu")
			press(a, tcell.KeyCtrlC)
			if a.clip.text != "pac" || a.clip.writing == nil || a.clip.pending || !d.Selected() {
				t.Fatal("expected one Copy without clearing selection")
			}
			press(a, tcell.KeyEsc)
		}},
		{"discovery", true, func(t *testing.T, a *app) {
			ch := make(chan discovery, 1)
			a.discovery = ch
			calls := 0
			a.cancelDiscovery = func() { calls++ }
			requireHint(t, a, "Ctrl+R Run")
			if !strings.Contains(screenText(a), "Ctrl+C Stop") || !strings.Contains(a.disabled("clipCopy"), "discovery") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlC)
			ch <- discovery{targets: []project.Target{{Dir: "obsolete"}}}
			if calls != 1 || a.discovery != nil || a.clip.writing != nil || a.targetHint != "Scan stopped" || a.disabled("clipCopy") != "" {
				t.Fatal("discovery did not release Ctrl+C")
			}
			invokeCommand(t, a, "clipCopy", "menu")
			if a.clip.text != "pac" || a.clip.writing == nil || a.clip.pending {
				t.Fatal("expected one Copy after canceling discovery")
			}
		}},
		{"menu", true, func(t *testing.T, a *app) {
			press(a, tcell.KeyCtrlP, "d")
			press(a, tcell.KeyDown)
			requireHint(t, a, "Pause at a breakpoint")
			press(a, tcell.KeyEnter)
			if a.menu < 0 || a.job != nil || a.status != a.disabled("stepIn") {
				t.Fatal("disabled step escaped menu")
			}
			clickHint(t, a, "Esc Cancel")
			clickHint(t, a, "Esc Back")
		}},
		{"file dialog", true, func(t *testing.T, a *app) {
			press(a, tcell.KeyCtrlP, "fa")
			requireHint(t, a, "Enter Save")
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "x")
			press(a, tcell.KeyEnter, tcell.KeyCtrlQ, tcell.KeyF4)
			a.inputEvent(tcell.NewEventPaste(false))
			if a.prompt != "save" || string(a.input) != "x" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
		}},
		{"confirmation", true, func(t *testing.T, a *app) {
			a.current().saved.Text = "prior"
			press(a, tcell.KeyCtrlQ)
			typeText(a, "q")
			requireHint(t, a, "D Discard")
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "ds")
			a.inputEvent(tcell.NewEventPaste(false))
			press(a, tcell.KeyF4)
			if a.prompt != "discard" || a.batch == nil || !a.current().dirty() {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
		}},
		{"completion", true, func(t *testing.T, a *app) {
			press(a, tcell.KeyCtrlSpace)
			a.languageEvent(lsp.Event{ID: a.lang.query.ID, Suggestions: []lsp.Suggestion{{Label: "One"}, {Label: "Two", Documentation: "Second item"}}})
			press(a, tcell.KeyDown)
			requireHint(t, a, "Ctrl+P, ? Help")
			press(a, tcell.KeyCtrlP, "?", tcell.KeyCtrlP, "?")
			if a.view != "" || !strings.Contains(screenText(a), "Second item") {
				t.Fatal(screenText(a))
			}
			clickHint(t, a, "Esc Back")
			if a.lang.popup.index != 1 || a.lang.popup.doc != "" {
				t.Fatal("lost completion selection")
			}
			clickHint(t, a, "Esc Cancel")
		}},
		{"documentation", true, func(t *testing.T, a *app) {
			press(a, tcell.KeyCtrlQ, "h")
			a.languageEvent(lsp.Event{ID: a.lang.query.ID, Documentation: "func Read()\nSee [First].\n[First]: file:///lib/go.go#1,6"})
			press(a, tcell.KeyTab)
			clickHint(t, a, "Enter Follow")
			q := a.lang.query
			if q.Target.Label != "First" || q.Method != "hover" {
				t.Fatal(q)
			}
			requireHint(t, a, "Esc Cancel")
			press(a, tcell.KeyEnter)
			if a.lang.query.ID != q.ID {
				t.Fatal("duplicate request while following link")
			}
			press(a, tcell.KeyEsc)
			a.languageEvent(lsp.Event{ID: q.ID, Documentation: "late reply"})
			requireHint(t, a, "Enter Follow")
			press(a, tcell.KeyEsc)
		}},
		{"preview", true, func(t *testing.T, a *app) {
			a.lang.back = []visit{a.bookmark()}
			preview := newDocument("library.go", "package library")
			a.lang.preview = preview
			requireHint(t, a, "Esc Back")
			typeText(a, "x")
			press(a, tcell.KeyCtrlS)
			if preview.dirty() || a.status != a.disabled("save") || a.status == "" {
				t.Fatal("preview accepted an edit or save")
			}
			a.definition(lsp.Event{Path: writeFixture(t, t.TempDir(), "next.go", "package next"), Library: true, Definition: &lsp.Position{}})
			pending := a.navigation
			if pending == nil {
				t.Fatal("expected pending definition")
			}
			press(a, tcell.KeyEsc)
			a.scans.Wait()
			if a.navigation != nil || len(pending) != 1 || a.active() != preview || len(a.lang.back) != 1 {
				t.Fatal("first Escape must cancel only the pending jump")
			}
			press(a, tcell.KeyEsc)
		}},
		{"running input", true, func(t *testing.T, a *app) {
			j := simulatedJob(t, a)
			a.view = "User Screen"
			typeText(a, "discard")
			press(a, tcell.KeyCtrlU)
			if len(j.line.input) != 0 {
				t.Fatal("Ctrl+U did not clear program input")
			}
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "draft")
			press(a, tcell.KeyEnter, tcell.KeyCtrlD, tcell.KeyCtrlC)
			a.inputEvent(tcell.NewEventPaste(false))
			if len(j.input) != 0 || j.eof || j.stopping || a.disabled("next") == "" {
				t.Fatal("paste submitted input or invoked a command")
			}
			clickHint(t, a, "Enter Send")
			if len(j.input) != 1 || <-j.input != "draft\n" || a.output != "draft\n" {
				t.Fatal("expected exactly one submission")
			}
			press(a, tcell.KeyEsc)
			if a.job != j || a.editable() {
				t.Fatal("Escape must keep job running")
			}
		}},
		{"paused", true, func(t *testing.T, a *app) {
			j := simulatedJob(t, a)
			a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: a.current().path, Line: 1}}})
			frame := a.bookmark()
			press(a, tcell.KeyCtrlP, tcell.KeyEsc)
			requireHint(t, a, "O Step Over")
			typeText(a, "x")
			if a.paused == nil || a.bookmark() != frame || len(j.commands) != 0 || a.disabled("build") == "" || a.editable() {
				t.Fatal("menu Escape or typing resumed the debugger")
			}
			press(a, tcell.KeyCtrlC)
			a.update(update{done: true})
		}},
		{"stopping", true, func(t *testing.T, a *app) {
			j := simulatedJob(t, a)
			press(a, tcell.KeyCtrlC)
			requireHint(t, a, "Stopping...")
			a.update(update{Event: runner.Event{Started: true, Paused: &debug.Stop{Path: "stale.go", Line: 1}}})
			press(a, "i", "o")
			if a.view != "" || a.navigation != nil || a.paused != nil || len(j.commands) != 0 || a.disabled("stop") == "" {
				t.Fatal("late stop event regained control")
			}
			a.update(update{done: true, prepared: &preparation{choices: []project.Target{{Dir: "obsolete"}}}})
			if a.job != nil || a.status != "Stopped" {
				t.Fatal(screenText(a))
			}
		}},
		{"workspace switch", true, func(t *testing.T, a *app) {
			ctx, cancel := context.WithCancel(t.Context())
			a.switching, a.cancelStartup = true, cancel
			press(a, tcell.KeyCtrlP, "os", tcell.KeyCtrlP)
			clickHint(t, a, "Esc Cancel workspace change")
			if ctx.Err() == nil || !a.switchCanceled {
				t.Fatal("switch was not canceled")
			}
			if err := a.applyStartup(startup{path: "obsolete"}); err != nil || a.status != "Workspace unchanged" {
				t.Fatal(screenText(a), err)
			}
		}},
	}
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		for _, tc := range cases {
			t.Run(fmt.Sprintf("%dx%d/%s", size[0], size[1], tc.name), func(t *testing.T) {
				isolateState(t)
				a := setupWithProgram(t, size[0], size[1])
				a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
				a.lang.inbox = make(chan lsp.State, 1)
				d := a.current()
				d.path = "main.go"
				d.Move(0, 3)
				if tc.selected {
					d.SelectFrom(editor.Position{})
				}
				a.draw()
				s := a.screen.(tcell.SimulationScreen)
				x, y, _ := s.GetCursor()
				before, src, target := a.bookmark(), d.Text(), a.target
				tc.exercise(t, a)
				a.draw()
				cx, cy, shown := s.GetCursor()
				if !a.sourceFocused() || a.exiting || a.batch != nil || a.lang.popup.visible() || !a.highlight ||
					a.current() != d || d.Text() != src || a.bookmark() != before || a.target != target || !shown || cx != x || cy != y {
					t.Fatalf("lost editor state or cursor (%d,%d) after interaction\n%s", x, y, screenText(a))
				}
			})
		}
	}
}

// Exercise the catalog bindings through the actual keyboard and mouse paths.
func invokeCommand(t *testing.T, a *app, id commandID, route string) {
	t.Helper()
	c := commandByID(id)
	switch route {
	case "shortcut":
		if id == "nextWindow" {
			press(a, tcell.KeyCtrlQ, tcell.KeyDown)
			return
		}
		if id == "help" {
			press(a, tcell.KeyCtrlP, "hh")
			return
		}
		a.key(c.keyEvent())
	case "menu":
		for _, m := range menus {
			for _, item := range m.commands {
				if item.id == id {
					press(a, tcell.KeyCtrlP, string(m.mnemonic()))
					typeText(a, string(c.mnemonic))
					return
				}
			}
		}
		t.Fatalf("missing menu for %s", id)
	case "footer":
		label := a.label(c)
		if id == cmdPalette {
			label = "Commands"
		}
		clickHint(t, a, c.shortcut()+" "+label)
	}
}

func TestCommandRoutes(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		for _, route := range []string{"shortcut", "menu", "footer"} {
			ids := []commandID{cmdStepIn, cmdNext, cmdStop, cmdPalette}
			if route != "footer" {
				ids = append(ids, cmdNextWindow, cmdHelp)
			}
			for _, id := range ids {
				t.Run(fmt.Sprintf("%dx%d/%s/%s", size[0], size[1], route, id), func(t *testing.T) {
					isolateState(t)
					checkCommandRoute(t, setupWithProgram(t, size[0], size[1]), id, route)
				})
			}
		}
	}
}

func checkCommandRoute(t *testing.T, a *app, id commandID, route string) {
	a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
	d := a.current()
	d.path = "main.go"
	press(a, tcell.KeyCtrlA)
	before := a.bookmark()
	switch id {
	case cmdPalette:
		invokeCommand(t, a, id, route)
		if a.prompt != promptPalette || a.menu >= 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	case cmdHelp:
		invokeCommand(t, a, id, route)
		if a.view != viewHelp || a.menu >= 0 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
	case "stepIn", "next":
		if route == "menu" {
			invokeCommand(t, a, id, route)
			if a.job != nil || a.status == "" || a.status != a.disabled(id) {
				t.Fatal(screenText(a))
			}
			if a.menu >= 0 {
				press(a, tcell.KeyEsc)
			}
		} else if strings.Contains(footerText(a), commandByID(id).shortcut()+" Step") {
			t.Fatal("idle footer advertises stepping")
		}
		j := simulatedJob(t, a)
		a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: d.path, Line: 1}}})
		invokeCommand(t, a, id, route)
		want := debug.StepInto
		if id == "next" {
			want = debug.StepOver
		}
		if a.paused != nil || a.source != nil || len(j.commands) != 1 || <-j.commands != want {
			t.Fatal("expected one debugger command", want)
		}
		a.update(update{done: true, err: context.Canceled})
	case "stop":
		j := simulatedJob(t, a)
		stops := 0
		j.cancel = func() { stops++ }
		a.view = "User Screen"
		if a.disabled("clipCopy") != "Stop the current job first" {
			t.Fatal("wrong Copy availability")
		}
		invokeCommand(t, a, id, route)
		if stops != 1 || !j.stopping || a.clip.writing != nil || len(j.input) != 0 {
			t.Fatal("expected only Stop")
		}
		a.update(update{done: true})
	case "nextWindow":
		other := newDocument("other.go", "package other")
		a.add(other)
		a.raise(d)
		target := project.NewProgramTarget(writeFixture(t, t.TempDir(), "main.go", d.Text()))
		a.setTarget(target)
		a.lang.inbox = make(chan lsp.State, 1)
		press(a, tcell.KeyCtrlQ, "g")
		request := a.lang.query.ID
		if request == 0 {
			t.Fatal("missing definition request")
		}
		invokeCommand(t, a, id, route)
		a.languageEvent(lsp.Event{ID: request, Path: d.path, Definition: &lsp.Position{}})
		if a.current() != other || a.target != target || a.navigation != nil || other.dirty() || other.Col() != 0 {
			t.Fatal("late definition or repeated switch changed focus", screenText(a))
		}
		press(a, tcell.KeyCtrlQ, tcell.KeyDown)
		if a.target != target {
			t.Fatal("focus changed selected command")
		}
	}
	if a.bookmark() != before || d.dirty() || !a.editable() {
		t.Fatal(screenText(a))
	}
}

func TestCompactOwnership(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	press(a, tcell.KeyCtrlA)
	before := a.bookmark()
	beforeRun, _, found := strings.Cut(footerText(a), "Ctrl+R Run")
	if !found {
		t.Fatal("missing Run before resize")
	}
	runX := uniseg.StringWidth(beforeRun)
	mouse(a, 79, 23, tcell.Button1)
	mouse(a, 55, 18, tcell.Button1)
	if a.draft == nil {
		t.Fatal("resize did not start")
	}
	s := a.screen.(tcell.SimulationScreen)
	// The old Run position is now in the status area.
	s.SetSize(40, 14)
	mouse(a, 1, 13, tcell.Button1)
	mouse(a, 1, 13, tcell.ButtonNone)
	if !a.maximized || a.draft != nil || a.view != "" || a.mouse.drag != nil {
		t.Fatal("gesture transferred to compact footer")
	}
	requireHint(t, a, "Ctrl+P Ctrl+/ Ctrl+R Run")
	click(a, runX, 13)
	if !a.editable() || a.exiting || a.job != nil {
		t.Fatal("stale hint ran")
	}
	s.SetSize(132, 43)
	clickHint(t, a, "Ctrl+/ Commands")
	clickHint(t, a, "Esc Cancel")
	if !a.editable() || a.bookmark() != before {
		t.Fatal(screenText(a))
	}
}

func TestWordFocus(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	right := tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift)
	press(a, tcell.KeyCtrlO)
	press(a, tcell.KeyCtrlQ)
	a.key(right)
	if d.Col() != 0 || a.prompt == "" {
		t.Fatal("open dialog lost focus")
	}
	press(a, tcell.KeyEsc)
	a.lang.popup.items = []lsp.Suggestion{{Label: "example"}}
	press(a, tcell.KeyCtrlQ)
	a.key(right)
	if a.lang.popup.visible() || d.Selection() != "package" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyHome)
	a.lang.preview = newDocument("preview.go", "preview text")
	press(a, tcell.KeyCtrlQ)
	a.key(right)
	if a.lang.preview == nil || a.active().Col() != 7 || a.active().Selected() || d.Col() != 0 {
		t.Fatal("preview lost focus")
	}
	a.lang.preview = nil
	j := simulatedJob(t, a)
	a.view = "User Screen"
	typeText(a, "abc")
	a.key(tcell.NewEventKey(tcell.KeyLeft, 0, 0))
	if j.line.caret != 2 || d.Col() != 0 {
		t.Fatal("program input lost focus")
	}
	a.view = ""
	a.paused = &debug.Stop{Line: 1}
	press(a, tcell.KeyCtrlQ)
	a.key(right)
	if d.Col() != 0 {
		t.Fatal("moved behind unavailable frame")
	}
	a.source = newDocument("frame.go", "frame text")
	press(a, tcell.KeyCtrlQ)
	a.key(right)
	if a.source.Col() != 5 || a.source.Selected() || d.Col() != 0 {
		t.Fatal("paused source lost focus")
	}
}

func TestWordMotionStatus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "one\ntwo")
	a.add(d)
	d.problems = []lsp.Diagnostic{{Message: "unknown two", Range: lsp.Range{Start: lsp.Position{Line: 1}}}}
	d.Move(0, 3)
	a.execute("break")
	press(a, tcell.KeyCtrlQ, tcell.KeyRight)
	if s := screenText(a); d.Row() != 1 || !strings.Contains(s, "unknown two") {
		t.Fatal(s)
	}
	simulatedJob(t, a)
	a.status = "Running"
	press(a, tcell.KeyCtrlQ, tcell.KeyLeft)
	if a.status != "Running" || d.Col() != 0 {
		t.Fatal("word motion lost job status")
	}
}

func TestReadOnlyWordMenu(t *testing.T) {
	isolateState(t)
	for _, mode := range []string{"preview", "paused"} {
		t.Run(mode, func(t *testing.T) {
			a := setup(t, 80, 25)
			d := newDocument("library.go", "one two")
			if mode == "preview" {
				a.lang.preview = d
			} else {
				simulatedJob(t, a)
				a.paused = &debug.Stop{Line: 1}
				a.source = d
			}
			d.Move(0, 3)
			focusSelectNextWord(a)
			for range 2 {
				if row := footerText(a); !strings.Contains(row, "Read only") {
					t.Fatal(row)
				}
				press(a, tcell.KeyEnter)
				if a.menu < 0 || d.Col() != 3 || d.Selected() {
					t.Fatal("disabled selection moved the cursor")
				}
				press(a, tcell.KeyUp)
			}
			press(a, tcell.KeyEnter)
			if d.Col() != 7 || d.Selected() || a.menu >= 0 {
				t.Fatal("Next Word unavailable")
			}
			press(a, tcell.KeyCtrlQ)
			a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModShift))
			if d.Col() != 4 || d.Selected() {
				t.Fatal("shifted shortcut should still move without selecting")
			}
		})
	}
}

func TestDisabledRunPressDuringBuild(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	j.action, j.running = "build", false
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
	a.draw()
	x := a.mouse.listArea.Min.X + 3
	mouse(a, x, 2, tcell.Button1)
	a.update(update{done: true})
	mouse(a, x, 2, tcell.ButtonNone)
	if a.menu != 4 || a.job != nil || a.prompt != "" {
		t.Fatal("release activated Run after Build finished", screenText(a))
	}
}

func TestPausedStopWithTarget(t *testing.T) {
	isolateState(t)
	for w := 40; w <= 80; w++ {
		a := setup(t, w, 25)
		j := simulatedJob(t, a)
		a.paused = &debug.Stop{Line: 1}
		a.source = a.current()
		a.setTarget(project.Target{Root: "/p", Dir: "/p/abcdefghij"})
		row := footerText(a)
		target := "│./abcdefghij"
		if strings.HasPrefix(row, " ") {
			target += " "
		}
		if !strings.Contains(row, "Ctrl+C Stop") || w >= 65 && !strings.HasSuffix(row, target) {
			t.Fatalf("%d columns: %q", w, row)
		}
		clickHint(t, a, "Ctrl+C Stop")
		if !j.stopping {
			t.Fatalf("Stop inactive at %d columns", w)
		}
	}
}

func TestProgramInputFeedbackWithTarget(t *testing.T) {
	isolateState(t)
	for _, w := range []int{80, 40} {
		a := setup(t, w, 25)
		a.setTarget(project.Target{Root: "/p", Dir: "/p/long-command-name"})
		j := simulatedJob(t, a)
		a.view = "User Screen"
		typeText(a, "draft")
		for range cap(j.input) {
			j.input <- "pending"
		}
		check := func(key tcell.Key, want string) {
			t.Helper()
			press(a, key)
			row := footerText(a)
			if string(j.line.input) != "draft" || j.eof {
				t.Fatal("failed input changed the draft or closed stdin")
			}
			if !strings.Contains(row, want) || !strings.Contains(row, "Ctrl+C Stop") {
				t.Errorf("%d columns: want %q and Stop, got %q", w, want, row)
			}
			if w == 80 && !strings.HasSuffix(row, "│./long-command-name ") {
				t.Errorf("missing target in %q", row)
			}
		}
		check(tcell.KeyCtrlD, "Send or clear first")
		check(tcell.KeyEnter, "Input busy, retry")
	}
}

func TestDirectWordArrows(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("words.go", "pkg.π_2(x)")
	a.add(d)
	for _, tc := range []struct {
		key        tcell.Key
		start, end int
		arrow      string
	}{
		{tcell.KeyLeft, 7, 4, "←"},
		{tcell.KeyRight, 4, 7, "→"},
	} {
		for _, shift := range []bool{false, true} {
			mod, selection, binding := tcell.ModCtrl, "", "Ctrl+"+tc.arrow
			if shift {
				mod |= tcell.ModShift
				selection, binding = "π_2", "Ctrl+Shift+"+tc.arrow
			}
			d.Move(0, tc.start)
			a.key(tcell.NewEventKey(tc.key, 0, mod))
			if d.Col() != tc.end || d.Selection() != selection || a.prefix.repeat != single {
				t.Errorf("%s: column %d selection %q repeat %v", binding, d.Col(), d.Selection(), a.prefix.repeat)
			}
			if !strings.Contains(strings.Join(a.helpRows(40), "\n"), binding) {
				t.Errorf("missing %s from compact Keyboard Help", binding)
			}
		}
	}
	press(a, tcell.KeyHome, tcell.KeyCtrlQ, tcell.KeyRight)
	a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModCtrl))
	press(a, tcell.KeyRight)
	if d.Col() != 8 || a.prefix.repeat != single {
		t.Error("direct arrow must end repetition and leave the next arrow character-sized")
	}
	d.Move(0, 0)
	a.lang.preview = newDocument("preview.go", "one two")
	a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModCtrl|tcell.ModShift))
	if a.active().Col() != 3 || a.active().Selected() || d.Col() != 0 {
		t.Error("direct shifted arrow must move only in the preview")
	}
	a.lang.preview = nil
	j := simulatedJob(t, a)
	a.view = "User Screen"
	typeText(a, "abc")
	a.key(tcell.NewEventKey(tcell.KeyLeft, 0, tcell.ModCtrl))
	if j.line.caret != 2 || d.Col() != 0 {
		t.Fatal("direct arrow escaped program input")
	}
}

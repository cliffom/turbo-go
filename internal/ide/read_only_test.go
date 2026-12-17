package ide

import (
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestMissingSourceCommands(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	origin := a.bookmark()
	a.lastFind = search{query: "main", all: true}
	simulatedJob(t, a)
	a.paused = &debug.Stop{Path: "missing.go", Line: 7}
	const frameError = "Cannot open missing.go"
	a.status = frameError
	for _, id := range []commandID{cmdFind, cmdFindNext, cmdFindPrevious, cmdGoToLine, cmdMatchBracket, cmdPalette} {
		c := commandByID(id)
		reason := a.disabled(id)
		if !strings.Contains(reason, "No source") {
			t.Errorf("%s: %q", id, reason)
		}
		for _, seq := range sequences {
			if seq.id == id {
				if _, why := a.resolveSequence(seq); why != reason {
					t.Errorf("%s: %q vs %q", id, why, reason)
				}
				press(a, seq.first, seq.second)
				if a.prefix.notice != reason || a.prefix.repeat != single || a.status != frameError {
					t.Errorf("%s: %q, %q", seq.name(), a.prefix.notice, a.status)
				}
			}
		}
		if c.key != 0 {
			press(a, c.key)
			if a.prefix.notice != reason || a.status != frameError {
				t.Errorf("%s: %q, %q", id, a.prefix.notice, a.status)
			}
		}
		press(a, tcell.KeyCtrlP, "s", string(c.mnemonic), "?")
		if _, help := a.helpTopic(); a.menu < 0 || !strings.Contains(help, reason) {
			t.Fatal(id, help)
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlP)
		if a.status != frameError {
			t.Errorf("%s menu lost frame error: %q", id, a.status)
		}
		if a.prompt != "" || a.bookmark() != origin {
			t.Fatal("navigated launch document")
		}
	}
	press(a, tcell.KeyCtrlQ, "u", tcell.KeyEsc, "i")
	if a.paused != nil || <-a.job.commands != debug.StepInto {
		t.Fatal(screenText(a))
	}
}

func TestNavigationDialogOwner(t *testing.T) {
	isolateState(t)
	for _, key := range []tcell.Key{tcell.KeyCtrlF, tcell.KeyCtrlJ} {
		a := setup(t, 80, 25)
		first := a.current()
		press(a, key, "2")
		other := newDocument("other.go", "one\n2")
		a.add(other)
		press(a, tcell.KeyEnter)
		if a.prompt != "" || other.Row() != 0 || other.dirty() || first.Row() != 0 {
			t.Fatal("stale submission", screenText(a))
		}
		for _, change := range []string{"finish", "pause", "start", "stop", "preview"} {
			if change == "preview" {
				a.lang.preview = newDocument("library.go", "one\n2")
			} else {
				simulatedJob(t, a)
			}
			press(a, key, "2", tcell.KeyCtrlP, "?")
			if a.prompt == "" || a.topic == nil {
				t.Fatal(change, screenText(a))
			}
			switch change {
			case "finish":
				a.job.action = "build"
				a.update(update{done: true})
			case "pause":
				a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: other.path, Line: 1}}})
			case "start":
				a.update(update{Event: runner.Event{Started: true}})
			case "stop":
				press(a, tcell.KeyCtrlC)
				if !a.job.stopping {
					t.Fatal("Stop lost priority")
				}
			case "preview":
				a.lang.preview = newDocument("library.go", "other\n2")
				a.draw()
			}
			if a.prompt != "" || a.topic != nil || a.localNav || other.Row() != 0 || other.dirty() {
				t.Fatal(change, screenText(a))
			}
			a.job, a.paused, a.source, a.view = nil, nil, nil, ""
		}
	}
}

func TestReadOnlyNavigation(t *testing.T) {
	isolateState(t)
	for _, mode := range []string{"preview", "build", "run", "borrowed", "temporary"} {
		t.Run(mode, func(t *testing.T) {
			a := setup(t, 80, 25)
			launch := a.current()
			launch.Insert(strings.Repeat("// draft\n", 50) + "// 東京 ")
			launch.SelectFrom(editor.Position{Row: 50})
			a.target.Dir = "selected"
			launch.ToggleBreakpoint()
			a.setBookmark(3)
			a.draw()
			origin := a.bookmark()
			a.lang.back = []visit{origin}
			a.lastFind = search{query: "draft", all: true}
			d := newDocument("lib.go", "{\nα 東京 東京\n}\n東京\n(")
			switch mode {
			case "preview":
				a.lang.preview = d
			case "build", "run":
				a.add(d)
				d.Insert("// draft\n")
				d.Move(0, 0)
				simulatedJob(t, a).action = commandID(mode)
			case "borrowed", "temporary":
				if mode == "borrowed" {
					a.add(d)
					a.raise(launch)
				}
				simulatedJob(t, a)
				a.paused = &debug.Stop{Line: 1, Path: d.path}
				a.source = d
			}
			d.ToggleBreakpoint()
			before, version, dirty, undo := d.Text(), d.Version(), d.dirty(), d.CanUndo()
			count, current := len(a.windows), a.current()
			row := d.Len() - 4
			if a.disabled("findNext") == "" {
				t.Fatal("inherited editor search")
			}
			for _, id := range []commandID{cmdReplace, cmdFindFiles, cmdFormat, cmdSave, cmdBreak, cmdDuplicate, cmdToggleComment, cmdIndent, cmdDeleteLine, cmdSelectWordLeft, cmdSelectAll, cmdCut, cmdPaste, cmdUndo} {
				if a.disabled(id) == "" {
					t.Errorf("%s enabled", id)
				}
			}
			press(a, tcell.KeyCtrlQ, tcell.KeyCtrlF)
			if a.prompt != "find" {
				t.Fatal(screenText(a))
			}
			chooseScope(a, "s")
			chooseScope(a, "a")
			if a.searchOptions.all || a.searchOptions.selection != nil {
				t.Fatal("scope escaped")
			}
			press(a, "missing", tcell.KeyEnter)
			if !strings.Contains(a.problem, "cannot find") || d.Row() != 0 || len(a.queries) != 0 {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlU)
			a.inputEvent(tcell.NewEventPaste(true))
			press(a, "東京")
			a.inputEvent(tcell.NewEventPaste(false))
			press(a, tcell.KeyEnter)
			check := func(r, c int, repeat repetition) {
				t.Helper()
				if a.active() != d || d.Row() != r || d.Col() != c || d.Selected() || a.prefix.repeat != repeat || a.prompt != "" {
					t.Fatalf("want %d,%d repeat %d, got %d,%d repeat %d\n%s", r, c, repeat, d.Row(), d.Col(), a.prefix.repeat, screenText(a))
				}
			}
			check(row, 2, single)
			press(a, tcell.KeyCtrlL)
			check(row, 5, single)
			press(a, tcell.KeyDown)
			check(row+1, 1, single)
			press(a, tcell.KeyCtrlQ, ".")
			check(row+2, 0, matches)
			press(a, tcell.KeyDown)
			check(row, 2, matches)
			press(a, tcell.KeyUp)
			check(row+2, 0, matches)
			press(a, tcell.KeyEsc, tcell.KeyCtrlQ, ",")
			check(row, 5, matches)
			press(a, tcell.KeyEsc, tcell.KeyCtrlP, "sp")
			check(row, 2, single)
			press(a, tcell.KeyCtrlP, "sn")
			check(row, 5, single)
			press(a, tcell.KeyCtrlQ, tcell.KeyCtrlL)
			for _, bad := range []string{"0", "999", "invalid"} {
				press(a, tcell.KeyCtrlU, bad, tcell.KeyEnter)
				if a.prompt != "goToLine" || a.problem == "" || d.Row() != row || d.Col() != 5 {
					t.Fatal(screenText(a))
				}
			}
			press(a, tcell.KeyEsc, tcell.KeyCtrlP, "sl", strconv.Itoa(row), tcell.KeyEnter)
			check(row-1, 0, single)
			press(a, tcell.KeyCtrlRightSq)
			check(row+1, 0, single)
			press(a, tcell.KeyCtrlQ, "[", tcell.KeyCtrlQ, "]", tcell.KeyCtrlP, "sm")
			check(row-1, 0, single)
			press(a, tcell.KeyCtrlQ, "c", tcell.KeyCtrlRightSq)
			check(row+3, 1, single)
			if !strings.Contains(screenText(a), "No matching") {
				t.Fatal(screenText(a))
			}
			checkSlot(t, a, 3, launch, 51)
			if d.Text() != before || d.Version() != version || d.dirty() != dirty || d.CanUndo() != undo || !d.Marked(1) {
				t.Fatal("navigation changed source")
			}
			if len(a.windows) != count || a.current() != current || a.target.Dir != "selected" || len(a.lang.back) != 1 || a.lang.back[0] != origin {
				t.Fatal("navigation changed workspace or history")
			}
			if !a.lastFind.all || len(a.queries) != 1 || a.queries[0] != "東京" {
				t.Fatal("lost editor scope or query history")
			}
			if a.paused != nil && (a.paused.Line != 1 || a.paused.Path != d.path || !strings.Contains(screenText(a), "▶●")) {
				t.Fatal("execution moved", screenText(a))
			}
			if mode == "preview" {
				press(a, tcell.KeyCtrlF, "i?o", tcell.KeyCtrlP, "??", tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
				if a.prompt != "find" || string(a.input) != "i?o" {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc)
				check(row+3, 1, single)
				press(a, tcell.KeyEsc)
				if a.bookmark() != origin || !launch.Marked(51) || !launch.dirty() {
					t.Fatal("lost launch selection")
				}
				press(a, tcell.KeyCtrlL)
				if launch.Row() != 0 || launch.Col() != 3 {
					t.Fatal("lost editor repeat")
				}
			}
		})
	}
}

func TestReadOnlySearchLifetime(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "α Α αβ\nΑ")
	a.add(d)
	a.lang.preview = newDocument("lib.go", d.Text())
	press(a, tcell.KeyCtrlF, "α", tcell.KeyTab, "cw", tcell.KeyEnter, tcell.KeyCtrlQ, ",")
	if a.active().Row() != 1 || a.prefix.repeat != matches {
		t.Fatal(screenText(a))
	}
	a.lang.preview = newDocument("lib.go", d.Text())
	press(a, tcell.KeyCtrlL)
	if a.prefix.repeat != single || a.active().Row() != 0 || a.disabled("findNext") == "" {
		t.Fatal("search followed replacement preview")
	}
	press(a, tcell.KeyEsc)
	simulatedJob(t, a)
	pause := func() {
		a.update(update{Event: runner.Event{Paused: &debug.Stop{Path: d.path, Line: 1}}})
		if a.source != d || a.disabled("findNext") == "" || a.prefix.repeat != single || a.prompt != "" {
			t.Fatal("new pause inherited navigation", screenText(a))
		}
	}
	pause()
	press(a, tcell.KeyCtrlF, tcell.KeyUp, tcell.KeyEnter, tcell.KeyCtrlQ, ".")
	if d.Col() != 2 || a.prefix.repeat != matches {
		t.Fatal("lost query history or options", screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "u")
	a.draw()
	press(a, tcell.KeyEsc, tcell.KeyCtrlL)
	if d.Row() != 1 || a.prefix.repeat != single {
		t.Fatal("User Screen changed search", screenText(a))
	}
	press(a, tcell.KeyCtrlQ, ",")
	pause()
	press(a, tcell.KeyCtrlJ)
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "2")
	pause()
	a.inputEvent(tcell.NewEventPaste(false))
	if d.Row() != 0 || d.dirty() {
		t.Fatal("paste leaked into new frame")
	}
	for _, action := range []any{"o", tcell.KeyCtrlR} {
		press(a, tcell.KeyCtrlF, "α", tcell.KeyEnter, tcell.KeyCtrlQ, ".", action)
		if a.paused != nil || a.inspection != nil || a.prefix.repeat != single || a.disabled("findNext") == "" {
			t.Fatal("resume retained navigation")
		}
		pause()
	}
	press(a, tcell.KeyCtrlF, "α", tcell.KeyEnter, tcell.KeyCtrlQ, ".", tcell.KeyCtrlC)
	if !a.job.stopping || a.prefix.repeat != single || a.inspection != nil {
		t.Fatal("Stop left search active")
	}
	a.update(update{done: true})
	if a.job != nil || a.disabled("findNext") == "" || d.Row() != 0 || d.Col() != 0 {
		t.Fatal(screenText(a))
	}
}

func TestReadOnlyControls(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	origin := a.bookmark()
	d := newDocument("preview.go", "{\nword word\n}")
	a.lang.preview = d
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}, {80, 25}} {
		a.screen.SetSize(size[0], size[1])
		press(a, tcell.KeyCtrlP, "?")
		_, help := a.helpTopic()
		for _, key := range []string{"Ctrl+F", "Ctrl+L", "Ctrl+J", "Ctrl+]"} {
			if !strings.Contains(help, key) {
				t.Fatal(help)
			}
		}
		press(a, tcell.KeyEsc)
		clickHint(t, a, "Ctrl+F Find")
		if s := screenText(a); !strings.Contains(s, "Current file only") || !strings.Contains(s, "Read only") {
			t.Fatal(s)
		}
		clickModalText(t, a, "All open")
		clickModalText(t, a, "Selected")
		if a.focus != 0 || a.searchOptions.all || a.searchOptions.selection != nil {
			t.Fatal("disabled scope took focus")
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, text := a.helpTopic(); !strings.Contains(text, "All open files are unavailable") {
			t.Fatal(text)
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc, "word", tcell.KeyEnter, tcell.KeyCtrlQ, ".")
		clickHint(t, a, "↑ Previous")
		if d.Col() != 0 || a.prefix.repeat != matches {
			t.Fatal(screenText(a))
		}
		clickHint(t, a, "Esc Finish")
		press(a, tcell.KeyCtrlP, "s")
		clickModalText(t, a, "Go to Line")
		press(a, "1", tcell.KeyEnter, tcell.KeyCtrlP, "s")
		clickModalText(t, a, "Matching Bracket")
		if d.Row() != 2 || a.current() != origin.doc || a.lang.preview != d {
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyEsc)
	simulatedJob(t, a)
	a.paused = &debug.Stop{}
	press(a, tcell.KeyCtrlP, "?")
	if _, help := a.helpTopic(); !strings.Contains(help, "No source") || !strings.Contains(help, "Ctrl+Q, U") {
		t.Fatal(help)
	}
	press(a, tcell.KeyEsc)
	a.source = d
	press(a, tcell.KeyCtrlP, "?")
	if _, help := a.helpTopic(); !strings.Contains(help, "Ctrl+F") || !strings.Contains(help, "execution") {
		t.Fatal(help)
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlF, "io?")
	clickHint(t, a, "Ctrl+C Stop")
	if !a.job.stopping || len(a.job.commands) != 0 || a.prompt != "" || a.current() != origin.doc {
		t.Fatal(screenText(a))
	}
}

func TestBuildSearchEndsWithJob(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	d.Insert("// before after after\n")
	d.Move(0, 21)
	d.SelectFrom(editor.Position{Row: 0, Col: 10})
	press(a, tcell.KeyCtrlF)
	chooseScope(a, "s")
	press(a, "after", tcell.KeyEnter)
	previous := a.lastFind
	if previous.selection == nil {
		t.Fatal("missing editor scope")
	}
	a.job = &job{action: "build"}
	defer func() { a.job = nil }()
	press(a, tcell.KeyCtrlF, "before", tcell.KeyEnter, tcell.KeyCtrlQ, ".")
	if lo, hi, _ := d.Highlight(0); lo != 3 || hi != 9 || a.prefix.repeat != matches {
		t.Fatal(screenText(a))
	}
	a.update(update{done: true})
	if lo, hi, _ := d.Highlight(0); lo != hi || a.prefix.repeat != single || a.lastFind != previous || d.Col() != 3 {
		t.Fatal("stale build search", screenText(a))
	}
	press(a, tcell.KeyCtrlL)
	if d.Col() != 10 || !d.dirty() || !d.CanUndo() {
		t.Fatal(screenText(a))
	}
}

// The terminal can queue input while the event loop processes a job update.
// Create the events before the transition, then deliver them after redraw.
func TestNavigationQueuedInput(t *testing.T) {
	isolateState(t)
	for _, key := range []tcell.Key{tcell.KeyCtrlF, tcell.KeyCtrlJ, tcell.KeyUS} {
		for _, change := range []string{"build", "input", "pause", "stop", "paste", "click"} {
			t.Run(keyName(key)+"/"+change, func(t *testing.T) {
				a := setup(t, 80, 25)
				d := a.current()
				before := d.Text()
				j := simulatedJob(t, a)
				j.running = false
				press(a, key, "2")
				a.draw()
				if a.prompt == "" {
					t.Fatal("missing navigation dialog")
				}
				enter := tcell.NewEventKey(tcell.KeyEnter, 0, 0)
				step := tcell.NewEventKey(tcell.KeyRune, 'i', 0)
				stop := tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)
				paste := tcell.NewEventPaste(true)
				click := tcell.NewEventMouse(10, 3, tcell.Button1, 0)
				switch change {
				case "build", "paste", "click":
					j.action, j.positions = "build", nil
					a.update(update{done: true})
				case "input":
					a.update(update{Event: runner.Event{Started: true}})
				default:
					a.update(update{Event: runner.Event{Paused: &debug.Stop{Line: 1}}})
				}
				a.draw()
				switch change {
				case "pause":
					a.inputEvent(step)
					if len(j.commands) != 0 {
						t.Fatal("queued text stepped debugger")
					}
					press(a, "o")
					if len(j.commands) != 1 || <-j.commands != debug.StepOver {
						t.Fatal("lost fresh step")
					}
				case "stop":
					a.inputEvent(stop)
					if !j.stopping {
						t.Fatal("lost Stop")
					}
				case "click":
					a.inputEvent(click)
					mouse(a, 10, 3, tcell.ButtonNone)
					if d.Row() != 0 || d.Col() != 0 {
						t.Fatal("queued click moved the editor")
					}
				case "paste":
					a.inputEvent(paste)
					for _, r := range "東京" {
						a.inputEvent(tcell.NewEventKey(tcell.KeyRune, r, 0))
					}
					a.inputEvent(tcell.NewEventPaste(false))
				default:
					a.inputEvent(enter)
					if len(j.input) != 0 {
						t.Fatal("queued Enter sent program input")
					}
				}
				if a.prompt != "" || d.Text() != before || d.dirty() || d.CanUndo() {
					t.Fatal("stale dialog input reached source", screenText(a))
				}
				if a.job == nil {
					a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'π', 0))
					if d.Text() != "π"+before {
						t.Fatal("lost fresh typing")
					}
				}
				if change == "input" {
					press(a, "π", tcell.KeyEnter)
					if len(j.input) != 1 || <-j.input != "π\n" {
						t.Fatal("lost fresh program input")
					}
				}
			})
		}
	}
}

func TestNavigationMenuPress(t *testing.T) {
	isolateState(t)
	for _, label := range []string{"Find Next", "Find Previous", "Go to Line", "Matching Bracket"} {
		t.Run(label, func(t *testing.T) {
			a := setup(t, 80, 25)
			other := newDocument("other.go", "hidden")
			a.add(other)
			d := newDocument("main.go", "hidden (hello) (hello)")
			a.add(d)
			press(a, tcell.KeyCtrlF)
			chooseScope(a, "a")
			press(a, "hidden", tcell.KeyEnter)
			j := simulatedJob(t, a)
			j.action, j.running, j.positions = "build", false, nil
			press(a, tcell.KeyCtrlF, "(hello)", tcell.KeyEnter, tcell.KeyCtrlP, "s")
			x, y := modalPosition(t, a, label)
			mouse(a, x, y, tcell.Button1)
			a.update(update{done: true})
			mouse(a, x, y, tcell.ButtonNone)
			if a.menu < 0 || a.prompt != "" || a.current() != d || d.Col() != 7 {
				t.Fatal("release acted on editable search", screenText(a))
			}
			// Two pauses can borrow the same buffer at the same position.
			press(a, tcell.KeyCtrlP)
			simulatedJob(t, a)
			pause := func() {
				a.update(update{Event: runner.Event{Paused: &debug.Stop{Line: 1, Path: d.path}}})
				if a.source != d {
					t.Fatal("expected a borrowed document")
				}
			}
			pause()
			press(a, tcell.KeyCtrlF, "(hello)", tcell.KeyEnter, tcell.KeyCtrlP, "s")
			x, y = modalPosition(t, a, label)
			mouse(a, x, y, tcell.Button1)
			pause()
			mouse(a, x, y, tcell.ButtonNone)
			if a.menu < 0 || a.prompt != "" || d.Col() != 0 {
				t.Fatal("release acted on a different pause", screenText(a))
			}
		})
	}
}

func TestMissingSourceStatusAcrossViews(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	simulatedJob(t, a)
	a.paused = &debug.Stop{Path: "missing.go", Line: 7}
	const reason = "Cannot open missing.go"
	a.status = reason
	for _, key := range []tcell.Key{tcell.KeyCtrlF, tcell.KeyUS} {
		press(a, tcell.KeyCtrlQ, "u", key)
		if !strings.Contains(footerText(a), "Return to source first") {
			t.Error(keyName(key), "missing feedback", screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.status != reason || !strings.Contains(screenText(a), reason) {
			t.Error(keyName(key), "lost frame error", screenText(a))
		}
	}
	press(a, tcell.KeyCtrlR)
	a.update(update{Event: runner.Event{Started: true}})
	for _, key := range []tcell.Key{tcell.KeyCtrlJ, tcell.KeyUS} {
		press(a, tcell.KeyCtrlU, "draft", key)
		if a.status != "Running" || !strings.Contains(footerText(a), "Return to source first") {
			t.Fatal(keyName(key), "lost running status or feedback", screenText(a))
		}
		press(a, "?")
		if string(a.job.line.input) != "draft?" || a.prefix.notice != "" {
			t.Fatal(keyName(key), "feedback interrupted typing")
		}
	}
}

func TestReadOnlyFindDestinationStop(t *testing.T) {
	isolateState(t)
	for _, w := range []int{40, 46, 47, 60, 80, 132} {
		t.Run(strconv.Itoa(w), func(t *testing.T) {
			a := setup(t, w, 14)
			j := simulatedJob(t, a)
			a.paused, a.source = &debug.Stop{Line: 1}, a.current()
			press(a, tcell.KeyCtrlF, "draft", tcell.KeyCtrlP)
			if w < 47 {
				clickHint(t, a, "R ")
				if a.localNav || a.focus != 4 || string(a.input) != "draft" {
					t.Fatal("lost Origin destination", screenText(a))
				}
				press(a, tcell.KeyCtrlP)
			}
			clickHint(t, a, "Ctrl+C Stop")
			if !j.stopping || a.prompt != "" || a.localNav {
				t.Fatal(screenText(a))
			}
		})
	}
}

package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestPrefixCancellation(t *testing.T) {
	a := setupWithProgram(t, 40, 14)
	d := a.current()
	d.ToggleBreakpoint()
	a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
	before, selected := d.Text(), d.Selection()
	if selected == "" {
		t.Fatal("missing selection")
	}
	for _, first := range []tcell.Key{tcell.KeyCtrlQ, tcell.KeyCtrlK} {
		for _, second := range []tcell.Key{first, tcell.KeyEsc, tcell.KeyEnter, tcell.KeyBackspace, tcell.KeyBackspace2, tcell.KeyCtrlB, tcell.KeyF10} {
			press(a, first, second)
			if a.prefix.first != 0 || a.exiting || a.menu >= 0 || a.prompt != "" || d.Text() != before || d.Selection() != selected || !d.Marked(1) {
				t.Fatal(first, second, screenText(a))
			}
		}
		press(a, first, first, first)
		if a.prefix.first != first {
			t.Fatal("third stroke should start another pair")
		}
		typeText(a, "b")
		if !strings.Contains(footerText(a), "Unknown") || d.Selection() != selected {
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyCtrlP, tcell.KeyCtrlK, tcell.KeyCtrlQ)
	if a.menu >= 0 || a.prefix.first != 0 || a.exiting {
		t.Fatal("cross-family key escaped")
	}
}

func TestPrefixHelpAndCommands(t *testing.T) {
	a := setup(t, 40, 14)
	d := a.current()
	before := d.Text()
	press(a, tcell.KeyCtrlK)
	for _, w := range []int{40, 80} {
		a.screen.(tcell.SimulationScreen).SetSize(w, 14)
		row := footerText(a)
		for _, want := range []string{"Ctrl+K, P Live Problems", "I Indent", "?", "Esc"} {
			if !strings.Contains(row, want) {
				t.Fatal(row)
			}
		}
	}
	a.languageEvent(lsp.Event{Ready: true})
	press(a, "?")
	if !strings.Contains(screenText(a), "Ctrl+K, P") {
		t.Fatal(screenText(a))
	}
	press(a, "?", tcell.KeyEsc)
	if a.topic == nil || a.topic.shortcuts {
		t.Fatal("lost family help")
	}
	press(a, tcell.KeyEsc, tcell.KeyTab)
	if d.Text() != "\t"+before || a.topic != nil || a.prefix.first != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlK)
	typeText(a, "I")
	if d.Text() != "\t"+before {
		t.Fatal("uppercase indent")
	}
	press(a, tcell.KeyCtrlQ)
	typeText(a, "Q")
	if a.prompt != "discard" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if d.Text() != "\t"+before || a.exiting {
		t.Fatal("dirty exit cancellation")
	}
}

func TestPrefixViews(t *testing.T) {
	a := setup(t, 80, 25)
	for _, view := range []string{"Messages", "User Screen", "Live Problems"} {
		a.view = view
		a.lang.offset = 2
		press(a, tcell.KeyCtrlK)
		if strings.Contains(footerText(a), "Indent") {
			t.Fatal("editing a hidden document")
		}
		a.lang.offset = 2
		typeText(a, "p")
		if a.view != "Live Problems" || a.lang.offset != 2 {
			t.Fatal(view, screenText(a))
		}
		press(a, tcell.KeyCtrlQ, tcell.KeyEsc)
		if a.view != "Live Problems" {
			t.Fatal("Esc closed underlying view")
		}
	}
	a.view = "Help"
	press(a, tcell.KeyCtrlK)
	if a.prefix.first != 0 {
		t.Fatal("empty family in Help")
	}
	press(a, tcell.KeyCtrlQ)
	if a.prefix.first == 0 {
		t.Fatal("Exit missing in Help")
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	a.lang.preview = newDocument("read.go", "read only")
	press(a, tcell.KeyCtrlK, tcell.KeyTab)
	if a.active().Text() != "read only" || !strings.Contains(footerText(a), "Read only") {
		t.Fatal(screenText(a))
	}
}

func TestPrefixOwnerChanges(t *testing.T) {
	a := setup(t, 80, 25)
	a.lang.query = lsp.Request{ID: 42}
	a.lang.popup.message = "pending"
	press(a, tcell.KeyCtrlK)
	a.languageEvent(lsp.Event{ID: 42, Documentation: "late"})
	if a.lang.query.ID != 0 || a.lang.popup.visible() || a.prefix.first == 0 {
		t.Fatal("popup retained input")
	}
	press(a, "?")
	a.inputEvent(tcell.NewEventFocus(false))
	press(a, tcell.KeyEsc)
	if a.prefix.first != 0 {
		t.Fatal("focus loss revived prefix")
	}
	press(a, tcell.KeyCtrlQ)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "q")
	a.inputEvent(tcell.NewEventPaste(false))
	if a.prefix.first != 0 || !strings.HasPrefix(a.current().Text(), "q") {
		t.Fatal("paste misrouted")
	}
	press(a, tcell.KeyCtrlQ)
	a.add(newDocument("other.go", ""))
	typeText(a, "q")
	if a.current().Text() != "q" || a.prompt != "" {
		t.Fatal("prefix followed document")
	}
	press(a, tcell.KeyCtrlK)
	a.workspacePath = "new"
	typeText(a, "p")
	if a.view != "" || a.prefix.first != 0 {
		t.Fatal("prefix followed workspace")
	}
	press(a, tcell.KeyCtrlQ)
	screenText(a)
	click(a, 4, 3)
	if a.prefix.first != 0 {
		t.Fatal("click retained prefix")
	}
	press(a, tcell.KeyCtrlP, tcell.KeyCtrlK, tcell.KeyCtrlQ)
	if a.menu != 0 || a.prefix.first != 0 {
		t.Fatal("prefix in menu")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlF, tcell.KeyCtrlQ, tcell.KeyCtrlK)
	if a.prompt != "find" || a.prefix.first != 0 {
		t.Fatal("prefix in dialog")
	}
}

func TestPrefixJob(t *testing.T) {
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	press(a, tcell.KeyCtrlQ)
	a.update(update{Event: runner.Event{Started: true}})
	if a.prefix.first != 0 {
		t.Fatal("pending Exit reached User Screen")
	}
	a.view = ""
	a.paused = &debug.Stop{}
	press(a, tcell.KeyCtrlK)
	if strings.Contains(footerText(a), "Indent") {
		t.Fatal("no source")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, "?")
	if a.topic == nil || a.topic.family != tcell.KeyCtrlQ {
		t.Fatal("missing prefix help while paused")
	}
	press(a, tcell.KeyCtrlC)
	if a.topic != nil || a.prefix.first != 0 || !j.stopping {
		t.Fatal("Stop lost to Help")
	}
}

func TestPrefixMouseAndDiscovery(t *testing.T) {
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlK)
	clickHint(t, a, "P Live Problems")
	if a.view != "Live Problems" || a.prefix.first != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ)
	clickHint(t, a, "?")
	if a.topic == nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	clickHint(t, a, "Esc")
	if a.prefix.first != 0 || a.exiting {
		t.Fatal(screenText(a))
	}
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlC)
	if a.discovery != nil || a.prefix.first != 0 {
		t.Fatal("discovery did not stop")
	}
}

func TestPrefixFrameChanges(t *testing.T) {
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	press(a, tcell.KeyCtrlQ, "?")
	a.paused = &debug.Stop{}
	a.source = newDocument("debug.go", "package main")
	press(a, tcell.KeyEsc)
	if a.prefix.first != 0 {
		t.Fatal("restored a stale prefix on pause")
	}
	press(a, tcell.KeyCtrlQ)
	a.execute("next")
	if a.prefix.first != 0 || len(j.commands) != 1 {
		t.Fatal("pending prefix survived stepping")
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyCtrlC)
	if !j.stopping || a.prefix.first != 0 {
		t.Fatal("pending prefix intercepted stop")
	}
}

type focusScreen struct {
	tcell.SimulationScreen
	enabled bool
}

func (s *focusScreen) EnableFocus() { s.enabled = true }

func TestPrefixKeyboardOnlyFocus(t *testing.T) {
	a := setup(t, 80, 25)
	s := &focusScreen{SimulationScreen: a.screen.(tcell.SimulationScreen)}
	a.screen = s
	a.enableMouse(true)
	if !s.enabled || !a.mouse.disabled {
		t.Fatal("--no-mouse must keep focus reporting enabled")
	}
	press(a, tcell.KeyCtrlQ)
	a.inputEvent(tcell.NewEventFocus(false))
	typeText(a, "q")
	if a.exiting || !strings.HasPrefix(a.current().Text(), "q") {
		t.Fatal("focus loss did not cancel Exit")
	}
}

func TestPrefixStartupFocus(t *testing.T) {
	a := setup(t, 80, 25)
	a.loading = true
	a.inputEvent(tcell.NewEventKey(tcell.KeyCtrlQ, 0, 0))
	a.inputEvent(tcell.NewEventFocus(false))
	a.inputEvent(tcell.NewEventFocus(true))
	a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'q', 0))
	a.stopStartup()
	a.replay()
	if a.exiting || !strings.HasPrefix(a.current().Text(), "q") {
		t.Fatal("queued Exit survived focus loss")
	}
}

func TestPrefixNoticeJobTransition(t *testing.T) {
	a := setup(t, 40, 14)
	j := simulatedJob(t, a)
	j.running = false
	press(a, tcell.KeyCtrlK)
	requireHint(t, a, "unavailable")
	a.update(update{Event: runner.Event{Started: true}})
	requireHint(t, a, "Enter Send")
	clickHint(t, a, "Ctrl+C Stop")
	if !j.stopping {
		t.Fatal("Stop control was not restored")
	}
}

func TestTerminalEditingPrefixes(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	before := d.Text()
	press(a, tcell.KeyCtrlK)
	typeText(a, "t")
	if !d.Marked(1) {
		t.Fatal("missing breakpoint")
	}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlT)
	if d.Marked(1) || a.prompt != "" {
		t.Fatal("held Ctrl opened Quick Open or failed to clear")
	}
	press(a, tcell.KeyCtrlK, tcell.KeyEnter)
	if d.Text() != before || a.lang.query.ID != 0 || a.prefix.notice != "" || a.status == "Go language tools unavailable" {
		t.Fatal("Enter escaped the prefix")
	}
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlM)
	if a.prefix.notice != "gopls unavailable" {
		t.Fatal("missing language server check")
	}
	press(a, tcell.KeyCtrlT)
	if a.prompt != "quick" {
		t.Fatal("lost standalone Quick Open")
	}
}

func TestFindNextAndMessages(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	d := newDocument("test.go", "x x x")
	a.add(d)
	a.messages("last build")
	press(a, tcell.KeyEsc, tcell.KeyCtrlL)
	if a.view != "" || a.status != "Use Find first" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "c", tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	if a.view != "Messages" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	press(a, tcell.KeyCtrlP, "c")
	typeText(a, "m")
	if a.view != "Messages" {
		t.Fatal("Ctrl+P, C, M lost Messages")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlF)
	typeText(a, "x")
	press(a, tcell.KeyEnter)
	for _, step := range []struct {
		key tcell.Key
		col int
	}{{tcell.KeyCtrlL, 2}, {tcell.KeyCtrlL, 4}, {tcell.KeyCtrlL, 0}} {
		press(a, step.key)
		if a.view != "" || d.Col() != step.col {
			t.Fatal(screenText(a))
		}
	}
	simulatedJob(t, a)
	a.status = "Running"
	press(a, tcell.KeyCtrlL)
	if d.Col() != 0 || a.view != "" || a.status != "Running" || a.prefix.notice != "Use Find first" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlF, "x", tcell.KeyEnter, tcell.KeyCtrlL)
	if d.Col() != 2 || a.view != "" || a.prefix.repeat != single || a.job.stopping || a.status != "Running" || a.prefix.notice != "" {
		t.Fatal(screenText(a))
	}
}

func TestPrefixPopupOwnership(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	a.syncLanguage()
	before := a.current().Text()
	for _, p := range []popup{
		{items: []lsp.Suggestion{{Label: "late"}}},
		{docPage: docPage{doc: "documentation"}},
		{details: true, docPage: docPage{doc: "diagnostic"}},
	} {
		for _, first := range []tcell.Key{tcell.KeyCtrlQ, tcell.KeyCtrlK, tcell.KeyCtrlP} {
			press(a, tcell.KeyCtrlSpace)
			old := a.lang.query.ID
			a.lang.popup = p
			press(a, first)
			if first == tcell.KeyCtrlP {
				press(a, tcell.KeyHome)
			}
			if a.lang.popup.visible() || a.lang.query.ID != 0 {
				t.Fatal("popup survived", first)
			}
			switch first {
			case tcell.KeyCtrlQ:
				typeText(a, "b")
				if !strings.Contains(a.prefix.notice, "Unknown") {
					t.Fatal("lost second stroke")
				}
			case tcell.KeyCtrlK:
				typeText(a, "m")
				if a.lang.query.ID != old+1 || a.lang.query.Method != "completion" {
					t.Fatal(a.lang.query)
				}
			default:
				if a.menu < 0 || a.item != headingOnly {
					t.Fatal("menu not focused")
				}
			}
			a.languageEvent(lsp.Event{ID: old, Documentation: "late"})
			if a.lang.popup.visible() || a.current().Text() != before {
				t.Fatal("stale popup or source edit")
			}
			if first != tcell.KeyCtrlQ {
				press(a, tcell.KeyEsc)
			}
		}
	}
}

func TestEditingPrefixAvailability(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.lang.inbox = make(chan lsp.State, 1)
	d := a.current()
	before := d.Text()
	check := func() {
		t.Helper()
		for _, key := range []tcell.Key{tcell.KeyCtrlT, tcell.KeyCtrlM} {
			press(a, tcell.KeyCtrlK)
			if row := footerText(a); strings.Contains(row, "Breakpoint") || strings.Contains(row, "Complete") {
				t.Fatal(row)
			}
			press(a, key)
			if d.Marked(1) || a.active().Marked(1) || a.lang.query.ID != 0 || d.Text() != before || a.prompt != "" {
				t.Fatal(screenText(a))
			}
		}
	}
	for _, view := range []string{"Messages", "Live Problems", "User Screen"} {
		a.view = view
		check()
		if a.view != view {
			t.Fatal("command changed view")
		}
	}
	a.view = ""
	a.lang.preview = newDocument("lib.go", "package lib")
	check()
	a.lang.preview = nil
	simulatedJob(t, a)
	check()
	a.paused = &debug.Stop{}
	a.source = newDocument("frame.go", "package main")
	check()
}

func TestTerminalShortcutHelp(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}} {
		a := setup(t, size[0], size[1])
		a.lang.inbox = make(chan lsp.State, 1)
		help := strings.Join(a.helpRows(size[0]), "\n")
		for _, key := range []string{"Ctrl+K, T", "Ctrl+K, M", "Ctrl+L", "Ctrl+P, C, M", "Ctrl+P, O, G"} {
			if !strings.Contains(help, key) {
				t.Errorf("missing %s at %d", key, size[0])
			}
		}
		press(a, tcell.KeyCtrlK)
		if size[0] == 80 {
			for _, hint := range []string{"T Breakpoint", "M Complete", "? More", "Esc Cancel"} {
				requireHint(t, a, hint)
			}
		}
		press(a, "?")
		if s := screenText(a); !strings.Contains(s, "Ctrl+K, T") || !strings.Contains(s, "Ctrl+K, M") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEsc, tcell.KeyCtrlT)
		if !a.current().Marked(1) {
			t.Fatal("lost prefix after help")
		}
	}
}

func TestPrefixHelpAvailability(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.lang.preview = newDocument("preview.go", "one two")
	press(a, tcell.KeyCtrlQ, "?")
	_, guide := a.helpTopic()
	if !strings.Contains(guide, "Shift+→  Next Word\n") || !strings.Contains(guide, "Shift+←  Previous Word\n") || strings.Contains(guide, "Shift to select") {
		t.Error("read-only guide should describe movement without selection")
	}
	press(a, tcell.KeyEsc)
	a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
	if a.active().Col() != 3 || a.active().Selected() {
		t.Fatal("read-only shortcut disagrees with help")
	}
	press(a, tcell.KeyEsc)
	a.lang.preview = nil
	simulatedJob(t, a)
	a.paused = &debug.Stop{}
	press(a, tcell.KeyCtrlQ, "?")
	_, guide = a.helpTopic()
	if strings.Contains(guide, "Only Exit") || !strings.Contains(guide, "U  User Screen\n") || !strings.Contains(guide, "Q  Exit\n") {
		t.Error("guide must offer both Exit and User Screen without source")
	}
	press(a, tcell.KeyEsc, "u")
	if a.view != "User Screen" {
		t.Fatal("User Screen unavailable from missing frame")
	}
}

func TestUserScreenInputHelp(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	a.view = "User Screen"
	press(a, "draft", tcell.KeyCtrlP, "?")
	_, help := a.helpTopic()
	if !strings.Contains(help, "Enter sends") || !strings.Contains(help, "Ctrl+D") {
		t.Fatal(help)
	}
	press(a, tcell.KeyEsc, tcell.KeyEnter, tcell.KeyCtrlD, tcell.KeyCtrlP, "?")
	_, help = a.helpTopic()
	if !j.eof || strings.Contains(help, "Ctrl+D") || strings.Contains(help, "Enter sends") || !strings.Contains(help, "Enter") {
		t.Fatal(help)
	}
	press(a, tcell.KeyEsc, tcell.KeyEnter)
	if a.view != "" || len(j.input) != 1 || <-j.input != "draft\n" {
		t.Fatal("output-only Enter must return without sending input")
	}
}

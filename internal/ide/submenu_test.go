package ide

import (
	"context"
	"slices"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestMenuQueuedInput(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := simulatedJob(t, a)
	j.action, j.running = "build", false
	press(a, tcell.KeyCtrlP, "e", tcell.KeyEnd)
	queued := tcell.NewEventKey(tcell.KeyRune, 'd', 0)
	a.update(update{done: true})
	a.draw()
	a.inputEvent(queued)
	if a.menu != 1 || a.current().dirty() {
		t.Fatal("queued Duplicate applied after build")
	}
	press(a, "d")
	if !a.current().dirty() || a.menu != -1 {
		t.Fatal("fresh Duplicate unavailable")
	}
}

// Move real commands instead of duplicating their IDs, keys or effects.
// Only the test binary has this version of the catalog.
func submenuFixture(t *testing.T, heading string) {
	t.Helper()
	original := menus
	t.Cleanup(func() { menus = original })
	menus = slices.Clone(menus)
	var children []command
	for _, id := range []commandID{cmdFind, cmdFindNext, cmdFindPrevious, cmdReplace, cmdFindFiles, cmdGoToLine, cmdMatchBracket, cmdDefinition, cmdToggleComment, cmdJumpBookmark, cmdBreak, cmdColors} {
		children = append(children, commandByID(id))
	}
	for i, m := range menus {
		menus[i].commands = slices.DeleteFunc(slices.Clone(m.commands), func(c command) bool { return slices.Contains(children, c) })
		if m.name == heading {
			menus[i].commands = append(menus[i].commands, submenu("T&ools", children...))
		}
	}
}

func TestSubmenuKeys(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	before := a.bookmark()
	for _, open := range []any{tcell.KeyEnter, tcell.KeyRight, "O"} {
		press(a, tcell.KeyCtrlP, "e", tcell.KeyEnd)
		a.draw()
		parent := a.menuPosition
		if parent.offset == 0 {
			t.Fatal("fixture needs a scrolled parent")
		}
		press(a, open)
		if a.activeMenu().name != "Tools" || a.item != 0 {
			t.Fatal("opening", open)
		}
		press(a, "uhπ", tcell.KeyRight)
		if a.item != 0 || a.menu != 1 || a.menuParent == nil || a.current().dirty() {
			t.Fatal("child leaked input")
		}
		press(a, tcell.KeyUp)
		if a.item != a.menuSize()-1 {
			t.Fatal("wrap up")
		}
		press(a, tcell.KeyDown)
		if a.item != 0 {
			t.Fatal("wrap down")
		}
		press(a, tcell.KeyEnd, tcell.KeyHome, tcell.KeyDown, tcell.KeyEnter, "n")
		if a.item != 1 || a.menuParent == nil || a.status != "Use Find first" {
			t.Fatal("disabled command", a.status)
		}
		press(a, tcell.KeyLeft)
		if a.menuParent != nil || a.menuPosition != parent {
			t.Fatal("Left lost parent")
		}
		press(a, "o", tcell.KeyEnd, tcell.KeyEsc)
		if a.menuParent != nil || a.menuPosition != parent {
			t.Fatal("Esc lost parent")
		}
		press(a, tcell.KeyEsc)
		if a.menu != 1 || a.item != headingOnly {
			t.Fatal("missing heading")
		}
		press(a, tcell.KeyEsc)
		if !a.editable() || a.bookmark() != before {
			t.Fatal("lost focus")
		}
	}
	press(a, tcell.KeyCtrlP, "e", tcell.KeyRight)
	if a.menu != 2 || a.item != 0 {
		t.Fatal("next heading")
	}
	press(a, tcell.KeyLeft, "of")
	if a.prompt != "find" || a.menu != -1 || a.menuParent != nil {
		t.Fatal("F should open Find")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "eo", tcell.KeyEnter)
	if a.prompt != "find" {
		t.Fatal("Enter should open Find")
	}
	press(a, tcell.KeyEsc)
	for _, route := range []string{"", "e", "eo"} {
		press(a, tcell.KeyCtrlP, route, tcell.KeyCtrlP)
		if !a.editable() || a.menuParent != nil {
			t.Fatal("Ctrl+P", route)
		}
	}
}

func TestSubmenuCatalog(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 80, 25)
	for _, tc := range []struct {
		id         commandID
		key, route string
	}{
		{"find", "Ctrl+F", "F"}, {"break", "Ctrl+K, T", "B"}, {"colors", "", "S"},
	} {
		c := commandByID(tc.id)
		if a.menuShortcut(c) != tc.key || c.menuKeys() != "Ctrl+P, E, O, "+tc.route {
			t.Fatal(c)
		}
	}
	press(a, tcell.KeyCtrlF)
	if a.prompt != "find" {
		t.Fatal("missing direct shortcut")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlK, "t")
	if !a.current().Marked(1) {
		t.Fatal("missing prefix shortcut")
	}
	press(a, tcell.KeyCtrlP, "eos")
	if a.highlight || a.menu >= 0 {
		t.Fatal("menu-only command")
	}
}

func TestSubmenuOwnership(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	d := a.current()
	d.path = "main.go"
	original := d.Text()
	a.setTarget(project.Target{Dir: "/example", Root: "/example"})
	target := a.target
	press(a, "π", tcell.KeyCtrlK, "t", tcell.KeyCtrlK, "1", tcell.KeyCtrlA)
	a.draw()
	before, selection := a.bookmark(), d.Selection()
	paste := func() {
		a.inputEvent(tcell.NewEventPaste(true))
		press(a, "fsπ", tcell.KeyEnter)
		a.inputEvent(tcell.NewEventPaste(false))
	}
	press(a, tcell.KeyCtrlP, "eo", tcell.KeyCtrlQ, tcell.KeyCtrlK)
	paste()
	if a.menuParent == nil || a.item != 0 || a.prefix.first != 0 || !a.highlight {
		t.Fatal("paste or prefix reached child")
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if doc, line := a.bookmarkLocation(1); doc != d || line != 1 || !d.Marked(1) || a.target != target || a.bookmark() != before || selection == "" || d.Selection() != selection {
		t.Fatal("lost editor state")
	}
	press(a, tcell.KeyCtrlZ)
	if d.Text() != original || d.CanUndo() {
		t.Fatal("undo changed")
	}
	j := simulatedJob(t, a)
	a.view = "User Screen"
	press(a, "πdraft", tcell.KeyCtrlP, "eo")
	paste()
	press(a, tcell.KeyCtrlP)
	if !a.acceptingInput() || string(j.line.input) != "πdraft" || len(j.input) != 0 {
		t.Fatal("draft changed")
	}
	press(a, tcell.KeyCtrlP, "eo")
	letter := tcell.NewEventKey(tcell.KeyRune, 'f', 0)
	stop := tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)
	a.update(update{Event: runner.Event{Paused: &debug.Stop{Line: 1, Path: d.path}}})
	a.inputEvent(letter)
	if a.prompt != "" || a.menuParent == nil {
		t.Fatal("queued key reached new pause")
	}
	press(a, "u")
	if a.item != 0 {
		t.Fatal("unmatched child letter moved selection")
	}
	a.inputEvent(stop)
	if !j.stopping || a.menu >= 0 || a.menuParent != nil {
		t.Fatal("queued Stop lost priority")
	}
}

func TestSubmenuDiscovery(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	cancelled := false
	a.discovery = make(chan discovery)
	a.cancelDiscovery = func() { cancelled = true }
	press(a, tcell.KeyCtrlP, "eo", tcell.KeyCtrlC)
	if !cancelled || a.menu >= 0 || a.discovery != nil {
		t.Fatal("discovery not stopped")
	}
}

func TestSubmenuHelp(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "e", tcell.KeyEnd)
	requireHint(t, a, "Enter Open")
	press(a, "?")
	if _, body := a.helpTopic(); !strings.Contains(body, "Edit → Tools") || !strings.Contains(body, "Ctrl+P, E, O") || !strings.Contains(body, "Right") {
		t.Fatal(body)
	}
	press(a, tcell.KeyEsc, tcell.KeyEnter, tcell.KeyDown, "?")
	if _, body := a.helpTopic(); !strings.Contains(body, "Edit → Tools → Find Next") || !strings.Contains(body, "Ctrl+P, E, O, N") || !strings.Contains(body, "Use Find first") || !strings.Contains(body, "Ctrl+L") {
		t.Fatal(body)
	}
	press(a, tcell.KeyEsc, tcell.KeyEnd)
	before := screenText(a)
	press(a, "??", tcell.KeyTab, tcell.KeyDown, tcell.KeyEnter)
	for _, w := range []int{40, 58, 80, 132, 40} {
		a.screen.SetSize(w, 14)
		a.draw()
		rows := a.shortcutRows(w)
		for _, row := range rows {
			if widthOf(row) > overlayWidth(w)-4 {
				t.Fatal(w, row)
			}
		}
		for _, want := range []string{"Ctrl+P, E, O, S", "Ctrl+K, T", "Ctrl+Q, G", "Tools ►", "Left or Esc"} {
			if !strings.Contains(strings.Join(rows, "\n"), want) {
				t.Fatal(w, want)
			}
		}
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if after := screenText(a); a.topic != nil || after != before {
		t.Fatal(after)
	}
}

func TestSubmenuMissingSource(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 40, 14)
	j := simulatedJob(t, a)
	a.paused = &debug.Stop{Line: 1, Path: "missing.go"}
	press(a, tcell.KeyCtrlP, "eof?")
	if _, body := a.helpTopic(); !strings.Contains(body, "No source for this frame") {
		t.Fatal(body)
	}
	for w := 40; w <= 132; w++ {
		a.screen.SetSize(w, 14)
		requireHint(t, a, "Ctrl+C Stop")
	}
	press(a, tcell.KeyEsc)
	for w := 132; w >= 40; w-- {
		a.screen.SetSize(w, 14)
		requireHint(t, a, "Ctrl+C Stop")
	}
	press(a, "io")
	if len(j.commands) != 0 || a.paused == nil {
		t.Fatal("stepped through child")
	}
	press(a, "??")
	clickHint(t, a, "Ctrl+C Stop")
	if !j.stopping || a.topic != nil || a.menu >= 0 {
		t.Fatal("Stop lost priority")
	}
}

func TestSubmenuQueuedStop(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setupWithProgram(t, 40, 14)
	a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlP, "eo")
	stop := tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)
	a.discovered(discovery{})
	a.draw()
	a.inputEvent(stop)
	if a.clip.text != "" || a.menuParent == nil {
		t.Fatal("queued Stop became Copy")
	}
}

func TestSubmenuQueuedResize(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "eo")
	a.draw()
	down := tcell.NewEventMouse(8, 2, tcell.Button1, 0)
	up := tcell.NewEventMouse(8, 2, 0, 0)
	a.screen.SetSize(40, 14)
	a.draw()
	a.inputEvent(down)
	a.draw()
	a.inputEvent(up)
	if a.prompt != "" || a.menuParent == nil {
		t.Fatal("queued parent click activated compact Find")
	}
	mouse(a, 8, 2, tcell.Button1)
	up = tcell.NewEventMouse(8, 2, 0, 0)
	a.screen.SetSize(80, 25)
	a.draw()
	a.inputEvent(up)
	a.screen.SetSize(40, 14)
	click(a, 8, 2)
	if a.prompt != "find" {
		t.Fatal("lost a fresh click")
	}
}

func TestHiddenSubmenuKeys(t *testing.T) {
	isolateState(t)
	submenuFixture(t, "Edit")
	a := setupWithProgram(t, 40, 14)
	a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlP, "eo")
	a.screen.SetSize(39, 13)
	a.draw()
	press(a, tcell.KeyCtrlC)
	if a.clip.text != "" || a.menuParent == nil {
		t.Fatal("hidden menu let Ctrl+C copy")
	}
	press(a, tcell.KeyCtrlP)
	if a.menu >= 0 {
		t.Fatal("Ctrl+P failed to dismiss menus")
	}
}

func TestMenuDiscoveryInput(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlP, "e")
	dismiss := tcell.NewEventKey(tcell.KeyCtrlP, 0, 0)
	a.draw()
	a.discovered(discovery{})
	a.draw()
	a.inputEvent(dismiss)
	press(a, "d")
	if a.current().Text() != "d" {
		t.Fatal("discovery swallowed Ctrl+P", a.current().Text())
	}
}

func TestMenuDiscoveryPress(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlP, "s")
	x, y := modalPosition(t, a, "Find…")
	mouse(a, x, y, tcell.Button1)
	a.discovered(discovery{})
	mouse(a, x, y, 0)
	if a.prompt != "find" {
		t.Fatal("discovery cancelled a stable press")
	}
}

func TestMenuStopBoundary(t *testing.T) {
	isolateState(t)
	for _, owner := range []string{"discovery", "build"} {
		t.Run(owner, func(t *testing.T) {
			a := setupWithProgram(t, 80, 25)
			a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
			press(a, tcell.KeyCtrlA)
			if owner == "build" {
				j := simulatedJob(t, a)
				j.action, j.running = "build", false
			} else {
				a.discovery = make(chan discovery)
			}
			press(a, tcell.KeyCtrlP, "e")
			var stop *tcell.EventKey
			// Freeze the clock so Stop and completion share a timestamp.
			synctest.Test(t, func(t *testing.T) {
				stop = tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)
				if owner == "build" {
					a.update(update{done: true})
				} else {
					a.discovered(discovery{})
				}
			})
			a.draw()
			a.inputEvent(stop)
			if a.clip.text != "" || a.menu < 0 {
				t.Fatal("Stop at the ownership boundary became Copy")
			}
			press(a, tcell.KeyCtrlC)
			if a.clip.text != a.current().Text() || a.menu >= 0 {
				t.Fatal("fresh Copy lost")
			}
		})
	}
}

func TestMenuDiscoveryActions(t *testing.T) {
	isolateState(t)
	for _, route := range []string{"Enter", "mnemonic", "row", "footer"} {
		t.Run(route, func(t *testing.T) {
			a := setupWithProgram(t, 80, 25)
			a.clip.access = func(context.Context, *string) (string, error) { return "", nil }
			a.discovery = make(chan discovery)
			press(a, tcell.KeyCtrlA, tcell.KeyCtrlP, "e", tcell.KeyDown, tcell.KeyDown, tcell.KeyDown)
			x, y := modalPosition(t, a, "Copy")
			var queued []tcell.Event
			switch route {
			case "Enter":
				queued = append(queued, tcell.NewEventKey(tcell.KeyEnter, 0, 0))
			case "mnemonic":
				queued = append(queued, tcell.NewEventKey(tcell.KeyRune, 'c', 0))
			default:
				if route == "footer" {
					x, y = modalPosition(t, a, "Ctrl+C Stop")
				}
				queued = append(queued, tcell.NewEventMouse(x, y, tcell.Button1, 0), tcell.NewEventMouse(x, y, 0, 0))
			}
			a.discovered(discovery{})
			for _, e := range queued {
				a.draw()
				a.inputEvent(e)
			}
			if a.clip.text != "" || a.menu < 0 || a.topic != nil {
				t.Fatal("stale discovery action", screenText(a))
			}
			press(a, tcell.KeyEnter)
			if a.clip.text != a.current().Text() {
				t.Fatal("fresh Copy lost")
			}
		})
	}
}

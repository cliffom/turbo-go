package ide

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestMenuBarLevels(t *testing.T) {
	a := setup(t, 40, 14)
	a.lang.popup.items = []lsp.Suggestion{{Label: "late"}}
	a.lang.query = lsp.Request{ID: 42}
	before := a.bookmark()
	for i, m := range menus {
		press(a, tcell.KeyCtrlP)
		a.languageEvent(lsp.Event{ID: 42, Documentation: "late"})
		if a.menu != 0 || a.item != -1 || a.lang.popup.visible() != (i == 0) || a.lang.query.ID != 0 {
			t.Fatal(screenText(a))
		}
		requireHint(t, a, "File")
		typeText(a, string(m.mnemonic()))
		if a.lang.popup.visible() || a.menu != i || a.item != 0 {
			t.Fatal(m.name, screenText(a))
		}
		press(a, tcell.KeyEsc)
		requireHint(t, a, m.name)
		press(a, "?")
		if !strings.Contains(screenText(a), "Menu bar") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if a.menu != i || a.item != -1 {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if !a.editable() || a.bookmark() != before {
			t.Fatal("menu changed source focus")
		}
	}
	press(a, tcell.KeyCtrlP, tcell.KeyLeft)
	requireHint(t, a, "Help")
	press(a, tcell.KeyRight, tcell.KeyEnd, tcell.KeyUp)
	if a.menu != len(menus)-1 || a.item != a.menuSize()-1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyHome, tcell.KeyDown)
	typeText(a, "h")
	if a.menu != 0 || a.item != 0 {
		t.Fatal("File H escaped to Help")
	}
	press(a, tcell.KeyCtrlP)
	if !a.editable() {
		t.Fatal("toggle did not dismiss dropdown")
	}
}

func TestMenuUnderlines(t *testing.T) {
	a := setup(t, 80, 25)
	for _, tc := range []struct {
		id            commandID
		route, marked string
	}{
		{"saveAs", "F, A", "Save &As"},
		{"saveAll", "F, L", "Save A&ll"},
		{"copy", "F, C", "Save a &Copy"},
		{"reload", "F, D", "Reload from &Disk"},
		{"duplicate", "E, D", "&Duplicate"},
		{"unindent", "E, N", "U&nindent"},
		{"toggleComment", "E, O", "T&oggle Comment"},
		{"wordRight", "E, W", "Next &Word"},
		{"findNext", "S, N", "Find &Next"},
		{"packageSymbols", "B, P", "&Package Symbols"},
		{"workspaceSymbols", "B, W", "&Workspace Symbols"},
		{"references", "B, R", "Find &References"},
		{"referenceResults", "B, L", "Reference Resu&lts"},
		{"target", "C, T", "Select &Target"},
		{"arguments", "R, A", "&Arguments"},
		{"buildAs", "C, A", "Build &As"},
		{"closeAll", "W, O", "Cl&ose All"},
		{"break", "D, B", "Toggle &Breakpoint"},
		{"break", "D, B", "Clear &Breakpoint"},
	} {
		c := commandByID(tc.id)
		if c.menuKeys() != "Ctrl+P, "+tc.route {
			t.Fatal(tc.id, c.menuKeys())
		}
		press(a, tcell.KeyCtrlP)
		typeText(a, tc.route[:1])
		label := strings.ReplaceAll(tc.marked, "&", "")
		index := slices.IndexFunc(menus[a.menu].commands, func(entry command) bool { return entry.id == c.id })
		if index < 0 {
			t.Fatal(tc.id)
		}
		for _, active := range []int{(index + 1) % a.menuSize(), index} {
			a.item = active
			rows := strings.Split(screenText(a), "\n")
			y := 2 + slices.Index(a.mouse.menuRows, index)
			before, _, ok := strings.Cut(rows[y], label)
			if !ok {
				t.Fatal(tc.marked, rows[y])
			}
			for offset := range label {
				_, style, _ := a.screen.Get(widthOf(before)+offset, y)
				_, _, attrs := style.Decompose()
				if (attrs&tcell.AttrUnderline != 0) != (offset == strings.IndexByte(tc.marked, '&')) {
					t.Fatal(tc.marked, active, rows[y])
				}
			}
		}
		press(a, tcell.KeyCtrlP)
		if c.id == "break" {
			a.current().ToggleBreakpoint()
		}
	}
}

func TestMenuBarRoutes(t *testing.T) {
	a := setup(t, 80, 25)
	d := newDocument("", "\tone two")
	a.add(d)
	press(a, tcell.KeyCtrlP)
	typeText(a, "ejb")
	if a.menu != 1 || d.dirty() {
		t.Fatal("Edit accepted an unassigned letter")
	}
	typeText(a, "d")
	if d.Text() != "\tone two\n\tone two" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlP)
	typeText(a, "en")
	if d.Text() != "one two" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "ew")
	if d.Col() != 3 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "db")
	if !d.Marked(1) {
		t.Fatal("missing breakpoint")
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "sl")
	if a.prompt != "goToLine" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP)
	typeText(a, "hh")
	if a.view != "Help" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	j := simulatedJob(t, a)
	a.view = "User Screen"
	typeText(a, "draft")
	press(a, tcell.KeyCtrlP)
	typeText(a, "f")
	press(a, tcell.KeyEnd, "?")
	if _, body := a.helpTopic(); !strings.Contains(body, "Ctrl+P, F, X") || strings.Contains(body, "Alt+X") {
		t.Fatal(body)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if !a.acceptingInput() || string(j.line.input) != "draft" || a.menu >= 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP)
	typeText(a, "fx")
	if a.prompt != "discard" || a.exiting {
		t.Fatal(screenText(a))
	}
}

func TestScratchMenuHint(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		press(a, tcell.KeyCtrlP)
		row := strings.Split(screenText(a), "\n")[size[1]-2]
		if (size[0] >= 80 && !strings.Contains(row, "Ctrl+O Open")) || !strings.Contains(row, "Ctrl+N New") || !strings.Contains(row, "Ctrl+P Menu") {
			t.Fatal(row)
		}
	}
}

func TestCompactKeyboardHelp(t *testing.T) {
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "hh")
	screen := screenText(a)
	page := strings.Join(strings.Fields(screen), " ")
	for _, want := range []string{
		"Getting Started", "Ctrl+P Menu", "Tab Index", "Ctrl+P, F, N New Project", "Ctrl+P, ? Help", "? All keys", "Type the two underlined letters.",
		"In dialogs, [■] works like Esc.",
		"Run Ctrl+R",
		"Stop Ctrl+C",
	} {
		if !strings.Contains(page, want) {
			t.Fatalf("missing %q on the first page\n%s", want, screen)
		}
	}
}

func TestCompactShortcutHelpDuringInput(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	j := simulatedJob(t, a)
	a.view = "User Screen"
	typeText(a, "draft")
	press(a, tcell.KeyCtrlP)
	typeText(a, "f")
	press(a, tcell.KeyEnd, "?", "?")
	if a.topic == nil || !a.topic.shortcuts {
		t.Fatal(screenText(a))
	}
	for !strings.Contains(screenText(a), "Ctrl+P, F, X") {
		before := a.topic.scroll
		press(a, tcell.KeyDown)
		if a.topic.scroll == before {
			t.Fatal("missing menu route for Exit")
		}
	}
	// Place Exit above the bottom edge so an extra alias would also be visible.
	press(a, tcell.KeyDown, tcell.KeyDown)
	s := screenText(a)
	if !strings.Contains(s, "Ctrl+P, F, X") || strings.Contains(s, "Ctrl+Q, Q") || strings.Contains(s, "Alt+X") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyEsc)
	if !a.acceptingInput() || string(j.line.input) != "draft" {
		t.Fatal("help changed the program input draft")
	}
}

func TestKeyboardHelpShortcutWidths(t *testing.T) {
	isolateState(t)
	a := setup(t, 60, 14)
	press(a, tcell.KeyCtrlP, "hh")
	for w := 40; w <= 80; w++ {
		a.screen.SetSize(w, 14)
		a.draw()
		rows := a.helpRows(w)
		for _, tc := range []struct{ label, primary, alternative string }{
			{"Complete", "Ctrl+Space", "Ctrl+K, M"},
			{"Indent", "Tab", "Ctrl+K, Tab"},
			{"Find Next", "Ctrl+L", "Ctrl+Q, ."},
		} {
			a.scroll = slices.IndexFunc(rows, func(row string) bool { return strings.HasPrefix(row, tc.label) })
			if a.scroll < 0 {
				t.Fatal("missing", tc.label)
			}
			page := screenText(a)
			for _, want := range []string{tc.label, tc.primary, tc.alternative} {
				if !strings.Contains(page, want) {
					t.Errorf("%d columns: %s missing %q", w, tc.label, want)
				}
			}
		}
	}
}

func TestMenuHeadingAccess(t *testing.T) {
	isolateState(t)
	original := menus
	defer func() { menus = original }()
	// Reserve space for Tools without shipping an empty menu.
	menus = slices.Insert(slices.Clone(menus), 7, menu{"Tools", []command{bind("build", "&Build", 0)}})
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		for i, m := range menus {
			line := strings.Split(screenText(a), "\n")[0]
			label := m.name
			if size[0] == 40 {
				label = label[:1]
			}
			x := strings.Index(line, " "+label+" ")
			if x < 0 {
				t.Fatalf("missing %s in %q", label, line)
			}
			click(a, x+1, 0)
			if a.menu != i || a.item < 0 {
				t.Fatal(m.name, screenText(a))
			}
			press(a, tcell.KeyCtrlP, tcell.KeyCtrlP, string(m.mnemonic()))
			if a.menu != i || a.item < 0 {
				t.Fatal(m.name, screenText(a))
			}
			press(a, tcell.KeyCtrlP)
		}
	}
}

package ide

import (
	"context"
	"errors"
	"fmt"
	"image"
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// First source cell in a window with the default three-digit line numbers.
const defaultSourceX = 8

func TestDesktopGeometry(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		w, h := size[0], size[1]
		t.Run(fmt.Sprint(w), func(t *testing.T) {
			a := setup(t, w, h)
			d := a.current()
			d.Insert(strings.Repeat("x", w))
			a.draw()
			v := a.mouse.windows[0]
			if !a.lineNumbers || v.start != defaultSourceX || v.rows() != h-4 {
				t.Fatalf("source starts at %d, rows %d", v.start, v.rows())
			}
		})
	}
}

func TestTargetSurvivesFrameNotice(t *testing.T) {
	a := setup(t, 80, 25)
	a.setTarget(project.Target{Root: "/work", Dir: "/work/cmd/demo"})
	a.status = strings.Repeat("x", 100)
	if line := strings.Split(screenText(a), "\n")[24]; !strings.HasSuffix(line, "│./cmd/demo ") {
		t.Fatal(line)
	}
}

func TestCompactWindowRows(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for i := range 12 {
		openPath(t, a, writeFixture(t, t.TempDir(), fmt.Sprintf("file%d.go", i), "package p"))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyEnter, tcell.KeyEnd)
	if s := screenText(a); !strings.Contains(s, "file11.go") || !strings.Contains(s, "file3.go") {
		t.Fatal(s)
	}
}

func TestDesktopMarkers(t *testing.T) {
	for _, numbers := range []bool{false, true} {
		for bits := range 8 {
			a := setup(t, 40, 14)
			a.palette = limitedPalette()
			d := newDocument("example.go", "\t界e\u0301")
			a.add(d)
			if bits&1 != 0 {
				a.paused = &debug.Stop{Path: d.path, Line: 1}
			}
			if bits&2 != 0 {
				d.ToggleBreakpoint()
			}
			if bits&4 != 0 {
				d.problems = []lsp.Diagnostic{{Message: "check"}}
			}
			d.Move(0, 1)
			start := defaultSourceX
			if !numbers {
				press(a, tcell.KeyCtrlP, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyLeft, tcell.KeyEnter)
				typeText(a, "l")
				start = 5
			}
			a.draw()
			for i, glyph := range []string{"▶", "●", "!"} {
				if bits&(1<<i) == 0 {
					glyph = " "
				}
				if got, _, _ := a.screen.Get(i+1, 2); got != glyph {
					t.Fatalf("%d %q %s", bits, got, screenText(a))
				}
			}
			x, _, _ := a.screen.(tcell.SimulationScreen).GetCursor()
			divider, rule, _ := a.screen.Get(start-1, 2)
			if !numbers && bits&1 == 0 && rule != a.palette[currentLine] {
				t.Fatal("missing current line cue", screenText(a))
			}
			if x != start+4 || divider != "│" || rule.GetUnderlineStyle() != tcell.UnderlineStyleNone || d.dirty() {
				t.Fatal(screenText(a))
			}
		}
	}
}

func TestNumberFieldLifetime(t *testing.T) {
	a := setup(t, 80, 25)
	d := newDocument("large.go", strings.Repeat("x\n", 998)+"x")
	a.add(d)
	check := func(x int) {
		t.Helper()
		a.draw()
		if a.mouse.windows[0].start != x {
			t.Fatal(screenText(a))
		}
	}
	check(defaultSourceX)
	d.Insert("\n")
	check(defaultSourceX + 1)
	d.Undo()
	a.execute("numbers")
	check(5)
	a.execute("numbers")
	check(defaultSourceX + 1)
	a.closeCurrent()
	a.add(newDocument(d.path, d.Text()))
	check(defaultSourceX)
}

func TestSourceEdges(t *testing.T) {
	for _, w := range []int{40, 66, 80, 132} {
		a := setup(t, w, 25)
		for _, numbers := range []bool{false, true} {
			a.lineNumbers = numbers
			cols := w - 6
			if numbers {
				cols -= 3
			}
			for _, rows := range []int{20, 21, 22} {
				d := newDocument("edge.go", strings.Repeat("x", cols-3)+"界e\u0301"+strings.Repeat("\nx", rows-1))
				a.add(d)
				a.draw()
				last, _, _ := a.screen.Get(w-2, 2)
				edge, _, _ := a.screen.Get(w-1, 2)
				if last != "e\u0301" || (edge == "█") != (rows > 21) {
					t.Fatal(screenText(a))
				}
				click(a, w-2, 2)
				if d.Col() != cols-2 {
					t.Fatal(d.Col())
				}
				a.closeCurrent()
			}
		}
	}
}

func TestFrameOverflow(t *testing.T) {
	a := setup(t, 40, 14)
	d := newDocument("test.go", strings.Repeat("x", 40-defaultSourceX-1)+"\n"+strings.Repeat("a", 80))
	a.add(d)
	a.status = strings.Repeat("s", 50)
	check := func(left, right string) {
		t.Helper()
		line := []rune(strings.Split(screenText(a), "\n")[12])
		if string(line[1]) != left || string(line[38]) != right || line[0] != '╚' || line[39] != '╝' || strings.Count(string(line), "s") != 26 {
			t.Fatal(string(line))
		}
	}
	check("═", "═")
	d.Insert("x")
	check("═", "›")
	d.Move(1, 40)
	d.left = 10
	a.status = strings.Repeat("s", 26)
	a.draw()
	if s := strings.Split(screenText(a), "\n")[12]; !strings.Contains(s, "╚‹═ 2:41 ") || !strings.HasSuffix(s, "›╝") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEnd)
	if s := screenText(a); !strings.Contains(s, "╚‹═ 2:81 ") || strings.Contains(s, "›╝") {
		t.Fatal(s)
	}
	press(a, tcell.KeyHome)
	if s := screenText(a); strings.Contains(s, "╚‹") {
		t.Fatal(s)
	}
}

func TestMenuBudgets(t *testing.T) {
	var future []menu
	for _, name := range strings.Fields("File Edit Search Browse Run Compile Debug Tools Options Window Help") {
		future = append(future, menu{name: name})
	}
	if compactHeadings(future, 80) || !compactHeadings(future, 40) {
		t.Fatal("heading budget")
	}
	m := menus[8]
	m.commands = append(slices.Clone(m.commands), command{}, command{})
	for _, files := range []int{0, 1, 2, 12, 30} {
		for budget := 10; budget <= 39; budget++ {
			for item := range len(m.commands) + files {
				l := layoutMenu(m, files, budget, item, 0)
				if len(l.rows) > budget || l.rows[0] < 0 || l.rows[len(l.rows)-1] < 0 || !slices.Contains(l.rows, item) {
					t.Fatal(files, budget, item, l)
				}
				if files == 12 && (budget == 39 && len(l.rows) != 28 || budget == 21 && l.last-l.first != 6 || budget == 10 && len(l.rows) != 10) {
					t.Fatal(budget, l)
				}
			}
		}
	}
	edit := menus[1]
	// At 80×25 keep all twenty actions and the first major divider.
	if l := layoutMenu(edit, 0, 21, 19, 0); len(l.rows) != 21 || l.rows[6] != menuRule || l.rows[20] != 19 {
		t.Fatal(l)
	}
	// With one more row the word commands regain their divider.
	if l := layoutMenu(edit, 0, 22, 19, 0); len(l.rows) != 22 || l.rows[6] != menuRule || l.rows[10] != menuRule {
		t.Fatal(l)
	}
}

func TestTargetFooterStates(t *testing.T) {
	a := setup(t, 80, 25)
	for err, want := range map[error]string{nil: "No target", project.ErrNoCommand: "No command", errMissing: "Missing", context.Canceled: "Scan stopped", errors.New("failure"): "Scan failed"} {
		a.discovered(discovery{err: err})
		if !strings.HasSuffix(footerText(a), "│"+want+" ") {
			t.Fatal(footerText(a))
		}
	}
	list := make([]project.Target, 5)
	for i := range list {
		list[i] = project.Target{Root: "/p", Dir: fmt.Sprintf("/p/%d/telemetry-long-command", i)}
	}
	simulatedJob(t, a)
	a.paused = &debug.Stop{Line: 1}
	for _, index := range []int{1, 4} {
		a.setTarget(list[index])
		a.targetList = list
		if s := footerText(a); !strings.HasSuffix(s, fmt.Sprintf("… #%d", index+1)) {
			t.Fatal(s)
		}
	}
	a.focusMenu(5, 1)
	press(a, "?")
	_, body := a.helpTopic()
	if !strings.Contains(body, "Unavailable") || !strings.Contains(body, a.target.Dir) || !strings.Contains(body, "Module root\n/p") {
		t.Fatal(body)
	}
	press(a, "?", tcell.KeyEsc, tcell.KeyEsc)
	if a.item != 1 || a.menu != 5 || a.target != list[4] {
		t.Fatal(screenText(a))
	}
}

func TestMenuDescriptions(t *testing.T) {
	a := setup(t, 40, 14)
	count := 0
	for i, m := range menus {
		for opener, c := range m.entries {
			if opener.child != nil {
				a.focusMenu(i, slices.Index(m.commands, opener))
				if !a.openChild() {
					t.Fatal(opener.label)
				}
				a.item = slices.Index(opener.child.commands, c)
			} else {
				a.focusMenu(i, slices.Index(m.commands, c))
			}
			if c.child != nil {
				if !strings.Contains(footerText(a), "Open submenu") {
					t.Fatal(footerText(a))
				}
				continue
			}
			count++
			if briefEffects[c.id] == "" || widthOf(briefEffects[c.id]) > 20 {
				t.Error(c.id)
			}
			line := footerText(a)
			if !strings.Contains(line, a.menuEffect(true)) || a.disabled(c.id) != "" && strings.Contains(line, "Enter") {
				t.Fatal(c.id, line)
			}
		}
	}
	if count != len(briefEffects) || count != len(effects) {
		t.Fatal(count)
	}
	a.menu, a.item = 5, 0
	toolHints["build"] = toolHint{"go vet ./pkg", "Module /demo"}
	defer delete(toolHints, "build")
	_, body := a.helpTopic()
	if !strings.Contains(footerText(a), "go vet ./pkg") || !strings.Contains(body, "Module /demo") || !strings.Contains(a.menuEffect(false), "Module /demo") {
		t.Fatal(body)
	}
}

func TestMenuPointerInspection(t *testing.T) {
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyEnter)
	mouse(a, 10, 3, tcell.ButtonNone)
	if a.item != 1 || !strings.HasPrefix(footerText(a), "Nothing to redo") {
		t.Fatal(screenText(a))
	}
	mouse(a, 10, 3, tcell.WheelDown)
	if a.item != 2 || !strings.HasPrefix(footerText(a), "Select text first") {
		t.Fatal(screenText(a))
	}
	press(a, "??")
	a.screen.SetSize(132, 43)
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if a.item != 2 || a.menu != 1 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, tcell.KeyCtrlP, tcell.KeyEnter)
	mouse(a, 6, 2, tcell.Button1)
	a.screen.SetSize(40, 14)
	mouse(a, 6, 2, tcell.ButtonNone)
	if a.prompt != "" || a.menu != 0 {
		t.Fatal("resize activated a stale menu item")
	}
}

func TestWindowIdentityAtMinimumWidth(t *testing.T) {
	a := setup(t, 80, 25)
	for i := range 9 {
		a.add(newDocument(fmt.Sprintf("/test/%d.go", i), ""))
	}
	for _, dir := range []string{"east", "west"} {
		d := newDocument("/"+dir+"/日本語/common/subdirectory/main.go", "")
		d.Insert("draft")
		a.add(d)
	}
	for _, d := range a.windows[10:] {
		a.raise(d)
		a.draw()
		title := strings.Split(screenText(a), "\n")[1]
		if !strings.Contains(title, "main.go *") || !strings.Contains(title, strings.Split(d.path, "/")[1]) {
			t.Fatal(title)
		}
		a.menu = 8
		a.item = len(menus[a.menu].commands) + slices.Index(a.windows, d)
		_, text := a.helpTopic()
		if !strings.Contains(text, d.path) {
			t.Fatal(text)
		}
		a.menu = -1
		a.windowTitle(d, image.Rect(0, 1, 32, 8), a.palette[sourceText])
		var cells strings.Builder
		for x := 0; x < 32; x++ {
			s, _, _ := a.screen.Get(x, 1)
			cells.WriteString(s)
		}
		if !strings.Contains(cells.String(), fmt.Sprintf(" %d/12 ", slices.Index(a.windows, d)+1)) || !strings.Contains(cells.String(), "main.go *") {
			t.Fatal(cells.String())
		}
	}
}

func TestSameNameTargetAcrossWindows(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/apps\ngo 1.22\n")
	for _, dir := range []string{"east", "west"} {
		writeFixture(t, root, "commands/"+dir+"/server/main.go", "package main\nfunc main(){println(\""+dir+"\")}\n")
	}
	a := setup(t, 80, 25)
	east := openPath(t, a, root+"/commands/east/server/main.go")
	waitDiscovery(t, a)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	east.Insert("// unsaved\n")
	a.status = strings.Repeat("notice", 20)
	if s := footerText(a); !strings.Contains(s, "w") || !strings.HasSuffix(s, "/server ") {
		t.Fatal(s)
	}
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEsc)
	a.screen.SetSize(40, 14)
	if !strings.Contains(footerText(a), "│") || !strings.HasSuffix(footerText(a), "/server") {
		t.Fatal(footerText(a))
	}
	a.screen.SetSize(132, 43)
	if !strings.HasSuffix(footerText(a), "│./commands/west/server ") {
		t.Fatal(footerText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "west\n" || !east.dirty() || a.current() != east {
		t.Fatal(a.output, screenText(a))
	}
}

func TestLiveProblemWrapFitsTile(t *testing.T) {
	a := setupWithProgram(t, 40, 14)
	a.current().Move(0, 10)
	a.status = diagnosticWalk{wrapped: true}.status("Live Problems", 1, "undefined: missing")
	if s := strings.Split(screenText(a), "\n")[12]; !strings.Contains(s, "Live Problems 1/1 wrapped") {
		t.Fatal(s)
	}
}

func TestFrameOverflowUsesPaintedCells(t *testing.T) {
	a := setup(t, 40, 14)
	const cols = 40 - defaultSourceX - 1
	for _, line := range []string{"\x01" + strings.Repeat("x", cols), strings.Repeat("x", cols-1) + "界", strings.Repeat("x", cols-1) + "\t", strings.Repeat("\t", 8192)} {
		a.add(newDocument("test.go", line))
		if !strings.HasSuffix(strings.Split(screenText(a), "\n")[12], "›╝") {
			t.Errorf("missing overflow marker for %q", line[:4])
		}
		a.closeCurrent()
	}
}

func TestTargetFooterDistinctDirectoryGroups(t *testing.T) {
	a := setup(t, 40, 14)
	a.workspaceName = "turbo-graphics"
	var targets []project.Target
	for _, prefix := range []string{"servicegroup", "zzservicegroup"} {
		for _, digit := range []string{"1", "2"} {
			dir := "/p/" + prefix + digit + "xxxxxx/telemetryapi"
			targets = append(targets, project.Target{Root: "/p", Dir: dir})
		}
	}
	for i, target := range targets {
		a.setTarget(target)
		a.targetList = targets
		row := footerText(a)
		if !strings.Contains(row, "tur…ics│") || !strings.HasSuffix(row, fmt.Sprintf("… #%d", i+1)) {
			t.Errorf("%s lacks its discovery number: %q", target.Dir, row)
		}
	}
}

func TestDiagnosticBuildWithLongTarget(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root := t.TempDir()
	dir := root + "/long-command-name"
	writeFixture(t, root, "go.mod", "module example.org/app\n\ngo 1.22\n")
	openPath(t, a, writeFixture(t, dir, "main.go", "package main\nfunc main() {}\n"))
	waitDiscovery(t, a)
	a.current().problems = []lsp.Diagnostic{{Message: "check"}}
	row := footerText(a)
	if !strings.Contains(row, "Ctrl+U Details") || !strings.HasSuffix(row, "│./long-command-name ") {
		t.Fatal(row)
	}
	press(a, tcell.KeyCtrlB)
	if a.job == nil || a.job.action != "build" {
		t.Fatal("Build did not start")
	}
	wait(t, a)
	if a.status != "Build successful" {
		t.Fatal(screenText(a))
	}
}

func TestWrappedLiveProblemAfterResize(t *testing.T) {
	a := setup(t, 80, 25)
	d := newDocument("problem.go", strings.Repeat("\n", 9)+"abcdefghiX")
	a.add(d)
	d.problems = []lsp.Diagnostic{{Range: lsp.Range{Start: lsp.Position{Line: 9, Character: 9}}, Message: "check"}}
	a.execute("tile")
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP, tcell.KeyEsc, tcell.KeyCtrlQ, "n")
	for _, w := range []int{80, 64, 132} {
		a.screen.SetSize(w, 25)
		row := strings.Split(screenText(a), "\n")[23]
		if !strings.Contains(row, "10:10") || !strings.Contains(row, "1/1 wrapped") || w == 132 && !strings.Contains(row, "Live Problems 1/1 wrapped") {
			t.Errorf("%d columns: %q", w, row)
		}
	}
}

func TestTargetPickerOwnsMenuPointer(t *testing.T) {
	isolateState(t)
	a := launch(t, commandsFixture(t), false, 80, 25)
	dismissQuickOpen(t, a)
	waitDiscovery(t, a)
	// Open File before the Build worker returns two commands.
	press(a, tcell.KeyCtrlB, tcell.KeyCtrlP, tcell.KeyEnter)
	wait(t, a)
	if a.prompt != "target" || a.menu != 0 || a.item != 0 {
		t.Fatal(screenText(a))
	}
	mouse(a, 12, 10, tcell.ButtonNone)
	if a.item != 0 {
		t.Errorf("hover reached File item %d", a.item)
	}
	mouse(a, 12, 10, tcell.WheelDown)
	if a.item != 0 {
		t.Errorf("wheel reached File item %d", a.item)
	}
	press(a, tcell.KeyEsc)
	if a.menu != 0 || a.item != 0 {
		t.Fatal("picker changed the menu selection")
	}
	mouse(a, 12, 3, tcell.ButtonNone)
	if a.item != 1 {
		t.Fatal("menu hover did not resume")
	}
}

func TestLiveProblemCountInNarrowTile(t *testing.T) {
	a := setup(t, 64, 25)
	d := newDocument("problem.go", strings.Repeat("\n", 9)+"abcdefghiX")
	a.add(d)
	for _, col := range []int{0, 9, 10} {
		d.problems = append(d.problems, lsp.Diagnostic{Range: lsp.Range{Start: lsp.Position{Line: 9, Character: col}}, Message: "check"})
	}
	a.execute("tile")
	press(a, tcell.KeyCtrlK, tcell.KeyCtrlP, tcell.KeyEsc, tcell.KeyCtrlQ, "n")
	for _, w := range []int{64, 80} {
		a.screen.SetSize(w, 25)
		row := strings.Split(screenText(a), "\n")[23]
		if !strings.Contains(row, "10:10") || !strings.Contains(row, "2/3") || strings.Contains(row, "wrapped") {
			t.Errorf("%d columns: %q", w, row)
		}
	}
}

func TestDiagnosticBuildDuringDiscovery(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/app\n\ngo 1.22\n")
	a := setup(t, 80, 25)
	openPath(t, a, writeFixture(t, root, "main.go", "package main\nfunc main() {}\n"))
	a.current().problems = []lsp.Diagnostic{{Message: "check"}}
	for _, label := range []string{"Ctrl+U Details", "Ctrl+C Stop", "Ctrl+R Run", "│Finding…"} {
		requireHint(t, a, label)
	}
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if a.discovery != nil || a.status != "Build successful" {
		t.Fatal(screenText(a))
	}
}

func TestDesktopFooter(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.workspaceName = "turbo-graphics"
	a.setTarget(project.Target{Root: "/work", Dir: "/work/examples/bounce"})
	for _, tc := range []struct {
		w, h         int
		hints, names string
	}{
		{80, 25, " Ctrl+P Menu  Ctrl+/ Commands  Ctrl+R Run", "turbo-graphics│./examples/bounce "},
		{75, 25, " Ctrl+P Menu  Ctrl+/ Commands  Ctrl+R Run", "turbo-graphics│./examples/bounce "},
		{74, 25, " Ctrl+P Menu  Ctrl+/ Commands  Ctrl+R Run", "turbo-graphics│./examples/bounce"},
		{60, 25, "Ctrl+P Ctrl+/ Ctrl+R Run", "turbo-graphics│./examples/bounce"},
		{40, 14, "Ctrl+P Ctrl+/ Ctrl+R Run", "tur…ics│bounce"},
		{132, 43, " Ctrl+P Menu  Ctrl+/ Commands  Ctrl+R Run", "turbo-graphics│./examples/bounce "},
	} {
		a.screen.SetSize(tc.w, tc.h)
		row := footerText(a)
		if !strings.HasPrefix(row, tc.hints+" ") || strings.TrimLeft(row[len(tc.hints):], " ") != tc.names {
			t.Fatalf("%d columns: %q", tc.w, row)
		}
		clickHint(t, a, "Ctrl+/")
		if a.prompt != promptPalette || strings.Contains(footerText(a), "turbo") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if footerText(a) != row {
			t.Fatal(screenText(a))
		}
	}
}

func TestNoTargetFooter(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.discovered(discovery{})
	for _, tc := range []struct {
		w, h        int
		name, shown string
	}{
		{80, 25, "turbo-golang", "turbo-golang│No target "},
		{65, 25, "turbo-golang", "turbo-golang│No target "},
		{64, 25, "turbo-golang", "turbo-golang│No target"},
		{40, 14, "turbo-golang", "tu…ng│No target"},
		{40, 14, "demo", "demo│No target"},
		{40, 14, "東京大阪", "東…阪│No target"},
		{132, 43, "東京大阪", "東京大阪│No target "},
	} {
		a.screen.SetSize(tc.w, tc.h)
		a.workspaceName = tc.name
		requireHint(t, a, "Ctrl+R Run")
		suffix := " " + tc.shown
		if x, y := modalPosition(t, a, suffix); y != tc.h-1 || x+widthOf(suffix) != tc.w {
			t.Fatal(screenText(a))
		}
		if !strings.Contains(screenText(a), "Ctrl+P, C, T Select Target") {
			t.Fatal(screenText(a))
		}
	}
}

func TestCompactDiagnosticFooter(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 40, 14)
	a.workspaceName = "app"
	a.setTarget(project.Target{Root: "/app", Dir: "/app/a"})
	a.current().problems = []lsp.Diagnostic{{Message: "check"}}
	requireHint(t, a, "Ctrl+R Run Ctrl+U Details app│./a")
	a.workspaceName = "apps"
	if row := footerText(a); !strings.Contains(row, "Ctrl+U Details") || !strings.HasSuffix(row, "apps") {
		t.Fatal(row)
	}
	a.setTarget(project.Target{})
	a.workspaceName = "go"
	a.discovery = make(chan discovery)
	requireHint(t, a, "Ctrl+C Stop Ctrl+U Details go")
}

func TestCompactScanFooter(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.workspaceName = "東京"
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlC)
	requireHint(t, a, "東京│Stopped")
	a.discovered(discovery{err: errors.New("failed")})
	requireHint(t, a, "│Failed")
	a.screen.SetSize(80, 25)
	requireHint(t, a, "東京│Scan failed")
}

func TestTargetLabelCache(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.workspaceName = "turbo-graphics"
	targets := []project.Target{
		{Root: "/repo", Dir: "/repo/services/one/telemetry-collection-command"},
		{Root: "/repo", Dir: "/repo/services/two/telemetry-collection-command"},
	}
	a.setTarget(targets[0])
	a.targetList = targets
	d := a.current()
	d.problems = []lsp.Diagnostic{{Message: "check"}}
	d.Move(0, 0)
	requireHint(t, a, "Ctrl+U Details")
	d.Move(1, 0)
	a.draw()
	warm := a.targetLabels
	if warm[0].width == warm[1].width || warm[1].text == "" {
		t.Fatalf("missing diagnostic or editing label: %+v", warm)
	}
	d.Move(0, 0)
	a.draw()
	if a.targetLabels[0] != warm[1] || a.targetLabels[1] != warm[0] {
		t.Fatalf("lost a recurring width: %+v", a.targetLabels)
	}
	// The same target can acquire a new discovery number after another scan.
	a.setTarget(targets[0])
	a.targetList = []project.Target{targets[1], targets[0]}
	requireHint(t, a, "… #2")
	a.setTarget(project.Target{})
	if a.targetLabels != (targetLabels{}) {
		t.Fatal("retained target labels after closing the workspace")
	}
}

func TestWorkspaceFooterCellWidths(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, space := range []string{"\t", "\u200b"} {
		a.workspaceName = "one" + space + "two"
		for _, name := range []string{"a", "b"} {
			a.setTarget(project.Target{Root: "/repo", Dir: "/repo/cmd/" + name})
			for _, w := range []int{80, 40} {
				a.screen.SetSize(w, 25)
				want := "one two│./cmd/" + name
				if w == 80 {
					want += " "
				}
				if row := footerText(a); !strings.HasSuffix(row, want) {
					t.Errorf("%d columns: %q", w, row)
				}
			}
		}
	}
}

func TestSourceFooterActions(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 40, 14)
	before := footerText(a)
	clickHint(t, a, "Ctrl+R Run")
	if a.prompt != promptProject || a.pending != cmdRun {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if footerText(a) != before {
		t.Fatal(screenText(a))
	}

	a.workspaceName = "turbo-graphics"
	a.setTarget(project.Target{Root: "/work", Dir: "/work/examples/bounce"})
	j := simulatedJob(t, a)
	requireHint(t, a, "Ctrl+P Menu Ctrl+C Stop")
	requireHint(t, a, "│bounce")
	a.screen.SetSize(80, 25)
	clickHint(t, a, "Ctrl+Q, U User Screen")
	if !a.acceptingInput() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	clickHint(t, a, "Ctrl+C Stop")
	if !j.stopping || strings.Contains(footerText(a), "Ctrl+C Stop") {
		t.Fatal(screenText(a))
	}
}

func TestStableWindowTitles(t *testing.T) {
	isolateState(t)
	a := layoutApp(t, 80, 25, 2)
	waitDiscovery(t, a)
	a.workspaceName = "turbo-graphics"
	for _, layout := range []commandID{cmdTile, cmdCascade} {
		a.execute(layout)
		for range 2 {
			before := screenText(a)
			if strings.Count(before, a.workspaceName) != 1 || !strings.Contains(footerText(a), a.workspaceName) {
				t.Fatal(before)
			}
			press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyEsc)
			after := screenText(a)
			for _, d := range a.windows {
				// Raising the first cascade window covers the second title.
				if layout == cmdCascade && d == a.windows[1] {
					continue
				}
				if pos := strings.Index(before, d.name()); pos < 0 || strings.Index(after, d.name()) != pos {
					t.Fatalf("%s moved on focus change\n%s\n%s", d.name(), before, after)
				}
			}
		}
	}
}

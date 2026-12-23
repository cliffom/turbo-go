package ide

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/terminal"
)

func TestTerminalGrid(t *testing.T) {
	isolateState(t)
	src, err := os.ReadFile("testdata/grid/main.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := project.Create(filepath.Join(t.TempDir(), "probe"), string(src))
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "rt")
	p := a.job.program
	timeout := time.After(30 * time.Second)
	var pid string
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}, {80, 25}} {
		w, h := size[0], size[1]
		if pid != "" {
			a.execute(cmdScreen)
			if a.terminalDamage() != nil {
				t.Fatal("hidden redraw")
			}
			a.screen.(tcell.SimulationScreen).SetSize(w, h)
			a.resizeProgram()
		}
		var previous string
	animation:
		for {
			select {
			case u := <-a.updates:
				a.update(u)
				if a.job == nil {
					t.Fatal(a.status, a.items)
				}
			case <-p.damage:
				f := p.screen.Snapshot()
				if f.Cols != w || f.Rows != h || !f.Alternate {
					continue
				}
				var row strings.Builder
				for _, c := range f.Cells[w : 2*w] {
					row.WriteString(c.Text)
				}
				fields := strings.Fields(row.String())
				if len(fields) != 3 || fields[1] != fmt.Sprintf("%dx%d", w, h) {
					continue
				}
				if pid == "" {
					pid = fields[0]
				}
				if fields[0] != pid {
					t.Fatal("child changed")
				}
				if previous == "" {
					previous = fields[2]
				}
				if previous != fields[2] && a.job.running {
					break animation
				}
			case <-timeout:
				t.Fatalf("no animation %v %s", size, a.status)
			}
		}
		if a.view != viewUserScreen {
			a.execute(cmdScreen)
		}
		check := func() {
			a.draw()
			cells, _, _ := a.screen.(tcell.SimulationScreen).GetContents()
			if cells[0].Style != tcell.StyleDefault {
				t.Fatal("terminal inherited editor colors")
			}
			for i, point := range [][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}} {
				got, _, _ := a.screen.Get(point[0], point[1])
				if got != string(rune('A'+i)) {
					t.Fatalf("%v %v got %q", size, point, got)
				}
			}
		}
		check()
		press(a, tcell.KeyCtrlP)
		a.draw()
		press(a, tcell.KeyEsc)
		check()
	}
	a.execute(cmdStop)
	wait(t, a)
	if a.status != "Stopped" {
		t.Fatal(a.status)
	}
}

func TestTerminalBackgroundSwitch(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	p := newProgramScreen(80, 25, func(err error) { t.Error(err) })
	defer p.close()
	a.job = &job{program: p, running: true}
	defer func() { a.job = nil }()
	check := func(want tcell.Style) {
		t.Helper()
		a.draw()
		cells, w, _ := a.screen.(tcell.SimulationScreen).GetContents()
		// Inspect the painted cell. The logical buffer alone cannot detect
		// an unchanged space left on screen with the previous background.
		cell := cells[3*w+w-3]
		if string(cell.Bytes) != " " || cell.Style != want {
			t.Fatalf("painted %q with %v, want space with %v", cell.Bytes, cell.Style, want)
		}
	}
	check(a.palette[sourceText])
	a.view = viewUserScreen
	check(tcell.StyleDefault)
	a.view = ""
	check(a.palette[sourceText])
}

func TestTerminalCells(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	s := terminal.New(80, 25, nil)
	defer func() { _ = s.Close() }()
	if err := s.Feed("\x1b[31;44;1;4m界e\u0301\x1b[2;3H"); err != nil {
		t.Fatal(err)
	}
	s.Freeze()
	if err := s.Resize(40, 14); err != nil {
		t.Fatal(err)
	}
	if err := s.Feed("\x1b[Hnew"); err != nil {
		t.Fatal(err)
	}
	a.drawProgram(s.Snapshot(), 80, 25)
	text, style, width := a.screen.Get(0, 0)
	fg, bg, attrs := style.Decompose()
	if text != "界" || width != 2 || fg != tcell.ColorMaroon || bg != tcell.ColorNavy || attrs&tcell.AttrBold == 0 || style.GetUnderlineStyle() != tcell.UnderlineStyleSolid {
		t.Fatalf("%q %v %d", text, style, width)
	}
	if v, _, _ := a.screen.Get(2, 0); v != "e\u0301" {
		t.Fatalf("%q", v)
	}
	x, y, visible := a.screen.(tcell.SimulationScreen).GetCursor()
	if !visible || x != 2 || y != 1 {
		t.Fatal(x, y, visible)
	}
	s.Resume()
	a.drawProgram(s.Snapshot(), 80, 25)
	if v, _, _ := a.screen.Get(0, 0); v != "n" {
		t.Fatal(v)
	}
}

func BenchmarkTerminalGrid(b *testing.B) {
	for _, visible := range []bool{false, true} {
		b.Run(fmt.Sprintf("visible=%v", visible), func(b *testing.B) {
			isolateState(b)
			a := setupWithProgram(b, 80, 25)
			p := newProgramScreen(80, 25, func(err error) { b.Error(err) })
			defer p.close()
			a.job = &job{program: p, running: true}
			defer func() { a.job = nil }()
			if visible {
				a.view = viewUserScreen
			}
			updates := [...]string{"\x1b[H" + strings.Repeat("Go界", 500), "\x1b[H" + strings.Repeat("界Go", 500)}
			b.ReportAllocs()
			i := 0
			for b.Loop() {
				p.feed(updates[i%2])
				select {
				case <-a.terminalDamage():
					a.draw()
				default:
				}
				i++
			}
		})
	}
}

func awaitProgram(t *testing.T, a *app, want string) {
	t.Helper()
	timeout := time.After(30 * time.Second)
	var line strings.Builder
	for a.job != nil {
		p := a.job.program
		line.Reset()
		for _, c := range p.screen.Snapshot().Cells {
			line.WriteString(c.Text)
		}
		if a.job.running && strings.Contains(line.String(), want) {
			return
		}
		select {
		case u := <-a.updates:
			a.update(u)
		case <-p.damage:
		case <-timeout:
			t.Fatal(want, line.String(), a.status)
		}
	}
	t.Fatal(a.status, a.items)
}

func TestTerminalOwnership(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			isolateState(t)
			src, err := os.ReadFile("../runner/testdata/tty/main.go")
			if err != nil {
				t.Fatal(err)
			}
			file, err := project.Create(filepath.Join(t.TempDir(), "raw"), string(src))
			if err != nil {
				t.Fatal(err)
			}
			a := setup(t, size[0], size[1])
			if err := a.open(file); err != nil {
				t.Fatal(err)
			}
			a.setTarget(project.NewProgramTarget(a.current().path))
			a.arguments = map[project.Target]programArguments{a.target: {values: []string{"raw", "6", "5", "5", "1"}}}
			press(a, tcell.KeyCtrlP, "rt")
			awaitProgram(t, a, "raw ready")
			press(a, tcell.KeyEsc, tcell.KeyCtrlC, tcell.KeyCtrlQ, tcell.KeyCtrlK, "?", tcell.KeyCtrlP)
			if a.menu != 0 || !strings.Contains(footerText(a), "File") {
				t.Fatal(screenText(a))
			}
			press(a, "?")
			if a.topic == nil || !strings.Contains(screenText(a), "Terminal program") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc, tcell.KeyLeft, tcell.KeyLeft)
			footer := footerText(a)
			for _, label := range []string{"Window", "U Editor", "Ctrl+C Stop"} {
				if !strings.Contains(footer, label) {
					t.Fatalf("missing %q in %q", label, footer)
				}
			}
			press(a, "?")
			if a.topic == nil || !strings.Contains(screenText(a), "Window selected") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			if a.topic != nil || footerText(a) != footer {
				t.Fatal(screenText(a))
			}
			press(a, "r", tcell.KeyEsc)
			if a.menu < 0 || a.item != headingOnly {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP)
			if a.menu >= 0 {
				t.Fatal("menu still open")
			}
			press(a, tcell.KeyCtrlP, "u")
			if a.view != "" || a.editable() || a.disabled(cmdSendCtrlP) == "" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlQ, "u", tcell.KeyCtrlP, "rp")
			if !a.liveProgram() || a.menu >= 0 {
				t.Fatal(screenText(a))
			}
			awaitProgram(t, a, "recorded 1b03110b3f10")
			a.inputEvent(tcell.NewEventPaste(true))
			press(a, tcell.KeyCtrlP, "東", tcell.KeyTab)
			a.inputEvent(tcell.NewEventPaste(false))
			awaitProgram(t, a, "recorded 10e69db109")
			press(a, tcell.KeyCtrlP, "r")
			for i, c := range a.activeMenu().commands {
				if c.id == cmdSendCtrlP {
					a.selectMenuItem(i)
					break
				}
			}
			press(a, "?")
			title, body := a.helpContent()
			if a.topic == nil || !strings.Contains(title, "Send Ctrl+P") || strings.Contains(body, "Unavailable") {
				t.Error(title, body)
			}
			press(a, tcell.KeyEsc, tcell.KeyEnter)
			if !a.liveProgram() || a.menu >= 0 {
				t.Fatal(screenText(a))
			}
			for _, key := range []*tcell.EventKey{tcell.NewEventKey(tcell.KeyUp, 0, 0), tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt), tcell.NewEventKey(tcell.KeyBackspace2, 0, 0)} {
				a.inputEvent(tcell.NewEventPaste(true))
				press(a, "a")
				a.inputEvent(tcell.NewEventKey(key.Key(), key.Rune(), key.Modifiers()))
				a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'b', 0))
				a.inputEvent(tcell.NewEventPaste(false))
				if a.programVisible() || !strings.Contains(screenText(a), "paste canceled") {
					t.Fatal(key.Name(), a.prefix.notice, a.skippingPaste, a.pasting, screenText(a))
				}
				press(a, tcell.KeyCtrlQ, "u")
			}
			for _, mod := range []tcell.ModMask{tcell.ModAlt, tcell.ModMeta} {
				a.inputEvent(tcell.NewEventKey(tcell.KeyCtrlP, 0, mod|tcell.ModCtrl))
				if a.menu >= 0 {
					t.Fatal("modified Ctrl+P opened File")
				}
			}
			awaitProgram(t, a, "recorded 101b101b10")
			press(a, tcell.KeyCtrlP, "rs")
			wait(t, a)
			if a.status != "Stopped" {
				t.Fatal(a.status)
			}
		})
	}
}

func TestTerminalDelveStepInput(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "step"), `package main
import ("fmt";"os")
func main(){
 var b [8]byte
 n,_:=os.Stdin.Read(b[:])
 fmt.Println(n,string(b[:n]))
 fmt.Println("done")
}
`)
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{5, 7} {
		a.current().Jump(line, 1)
		a.current().ToggleBreakpoint()
	}
	press(a, tcell.KeyCtrlP, "rb")
	// The transport already suspended input, but the UI has not seen
	// the stop. A key must not change ownership or escape to source.
	deadline := time.After(30 * time.Second)
	for a.job != nil && a.paused == nil {
		select {
		case u := <-a.updates:
			if u.Paused != nil {
				press(a, "z", tcell.KeyCtrlC)
				if !a.liveProgram() {
					t.Error("lost terminal before pause", a.view, a.status)
				}
			}
			a.update(u)
		case <-deadline:
			t.Fatal("no terminal pause")
		}
	}
	if a.paused == nil || a.paused.Line != 5 {
		t.Fatal(a.status, a.items)
	}
	press(a, "o", "x", tcell.KeyEnter, tcell.KeyCtrlP, "r")
	stale := tcell.NewEventKey(tcell.KeyCtrlC, 0, 0)
	a.inputEvent(tcell.NewEventPaste(true))
	wait(t, a)
	a.inputEvent(stale)
	a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'i', 0))
	a.inputEvent(tcell.NewEventPaste(false))
	if a.paused == nil || a.paused.Line != 6 || a.menu >= 0 || !strings.Contains(screenText(a), "n = 2") {
		t.Fatal(screenText(a))
	}
	stop := a.paused
	press(a, tcell.KeyCtrlQ, "u", tcell.KeyCtrlP, "rp", tcell.KeyCtrlR)
	if !a.programVisible() || a.disabled(cmdSendCtrlP) == "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.paused != stop || a.programVisible() {
		t.Fatal("lost stop")
	}
	press(a, tcell.KeyCtrlR, tcell.KeyCtrlP, "u")
	wait(t, a)
	if a.paused == nil || a.paused.Line != 7 || a.programVisible() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "u", tcell.KeyCtrlC)
	wait(t, a)
	if a.status != "Stopped" {
		t.Fatal(a.status)
	}
}

func TestTerminalMouse(t *testing.T) {
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			isolateState(t)
			src, err := os.ReadFile("../runner/testdata/tty/main.go")
			if err != nil {
				t.Fatal(err)
			}
			file, err := project.Create(filepath.Join(t.TempDir(), "mouse"), string(src))
			if err != nil {
				t.Fatal(err)
			}
			w, h := size[0], size[1]
			a := setup(t, w, h)
			if err := a.open(file); err != nil {
				t.Fatal(err)
			}
			a.setTarget(project.NewProgramTarget(a.current().path))
			var want strings.Builder
			for _, x := range []int{1, w} {
				for _, y := range []int{1, h} {
					fmt.Fprintf(&want, "\x1b[<0;%d;%dM\x1b[<0;%d;%dm", x, y, x, y)
				}
			}
			want.WriteString("\x1b[<0;2;2M\x1b[<32;3;3M\x1b[<0;3;3m\x1b[<0;4;4M\x1b[<0;5;5M\x1b[<64;1;1M!")
			a.arguments = map[project.Target]programArguments{a.target: {values: []string{"\x1b[?1002h\x1b[?1006hmouse", fmt.Sprint(want.Len()), "1"}}}
			press(a, tcell.KeyCtrlP, "rt")
			awaitProgram(t, a, "mouse ready")
			a.mouse.disabled = true
			click(a, 1, 0)
			a.mouse.disabled = false
			for _, x := range []int{0, w - 1} {
				for _, y := range []int{0, h - 1} {
					click(a, x, y)
				}
			}
			mouse(a, 1, 1, tcell.Button1)
			mouse(a, 2, 2, tcell.Button1)
			mouse(a, 2, 2, tcell.ButtonSecondary)
			mouse(a, 3, 2, tcell.ButtonSecondary)
			mouse(a, 2, 2, 0)
			mouse(a, 3, 3, tcell.Button1)
			press(a, tcell.KeyCtrlP)
			mouse(a, 0, 0, tcell.Button1)
			mouse(a, 0, 0, 0)
			if a.menu != 0 || a.item != headingOnly {
				t.Fatal("drag activated menu")
			}
			click(a, 1, h-1)
			if a.programVisible() {
				t.Fatal("Editor hint missed", screenText(a))
			}
			press(a, tcell.KeyCtrlQ, "u")
			for _, button := range []tcell.ButtonMask{tcell.ButtonSecondary, tcell.ButtonMiddle} {
				press(a, tcell.KeyCtrlP)
				mouse(a, 1, 0, button)
				press(a, tcell.KeyEsc)
				mouse(a, 2, 0, button)
				mouse(a, 2, 0, 0)
			}
			mouse(a, 4, 4, tcell.Button1)
			a.inputEvent(tcell.NewEventFocus(false))
			mouse(a, 0, 0, 0)
			a.inputEvent(tcell.NewEventFocus(true))
			mouse(a, 0, 0, tcell.WheelUp)
			press(a, "!")
			awaitProgram(t, a, fmt.Sprintf("recorded %x", want.String()))
			press(a, tcell.KeyCtrlP, tcell.KeyCtrlC)
			wait(t, a)
		})
	}
}

func TestTerminalMouseDelve(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	src, err := os.ReadFile("../runner/testdata/tty/main.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := project.Create(filepath.Join(t.TempDir(), "drag"), string(src))
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	a.setTarget(project.NewProgramTarget(a.current().path))
	for i, line := range strings.Split(string(src), "\n") {
		if strings.Contains(line, "report(buf)") {
			a.current().Jump(i+1, 1)
			a.current().ToggleBreakpoint()
		}
	}
	const down = "\x1b[<0;1;1M"
	a.arguments = map[project.Target]programArguments{a.target: {values: []string{"\x1b[?1003h\x1b[?1006hdrag", fmt.Sprint(len(down)), "1"}}}
	press(a, tcell.KeyCtrlP, "rb")
	awaitProgram(t, a, "drag ready")
	mouse(a, 0, 0, tcell.Button1)
	wait(t, a)
	if a.paused == nil || a.mouse.button != 0 {
		t.Fatal(a.status)
	}
	press(a, tcell.KeyCtrlQ, "u")
	mouse(a, 79, 24, tcell.Button1)
	mouse(a, 79, 24, 0)
	click(a, 0, 0)
	mouse(a, 10, 10, tcell.Button1)
	press(a, tcell.KeyEsc, tcell.KeyCtrlR)
	mouse(a, 11, 11, tcell.Button1)
	mouse(a, 11, 11, 0)
	press(a, "z")
	wait(t, a)
	if a.paused == nil || !strings.Contains(strings.Join(a.paused.Locals, " "), fmt.Sprintf("[%d]", 'z')) {
		t.Fatal(a.paused, a.status)
	}
	press(a, tcell.KeyCtrlC)
	wait(t, a)
}

func TestTerminalStepOutInput(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	file, err := project.Create(filepath.Join(t.TempDir(), "out"), `package main
import ("fmt";"os")
func read() {
 fmt.Println("ready")
 var b [8]byte
 n,_:=os.Stdin.Read(b[:])
 fmt.Println(n,string(b[:n]))
}
func main(){
 read()
 fmt.Println("done")
}
`)
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	if err := a.open(file); err != nil {
		t.Fatal(err)
	}
	for _, line := range []int{4, 7} {
		a.current().Jump(line, 1)
		a.current().ToggleBreakpoint()
	}
	for _, stop := range []bool{true, false} {
		press(a, tcell.KeyCtrlP, "rb")
		wait(t, a)
		if a.paused == nil || a.paused.Line != 4 {
			t.Fatal(screenText(a), a.items)
		}
		press(a, tcell.KeyCtrlP, "du")
		awaitProgram(t, a, "ready")
		if stop {
			press(a, tcell.KeyCtrlP, tcell.KeyCtrlC)
			wait(t, a)
			if a.status != "Stopped" || a.job != nil {
				t.Fatal(screenText(a))
			}
			continue
		}
		press(a, "x", tcell.KeyEnter)
		wait(t, a)
		if a.paused == nil || a.paused.Line != 7 || !strings.Contains(screenText(a), "n = 2") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlR)
		wait(t, a)
		if a.job != nil || a.status != "Program finished" {
			t.Fatal(screenText(a), a.items)
		}
	}
}

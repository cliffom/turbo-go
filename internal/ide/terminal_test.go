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
	a.startJob(cmdRun, nil, true)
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
			a.startJob(cmdRun, nil, true)
			awaitProgram(t, a, "raw ready")
			press(a, tcell.KeyEsc, tcell.KeyCtrlC, tcell.KeyCtrlQ, tcell.KeyCtrlK, "?", tcell.KeyCtrlP)
			if a.menu != 0 || !strings.Contains(screenText(a), "U Editor") || !strings.Contains(screenText(a), "Stop") {
				t.Fatal(screenText(a))
			}
			press(a, "?")
			if a.topic == nil {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc, "r", tcell.KeyEsc)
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
	a.startJob(cmdDebug, nil, true)
	wait(t, a)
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

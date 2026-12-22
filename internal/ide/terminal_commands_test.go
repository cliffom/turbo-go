package ide

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestTerminalCommands(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	shared := openPath(t, a, filepath.Join(root, "shared/value.go"))
	waitDiscovery(t, a)
	shared.Insert("// local edit\n")
	shared.Jump(5, 1)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlP, "rt")
	wait(t, a)
	if a.prompt != promptTarget || a.pending != cmdRunTerminal {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if !shared.dirty() || a.target.Dir != "" {
		t.Fatal("canceled picker saved or selected")
	}
	press(a, "\x1f", "Run in Terminal")
	if !strings.Contains(screenText(a), "Ctrl+P opens menu") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	wait(t, a)
	if a.prompt != promptTarget || a.pending != cmdRunTerminal {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnd, tcell.KeyEnter)
	if a.disabled(cmdRunTerminal) == "" || a.disabled(cmdDebugTerminal) == "" {
		t.Fatal("enabled during build")
	}
	wait(t, a)
	if a.status != "Program finished" || a.paused != nil || shared.dirty() || !shared.Marked(5) {
		t.Fatal(a.status, a.items)
	}
	press(a, tcell.KeyCtrlQ, "u")
	if !strings.Contains(screenText(a), "two 42") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "rt", tcell.KeyCtrlC)
	wait(t, a)
	if a.status != "Stopped" || a.recall.Final != nil {
		t.Fatal(a.status)
	}
	shared.Insert("// draft")
	if err := os.WriteFile(shared.path, []byte("package shared\n"), 0644); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "rt")
	wait(t, a)
	if !shared.dirty() || a.failedPath != shared.path || a.view != viewMessages || a.recall.Final != nil {
		t.Fatal(screenText(a))
	}
}

func TestTerminalPaletteDebug(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, filepath.Join(root, "shared/value.go"))
	waitDiscovery(t, a)
	d.Move(3, 0)
	press(a, tcell.KeyCtrlK, "t", "\x1f", "Debug in Terminal", tcell.KeyEnter)
	wait(t, a)
	if a.pending != cmdDebugTerminal || a.prompt != promptTarget {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	wait(t, a)
	if a.paused == nil || a.paused.Line != 4 || a.job.program == nil || a.disabled(cmdDebugTerminal) == "" || a.disabled(cmdRunTerminal) == "" {
		t.Fatal(a.status, a.items)
	}
	press(a, "o")
	wait(t, a)
	if !strings.Contains(screenText(a), "n = 42") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.status != "Program finished" {
		t.Fatal(a.status, a.items)
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "one 42\n" || a.recall.Final != nil {
		t.Fatal(a.status, a.output)
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "rd")
	wait(t, a)
	if a.paused == nil || a.job.program != nil {
		t.Fatal(a.status)
	}
	press(a, tcell.KeyCtrlC)
	wait(t, a)
}

func TestTerminalMissingDelve(t *testing.T) {
	isolateState(t)
	goPath, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	if err := os.Symlink(goPath, filepath.Join(tools, "go")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	t.Setenv("CGO_ENABLED", "0")
	a := setup(t, 80, 25)
	root := commandsFixture(t)
	openPath(t, a, filepath.Join(root, "cmd/one/app.go"))
	press(a, tcell.KeyCtrlP, "rb")
	wait(t, a)
	if a.pending == cmdDebugTerminal {
		press(a, tcell.KeyEnter)
		wait(t, a)
	}
	if a.status != "Failed" || !strings.Contains(strings.Join(a.items, " "), "starting Delve") || a.recall.Final != nil {
		t.Fatal(a.status, a.items)
	}
	press(a, tcell.KeyEsc, "\x1f", "Run in Terminal", tcell.KeyEnter)
	wait(t, a)
	if a.status != "Program finished" {
		t.Fatal(a.status, a.items)
	}
}

func TestTerminalArguments(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/args\n\ngo 1.22\n")
	file := writeFixture(t, root, "main.go", `package main
import("fmt";"os")
func main(){fmt.Printf("%q",os.Args[1:])}
`)
	a := setup(t, 80, 25)
	d := openPath(t, a, file)
	waitDiscovery(t, a)
	press(a, tcell.KeyCtrlP, "ra", `"two words" "" * $HOME 東京`, tcell.KeyEnter, "\x1f", "Run in Terminal", tcell.KeyEnter)
	wait(t, a)
	press(a, tcell.KeyCtrlQ, "u")
	if !strings.Contains(screenText(a), `["two words" "" "*" "$HOME" "東京"]`) {
		t.Fatal(a.status, a.items, screenText(a))
	}
	press(a, tcell.KeyEsc)
	d.Insert("broken")
	press(a, tcell.KeyCtrlP, "rt")
	wait(t, a)
	if a.status != "Failed" || a.view != viewMessages || a.recall.Final != nil {
		t.Fatal(a.status, a.items)
	}
}

func TestTerminalCompactPalette(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for _, id := range []commandID{cmdRunTerminal, cmdDebugTerminal} {
		press(a, "\x1f", commandByID(id).label)
		if s := screenText(a); !strings.Contains(s, "Ctrl+P opens menu") {
			t.Error(s)
		}
		press(a, tcell.KeyEsc)
	}
}

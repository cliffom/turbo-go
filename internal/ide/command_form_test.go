package ide

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestParseArguments(t *testing.T) {
	for input, want := range map[string][]string{
		"  ":       nil,
		`"" '' ""`: {"", "", ""},
		`--flag="Ada Lovelace" 一\ 二 '\n' "\\" a\"b 'it'\''s'`: {"--flag=Ada Lovelace", "一 二", `\n`, `\`, `a"b`, "it's"},
		`$HOME * 'a | b' /dev/null`:                           {"$HOME", "*", "a | b", "/dev/null"},
	} {
		if got, err := parseArguments(input); err != nil || !slices.Equal(got, want) {
			t.Fatalf("parse %q: %q %v, want %q", input, got, err, want)
		}
	}
	for _, input := range []string{`"unclosed`, `'unfinished`, `trailing \`, `"trailing \`} {
		if _, err := parseArguments(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}

func TestArgumentForm(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	if a.disabled("arguments") == "" || a.disabled("buildAs") == "" {
		t.Fatal("no command or file")
	}
	openPath(t, a, filepath.Join(root, "shared/value.go"))
	press(a, tcell.KeyCtrlP, "ra", tcell.KeyEnter)
	waitPicker(t, a)
	if a.prompt != "arguments" || a.target.Label() != "./cmd/one" || a.job != nil {
		t.Fatal(screenText(a))
	}
	a.inputEvent(tcell.NewEventPaste(true))
	press(a, "--name", tcell.KeyTab, `"Ada Lovelace" "" *`)
	a.inputEvent(tcell.NewEventPaste(false))
	const input = `--name "Ada Lovelace" "" *`
	for _, size := range [][2]int{{40, 14}, {132, 43}, {80, 25}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if s := screenText(a); !strings.Contains(s, "./cmd/one") || !strings.Contains(s, "Arguments") {
			t.Fatal(s)
		}
		press(a, tcell.KeyCtrlP, "?")
		_, body := a.helpTopic()
		if !strings.Contains(body, a.target.Dir) || !strings.Contains(body, "No shell expansion") {
			t.Fatal(body)
		}
		press(a, tcell.KeyEsc)
		if string(a.input) != input || a.focus != 0 {
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyEnter)
	first := a.target
	if a.job != nil || a.arguments[first].text != input {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ra", "'", tcell.KeyEnter)
	if a.problem == "" || string(a.input) != input+"'" || a.arguments[first].text != input {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlP, "ra")
	if a.target == first || len(a.input) != 0 {
		t.Fatal("arguments leaked", screenText(a))
	}
	press(a, "second", tcell.KeyEnter, tcell.KeyCtrlP, "ct", tcell.KeyHome, tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlP, "ra")
	if string(a.input) != input {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, tcell.KeyEnter)
	if _, ok := a.arguments[first]; ok || len(a.arguments) != 1 {
		t.Fatal(a.arguments)
	}
	a.switching = true
	if err := a.applyStartup(startup{}); err != nil || len(a.arguments) != 0 {
		t.Fatal(err, a.arguments)
	}
}

func TestProgramArguments(t *testing.T) {
	for _, debugging := range []bool{false, true} {
		t.Run(fmt.Sprintf("debug=%v", debugging), func(t *testing.T) {
			isolateState(t)
			if _, err := exec.LookPath("dlv"); debugging && err != nil {
				t.Skip("requires dlv")
			}
			root := commandsFixture(t)
			path := writeFixture(t, root, "cmd/one/app.go", `package main
import ("fmt"; "os")
func main(){
	var line string
	fmt.Scanln(&line)
	fmt.Printf("got %q %q\n", line, os.Args[1:])
}
`)
			a := setup(t, 80, 25)
			d := openPath(t, a, path)
			press(a, tcell.KeyCtrlP, "ct", tcell.KeyHome, tcell.KeyEnter)
			waitPicker(t, a)
			press(a, tcell.KeyCtrlP, "ra", `--name "Ada Lovelace" "" * $HOME 東京 'a"b' '\'`, tcell.KeyEnter)
			if debugging {
				d.Move(4, 0)
				press(a, tcell.KeyCtrlK, "t")
			}
			openPath(t, a, filepath.Join(root, "shared/value.go"))
			for _, stop := range []bool{true, false} {
				if debugging {
					press(a, tcell.KeyCtrlP, "rd")
				} else {
					press(a, tcell.KeyCtrlR)
				}
				if debugging {
					wait(t, a)
					waitSource(t, a)
					if a.paused == nil || a.paused.Line != 5 {
						t.Fatal(screenText(a), a.items)
					}
					press(a, tcell.KeyCtrlR)
				}
				timeout := time.After(time.Minute)
				for a.job != nil && !a.acceptingInput() {
					select {
					case u := <-a.updates:
						a.update(u)
					case <-timeout:
						t.Fatal("no input", screenText(a))
					}
				}
				if !a.acceptingInput() {
					t.Fatal(screenText(a))
				}
				if stop {
					press(a, tcell.KeyCtrlC)
					wait(t, a)
					if a.status != "Stopped" {
						t.Fatal(a.status)
					}
					continue
				}
				press(a, "ready", tcell.KeyEnter)
				wait(t, a)
				want := fmt.Sprintf("got %q %q", "ready", []string{"--name", "Ada Lovelace", "", "*", "$HOME", "東京", `a"b`, `\`})
				if !strings.Contains(a.output, want) {
					t.Fatal(a.output, want, screenText(a))
				}
			}
		})
	}
}

func TestBuildAs(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, filepath.Join(root, "shared/value.go"))
	d.Move(3, 1)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlP, "ca", tcell.KeyEnter)
	waitPicker(t, a)
	if a.prompt != "buildAs" || string(a.input) != "one" || a.job != nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, "app.go", tcell.KeyEnter)
	if a.prompt != "buildAs" || a.problem == "" || a.job != nil {
		t.Fatal(screenText(a))
	}
	const name = "one 東京"
	dest := filepath.Join(a.target.Dir, name)
	press(a, tcell.KeyCtrlU, name, tcell.KeyEnter)
	wait(t, a)
	if a.status != "Built "+dest || a.output != "" || a.paused != nil || a.current() != d {
		t.Fatal(screenText(a), a.items)
	}
	old, err := os.ReadFile(dest)
	if err != nil || len(old) == 0 {
		t.Fatal(err)
	}
	checkOld := func() {
		t.Helper()
		if got, err := os.ReadFile(dest); err != nil || !bytes.Equal(got, old) {
			t.Fatal("lost old executable", err)
		}
	}
	press(a, tcell.KeyCtrlP, "ca", tcell.KeyCtrlU, name, tcell.KeyEnter)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		if s := screenText(a); !strings.Contains(s, "Replace Executable") || !strings.Contains(s, name) {
			t.Fatal(s)
		}
		press(a, tcell.KeyCtrlP, "?")
		if _, body := a.helpTopic(); !strings.Contains(body, dest) {
			t.Fatal(body)
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyEnter)
	if a.prompt != "buildAs" || string(a.input) != name || a.job != nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	checkOld()
	press(a, tcell.KeyCtrlP, "ca", tcell.KeyCtrlU, name, tcell.KeyEnter, "r", tcell.KeyCtrlC)
	wait(t, a)
	if a.status != "Stopped" {
		t.Fatal(screenText(a))
	}
	checkOld()
	d.Insert("x")
	press(a, tcell.KeyCtrlP, "ca", tcell.KeyCtrlU, name, tcell.KeyEnter, "r")
	wait(t, a)
	if a.view != "Messages" || d.dirty() || !strings.Contains(screenText(a), "undefined: xn") {
		t.Fatal(screenText(a))
	}
	checkOld()
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != d || d.Row() != 3 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.view != "Messages" || a.output != "" {
		t.Fatal(screenText(a))
	}
	checkOld()
}

package ide

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestEditingClipboard(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "東京abc")
	a.add(d)
	other := newDocument("other.go", "old")
	a.add(other)
	a.raise(d)
	for range 2 {
		a.key(tcell.NewEventKey(tcell.KeyRight, 0, tcell.ModShift))
	}
	if d.Selection() != "東京" {
		t.Fatal(d.Selection())
	}
	a.draw()
	if glyph, style, _ := a.screen.Get(defaultSourceX+2, 2); glyph != "京" || style != a.palette[selection] {
		t.Fatal("missing selection")
	}
	a.clip.access = func(context.Context, *string) (string, error) { return "", errors.New("failed write") }
	press(a, tcell.KeyCtrlX)
	a.copied(<-a.clip.writing)
	if d.Text() != "abc" || !strings.Contains(a.status, "internal") {
		t.Fatal(d.Text(), a.status)
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlA, tcell.KeyCtrlV, tcell.KeyCtrlV)
	if d.dirty() || other.Text() != "東京東京" {
		t.Fatal(d.Text(), other.Text())
	}
	press(a, tcell.KeyCtrlZ)
	if other.Text() != "東京" {
		t.Fatal(other.Text())
	}
	a.clip.access = func(_ context.Context, selection *string) (string, error) {
		if selection != nil && *selection != "東京" {
			t.Error(*selection)
		}
		return "café", nil
	}
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlC)
	a.copied(<-a.clip.writing)
	if a.clip.internal {
		t.Fatal("clipboard never recovered")
	}
	press(a, tcell.KeyCtrlV)
	a.pasted(<-a.clip.reading)
	if other.Text() != "café" {
		t.Fatal(other.Text())
	}
	press(a, tcell.KeyCtrlV)
	late := a.clip.reading
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	<-late
	if a.clip.reading != nil || d.dirty() {
		t.Fatal("paste followed focus")
	}
}

func TestSearchAcrossWindows(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	one := newDocument("main.go", "flags.Bool")
	two := newDocument("config.go", "東京 東京")
	a.add(one)
	a.add(two)
	a.raise(one)
	press(a, tcell.KeyCtrlF)
	typeText(a, "flags.Bool")
	press(a, tcell.KeyEnter)
	if lo, hi, selected := one.Highlight(0); lo != 0 || hi != 10 || selected {
		t.Fatal(lo, hi, selected)
	}
	typeText(a, "x")
	if one.Text() != "xflags.Bool" {
		t.Fatal(one.Text())
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlF)
	chooseScope(a, "a")
	typeText(a, "東京")
	press(a, tcell.KeyEnter)
	if a.current() != two || two.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlL)
	if two.Col() != 3 {
		t.Fatal(two.Col())
	}
	one.Insert("東京 ")
	replace := func(all bool, with string) {
		t.Helper()
		press(a, tcell.KeyCtrlQ, "a")
		if !strings.Contains(screenText(a), "Current file") {
			t.Fatal(screenText(a))
		}
		if all {
			chooseScope(a, "a")
		}
		typeText(a, "東京")
		press(a, tcell.KeyTab)
		typeText(a, with)
	}
	replace(true, "café")
	changeAllFromNewText(a)
	if text := screenText(a); !strings.Contains(text, "3 replacements in 2 files") || !strings.Contains(text, "main.go *") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc)
	if two.dirty() || one.Text() != "東京 flags.Bool" || a.current() != two {
		t.Fatal("cancel changed buffers")
	}
	replace(true, "café")
	changeAllFromNewText(a)
	press(a, tcell.KeyEnter, tcell.KeyCtrlZ)
	if two.dirty() || one.Text() != "café flags.Bool" {
		t.Fatal(one.Text(), two.Text())
	}
	replace(false, "")
	press(a, tcell.KeyEnter)
	if two.Text() != "東京 " {
		t.Fatal(two.Text())
	}
	replace(false, "x")
	changeAllFromNewText(a)
	if two.Text() != "x " || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestInputOwnsPaste(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.view = "User Screen"
	stopped := false
	a.job = &job{input: make(chan string, 1), running: true, cancel: func() { stopped = true }}
	typeText(a, "cafe")
	press(a, tcell.KeyBackspace2)
	typeText(a, "é")
	press(a, tcell.KeyEnter)
	if line := <-a.job.input; line != "café\n" {
		t.Fatal(line)
	}
	press(a, tcell.KeyCtrlD)
	if _, ok := <-a.job.input; ok {
		t.Fatal("no EOF")
	}
	a.job.eof = false
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "late")
	a.finishJob(update{err: context.Canceled})
	a.inputEvent(tcell.NewEventPaste(false))
	if a.current().dirty() {
		t.Fatal("paste leaked")
	}
	press(a, tcell.KeyCtrlA)
	a.job = &job{cancel: func() { stopped = true }}
	press(a, tcell.KeyCtrlC)
	if !stopped {
		t.Fatal("selection intercepted stop")
	}
	a.job = nil
}

func TestInteractiveRun(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	dir := t.TempDir()
	writeFixture(t, dir, "go.mod", "module example.org/test\ngo 1.22\n")
	path := writeFixture(t, dir, "main.go", `package main
import ("fmt";"bufio";"os")
func main(){
 s:=bufio.NewScanner(os.Stdin)
 for s.Scan(){fmt.Println("got",s.Text())}
}
`)
	d := openPath(t, a, path)
	d.Move(1, 4)
	for _, stop := range []bool{true, false} {
		press(a, tcell.KeyCtrlR)
		timeout := time.After(time.Minute)
		for a.job != nil && !a.acceptingInput() {
			select {
			case u := <-a.updates:
				a.update(u)
			case <-timeout:
				t.Fatal("no input field")
			}
		}
		if !a.acceptingInput() {
			t.Fatal(screenText(a))
		}
		if stop {
			typeText(a, "stale")
			press(a, tcell.KeyCtrlC)
		} else {
			typeText(a, "東京")
			press(a, tcell.KeyEnter, tcell.KeyCtrlD)
		}
		wait(t, a)
		if !stop && (!strings.Contains(a.output, "got 東京") || strings.Contains(a.output, "stale")) {
			t.Fatal(a.output)
		}
		if d.Row() != 1 || d.Col() != 4 || a.current() != d || d.dirty() {
			t.Fatal(screenText(a))
		}
	}
}

func TestMousePasteAndFastTyping(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.clip.access = func(context.Context, *string) (string, error) { return "abc", nil }
	click(a, 8, 0)
	click(a, 12, 6)
	if a.clip.reading == nil {
		t.Fatal("mouse release cancelled Paste")
	}
	typeText(a, "!")
	if a.clip.reading == nil {
		t.Fatal("typing cancelled Paste")
	}
	a.pasted(<-a.clip.reading)
	if !strings.HasPrefix(a.current().Text(), "abc!") {
		t.Fatal(a.current().Text())
	}
}

func TestInputAndModals(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	d.Insert("dirty")
	j := &job{input: make(chan string, 1), running: true}
	a.job = j
	defer func() { a.job = nil }()
	a.view = "User Screen"
	a.key(tcell.NewEventKey(tcell.KeyRune, 'x', tcell.ModAlt))
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	press(a, tcell.KeyCtrlK)
	typeText(a, "s")
	if a.prompt != "" || a.exiting || string(j.line.input) != "qs" || a.prefix.first != 0 {
		t.Fatal("shortcut took program input", screenText(a))
	}
	press(a, tcell.KeyCtrlU, tcell.KeyCtrlP)
	typeText(a, "fx")
	if a.prompt != "discard" || len(j.line.input) != 0 {
		t.Fatal("File > Exit did not start exit review")
	}
	typeText(a, "s")
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "path.go")
	a.inputEvent(tcell.NewEventPaste(false))
	if string(a.input) != "path.go" || len(j.line.input) != 0 {
		t.Fatal("paste missed save prompt")
	}
	press(a, tcell.KeyEsc)
	if a.prompt != "discard" || a.view != "User Screen" || !d.dirty() {
		t.Fatal("lost exit decision over program input")
	}
	press(a, tcell.KeyEsc)
	a.clip.access = func(context.Context, *string) (string, error) { return "value", nil }
	press(a, tcell.KeyCtrlV, tcell.KeyEnter, tcell.KeyCtrlD)
	if a.clip.reading == nil {
		t.Fatal("Enter raced Paste")
	}
	a.pasted(<-a.clip.reading)
	select {
	case text := <-j.input:
		if text != "value\n" {
			t.Fatal(text)
		}
	default:
		t.Fatal("line was not submitted")
	}
	if !j.eof {
		t.Fatal("EOF was not delivered after the pasted line")
	}
}

func TestClipboardFlushOnExit(t *testing.T) {
	isolateState(t)
	a := create(nil)
	var writes []string
	a.clip.access = func(_ context.Context, s *string) (string, error) { writes = append(writes, *s); return "", nil }
	a.add(newDocument("a.go", "A"))
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlC)
	a.add(newDocument("b.go", "B"))
	press(a, tcell.KeyCtrlA, tcell.KeyCtrlX)
	a.shutdown()
	if strings.Join(writes, "") != "AB" {
		t.Fatal(writes)
	}
}

func TestClippedReplacePreview(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	for _, dir := range []string{"one", "two"} {
		a.add(newDocument(dir+"/"+strings.Repeat("long/", 14)+"main.go", "foo"))
	}
	press(a, tcell.KeyCtrlQ, "a")
	chooseScope(a, "a")
	typeText(a, "foo")
	press(a, tcell.KeyTab)
	changeAllFromNewText(a)
	if s := screenText(a); !strings.Contains(s, "#2 ") || !strings.Contains(s, "#3 ") {
		t.Fatal(s)
	}
}

func TestFailedReadDoesNotSendInternalText(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	j := &job{input: make(chan string, 1), running: true}
	a.job = j
	defer func() { a.job = nil }()
	a.view = "User Screen"
	a.clip.text = "old"
	a.clip.access = func(context.Context, *string) (string, error) { return "", errors.New("failed") }
	press(a, tcell.KeyCtrlV, tcell.KeyEnter)
	a.pasted(<-a.clip.reading)
	if len(j.input) != 0 || string(j.line.input) != "old" || !strings.Contains(screenText(a), "internal copy") {
		t.Fatal(screenText(a))
	}
}

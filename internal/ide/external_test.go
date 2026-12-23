package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
)

func externalFixture(t testing.TB) (*app, string) {
	t.Helper()
	isolateState(t)
	root := t.TempDir()
	a := setup(t, 80, 25)
	path := writeFixture(t, root, "one.go", project.Starter())
	a.addOpened(newDocument(path, project.Starter()))
	a.add(newDocument(writeFixture(t, root, "two.go", project.Starter()), project.Starter()))
	return a, path
}

func BenchmarkEditorActivation(b *testing.B) {
	a, _ := externalFixture(b)
	a.draw()
	b.ReportAllocs()
	for b.Loop() {
		a.cycle(1)
		a.scheduleDiskCheck()
		a.draw()
		select {
		case <-a.disk.due:
			a.disk.due = nil
		case r := <-a.disk.done:
			a.finishDiskCheck(r)
		default:
		}
	}
}

func checkActivation(t *testing.T, a *app, prompt promptID) {
	t.Helper()
	a.scheduleDiskCheck()
	if a.disk.due != nil {
		<-a.disk.due
		a.disk.due = nil
		a.scheduleDiskCheck()
	}
	select {
	case r := <-a.disk.done:
		a.finishDiskCheck(r)
	case <-time.After(5 * time.Second):
		t.Fatal("no disk check")
	}
	a.scheduleDiskCheck()
	if a.prompt != prompt || a.disk.done != nil || a.disk.pending {
		t.Fatal("wrong decision or unsettled check", screenText(a))
	}
}

func TestExternalChange(t *testing.T) {
	a, path := externalFixture(t)
	dir := filepath.Dir(path)
	tmp := writeFixture(t, dir, "new", "package main\n")
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	checkActivation(t, a, promptExternal)
	d := a.current()
	for _, size := range [][2]int{{40, 14}, {60, 14}, {132, 43}, {80, 25}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		s := screenText(a)
		for _, label := range []string{"File changed on disk", "one.go", "Keep", "Reload", "Copy"} {
			if !strings.Contains(s, label) {
				t.Error(label, s)
			}
		}
	}
	press(a, "c", "rescue.go", tcell.KeyEsc, tcell.KeyEsc)
	if !a.editable() || d.dirty() || d.Text() != project.Starter() {
		t.Fatal(screenText(a))
	}
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, promptExternal)
	clickModalText(t, a, "« Keep »")
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, "")
	press(a, tcell.KeyCtrlS)
	if a.failedPath != path {
		t.Fatal(screenText(a))
	}
	a.scheduleDiskCheck()
	press(a, tcell.KeyEsc)
	a.scheduleDiskCheck()
	if a.disk.pending || a.disk.done != nil {
		t.Fatal("Esc from conflict Messages reopens recovery")
	}
	writeFixture(t, dir, "one.go", "package next\n")
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, promptExternal)
	press(a, "r")
	if d.Text() != "package next\n" || d.dirty() || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestExternalDirtyRecovery(t *testing.T) {
	a, path := externalFixture(t)
	a.cycle(1)
	d := a.current()
	d.Insert("// my edits\n")
	local := d.Text()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	checkActivation(t, a, promptExternal)
	press(a, "r")
	if a.prompt != promptExternal || !strings.Contains(screenText(a), "File missing") {
		t.Fatal(screenText(a))
	}
	press(a, "c", "rescue.go", tcell.KeyEnter)
	checkFile(t, filepath.Join(filepath.Dir(path), "rescue.go"), local)
	if d.path != path || d.Text() != local || !d.dirty() {
		t.Fatal(screenText(a))
	}
	dir := filepath.Dir(path)
	writeFixture(t, dir, "one.go", "package main\r\n\n")
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, promptExternal)
	press(a, "r", tcell.KeyEnter)
	if a.prompt != promptExternal || d.Text() != local {
		t.Fatal(screenText(a))
	}
	press(a, "rr")
	if d.Text() != "package main\n\n" || d.saved.Endings != project.Mixed || d.dirty() {
		t.Fatal(screenText(a))
	}
	writeFixture(t, dir, "one.go", "package main\n\r\n")
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, promptExternal)
	press(a, tcell.KeyEnter)
	if a.save(d) || a.failedPath != path {
		t.Fatal("Keep accepted changed line endings")
	}
}

func TestExternalStaleChecks(t *testing.T) {
	for name, mutate := range map[string]func(*app){
		"edit":      func(a *app) { a.current().Insert("x") },
		"rename":    func(a *app) { a.current().path += ".old" },
		"window":    func(a *app) { a.cycle(1) },
		"close":     func(a *app) { a.closeCurrent() },
		"workspace": func(a *app) { a.workspacePath += "other" },
		"revision":  func(a *app) { a.current().saved.Endings = project.CRLF },
		"buffer":    func(a *app) { a.current().Buffer = editor.New("other") },
		"paste":     func(a *app) { a.inputEvent(tcell.NewEventPaste(true)) },
		"menu":      func(a *app) { press(a, tcell.KeyCtrlP) },
	} {
		t.Run(name, func(t *testing.T) {
			a, path := externalFixture(t)
			writeFixture(t, filepath.Dir(path), "one.go", "outside")
			a.cycle(1)
			a.scheduleDiskCheck()
			r := <-a.disk.done
			mutate(a)
			if a.finishDiskCheck(r) || a.prompt != "" {
				t.Fatal("stale notice took input")
			}
		})
	}
}

func TestExternalRapidActivation(t *testing.T) {
	a, path := externalFixture(t)
	a.scheduleDiskCheck()
	first := a.disk.done
	writeFixture(t, filepath.Dir(path), "one.go", "outside")
	for range 1001 {
		a.cycle(1)
		a.scheduleDiskCheck()
		if a.disk.done != first || a.disk.request.doc != a.current() || !a.disk.pending {
			t.Fatal("overlapping checks")
		}
	}
	if a.finishDiskCheck(<-first) {
		t.Fatal("superseded check delivered")
	}
	checkActivation(t, a, promptExternal)
	press(a, "k")
	for range 100 {
		a.scheduleDiskCheck()
		if a.disk.done != nil || a.disk.due != nil || a.disk.pending || a.disk.request.doc != nil {
			t.Fatal("idle work")
		}
	}
}

func TestExternalTargetConflict(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	path := filepath.Join(root, "shared/value.go")
	d := openPath(t, a, path)
	waitDiscovery(t, a)
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	press(a, tcell.KeyDown, tcell.KeyEnter)
	wait(t, a)
	if a.output != "two 42\n" {
		t.Fatal(screenText(a))
	}
	target := a.target
	press(a, tcell.KeyEsc)
	d.Insert("// dirty\n")
	src := d.Text()
	writeFixture(t, root, "shared/value.go", strings.Replace(d.saved.Text, "40", "41", 1))
	a.inputEvent(tcell.NewEventFocus(true))
	checkActivation(t, a, promptExternal)
	press(a, "k")
	for _, key := range []tcell.Key{tcell.KeyCtrlS, tcell.KeyCtrlB, tcell.KeyCtrlR} {
		press(a, key)
		wait(t, a)
		if a.failedPath != d.path || d.Text() != src || !d.dirty() || a.target != target || a.view != viewMessages {
			t.Fatal(key, screenText(a))
		}
		press(a, tcell.KeyEsc)
	}
	press(a, tcell.KeyCtrlP, "fd")
	if a.prompt != promptReload {
		t.Fatal(screenText(a))
	}
	press(a, "r", tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "two 43\n" || a.target != target {
		t.Fatal(screenText(a))
	}
}

func TestExternalPendingTyping(t *testing.T) {
	a, path := externalFixture(t)
	a.disk.active = a.current()
	writeFixture(t, filepath.Dir(path), "one.go", "outside")
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	a.scheduleDiskCheck()
	press(a, tcell.KeyDown)
	a.scheduleDiskCheck()
	press(a, tcell.KeyDown, tcell.KeyEsc)
	a.scheduleDiskCheck()
	if a.current().path != path || a.disk.due == nil {
		t.Fatal("lost repeated window navigation")
	}
	press(a, "x")
	a.scheduleDiskCheck()
	if !a.current().dirty() || a.disk.due != nil || a.disk.pending || a.disk.done != nil || a.disk.request.doc != nil {
		t.Fatal("typing did not supersede pending check")
	}
}

func TestExternalFocusDuringFind(t *testing.T) {
	a, path := externalFixture(t)
	a.cycle(1)
	checkActivation(t, a, "")
	press(a, tcell.KeyCtrlF)
	writeFixture(t, filepath.Dir(path), "one.go", "outside")
	a.inputEvent(tcell.NewEventFocus(true))
	a.scheduleDiskCheck()
	if a.prompt != promptFind || !a.disk.pending || a.disk.done != nil {
		t.Fatal("focus check should wait for Find")
	}
	press(a, tcell.KeyEsc)
	checkActivation(t, a, promptExternal)
	press(a, "c")
	a.inputEvent(tcell.NewEventFocus(true))
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	a.scheduleDiskCheck()
	if !a.editable() || a.disk.pending || a.disk.done != nil {
		t.Fatal("focus during recovery reopened the canceled decision")
	}
}

func TestExternalCleanSave(t *testing.T) {
	a, path := externalFixture(t)
	a.cycle(1)
	for range 2 {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		a.inputEvent(tcell.NewEventFocus(true))
		checkActivation(t, a, promptExternal)
		press(a, "k")
		writeFixture(t, filepath.Dir(path), "one.go", project.Starter())
		if !a.save(a.current()) {
			t.Fatal(screenText(a))
		}
	}
}

package ide

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func waitPicker(t *testing.T, a *app) {
	t.Helper()
	timeout := time.After(5 * time.Second)
	for a.results != nil {
		select {
		case result := <-a.results:
			a.applyListing(result)
		case <-timeout:
			t.Fatal("picker timeout", screenText(a))
		}
	}
}

func TestBrowseAndDirectPath(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	sub := filepath.Join(dir, "demo 你好")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	file := fixture(t, sub, "a name.go")
	first := openPath(t, a, fixture(t, dir, "entry.go"))
	typeText(a, "// dirty")
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	root := a.picker.root
	if text := screenText(a); !strings.Contains(text, "demo 你好/") || !strings.Contains(text, "Bksp Parent") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEnter)
	waitPicker(t, a)
	if !strings.Contains(screenText(a), "a name.go") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyBackspace2)
	waitPicker(t, a)
	if a.picker.root != root {
		t.Fatal(a.picker.root)
	}
	typeText(a, "missing folder")
	press(a, tcell.KeyTab)
	if a.results != nil || a.focus != 1 || string(a.input) != "missing folder" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyBacktab)
	press(a, tcell.KeyCtrlB)
	waitPicker(t, a)
	if !strings.Contains(screenText(a), "Cannot read") || string(a.input) != "missing folder" || a.picker.root != root {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU)
	typeText(a, "demo 你好")
	press(a, tcell.KeyCtrlB)
	waitPicker(t, a)
	if len(a.input) > 0 || !strings.Contains(screenText(a), "a name.go") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	second := a.current()
	if second == first || second.name() != "a name.go" || !first.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlO)
	typeText(a, "../entry.go")
	press(a, tcell.KeyEnter)
	if a.current() != first || !first.dirty() {
		t.Fatal(screenText(a))
	}
	if got := openPath(t, a, file); got != second {
		t.Fatal("duplicate window")
	}
}

func TestQuickOpenFromSubpackage(t *testing.T) {
	a := setup(t, 80, 25)
	dir := filepath.Join(t.TempDir(), "demo")
	if _, err := project.New(dir); err != nil {
		t.Fatal(err)
	}
	for _, sub := range []string{"alpha", "beta"} {
		folder := filepath.Join(dir, sub)
		if err := os.Mkdir(folder, 0700); err != nil {
			t.Fatal(err)
		}
		fixture(t, folder, "main.go")
	}
	first := openPath(t, a, filepath.Join(dir, "alpha/main.go"))
	typeText(a, "// dirty")
	press(a, tcell.KeyCtrlT)
	typeText(a, "mnGO")
	waitPicker(t, a)
	if text := screenText(a); !strings.Contains(text, "alpha/main.go") || !strings.Contains(text, "beta/main.go") || a.picker.total != 3 {
		t.Fatal(text)
	}
	press(a, tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
	if filepath.Base(filepath.Dir(a.current().path)) != "beta" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlT)
	waitPicker(t, a)
	typeText(a, "zzz")
	waitPicker(t, a)
	if !strings.Contains(screenText(a), "No matches") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU)
	typeText(a, "alphmo")
	// A fast Enter waits for the latest search, never a stale selection.
	press(a, tcell.KeyEnter)
	waitPicker(t, a)
	if a.current() != first || !first.dirty() || len(a.windows) != 2 || !a.editable() {
		t.Fatal(screenText(a))
	}
}

func TestCancelPickerAndIgnoreStaleScan(t *testing.T) {
	a := setup(t, 40, 14)
	first := openPath(t, a, fixture(t, t.TempDir(), "demo.go"))
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyCtrlT)
	done := make(chan struct{})
	a.scan(func(ctx context.Context) listing {
		<-ctx.Done()
		close(done)
		return listing{err: ctx.Err()}
	})
	press(a, tcell.KeyEsc)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker not canceled")
	}
	if a.results != nil || a.view != "Help" || a.current() != first {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	if text := screenText(a); a.problem != "" || !strings.Contains(text, "demo.go") || !strings.Contains(text, "Esc Cancel") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if !a.editable() {
		t.Fatal("lost editor focus")
	}
}

func TestRecentProjectAndMissingFile(t *testing.T) {
	a := setup(t, 80, 25)
	dir := filepath.Join(t.TempDir(), "demo")
	main, err := project.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	first := openPath(t, a, main)
	path := fixture(t, dir, "gone.go")
	openPath(t, a, path)
	press(a, tcell.KeyCtrlW)
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlE, tcell.KeyEnter)
	if text := screenText(a); !strings.Contains(text, "Missing path") || !strings.Contains(text, "Project") || a.current() != first {
		t.Fatal(text)
	}
	press(a, tcell.KeyDelete, tcell.KeyEnter)
	if !a.editable() || a.current() != first || len(a.windows) != 1 || len(a.recent) != 2 {
		t.Fatal(screenText(a))
	}
}

func TestQueuedPickerSelection(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	first := openPath(t, a, fixture(t, dir, "alfa.go"))
	fixture(t, dir, "beta.go")
	for _, key := range []tcell.Key{tcell.KeyCtrlT, tcell.KeyCtrlO} {
		a.raise(first)
		press(a, key)
		if key == tcell.KeyCtrlT {
			typeText(a, "go")
		}
		press(a, tcell.KeyDown, tcell.KeyEnter)
		waitPicker(t, a)
		if a.current().name() != "beta.go" {
			t.Errorf("key %v lost selection during scan", key)
		}
	}
}

func TestRecentModuleWithoutRootSource(t *testing.T) {
	a := setup(t, 80, 25)
	root := t.TempDir()
	fixture(t, root, "go.mod")
	sub := filepath.Join(root, "library")
	if err := os.Mkdir(sub, 0700); err != nil {
		t.Fatal(err)
	}
	openPath(t, a, fixture(t, sub, "lib.go"))
	press(a, tcell.KeyCtrlW, tcell.KeyCtrlE, tcell.KeyDown, tcell.KeyEnter)
	waitPicker(t, a)
	if a.prompt != "open" || !strings.Contains(screenText(a), "library/") {
		t.Fatal("recent module has no way to select nested sources")
	}
}

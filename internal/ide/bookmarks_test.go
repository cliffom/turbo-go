package ide

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/editor"
)

func checkSlot(t *testing.T, a *app, digit int, want *document, line int) {
	t.Helper()
	if d, n := a.bookmarkLocation(digit); d != want || n != line {
		t.Fatalf("bookmark %d at %p:%d, want %p:%d", digit, d, n, want, line)
	}
}

func TestBookmarkNavigation(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		root := t.TempDir()
		caller := openPath(t, a, writeFixture(t, root, "caller/main.go", strings.Repeat("call\n", 80)+strings.Repeat("x", 95)))
		helper := openPath(t, a, writeFixture(t, root, "helper/main.go", strings.Repeat("code\n", 90)))
		a.execute("tile")
		a.target.Dir = root
		target := a.target
		helper.Move(90, 0)
		helper.Insert("\t\u2003π unsaved\n \t ")
		src := helper.Text()
		a.setBookmark(0)
		helper.Move(90, 4)
		a.setBookmark(9)
		helper.Move(0, 0)
		a.raise(caller)
		caller.Move(80, 90)
		caller.SelectFrom(editor.Position{Row: 80, Col: 88})
		a.draw()
		origin := a.bookmark()
		if origin.left == 0 || origin.top == 0 || !caller.Selected() || !a.jumpBookmark(9) {
			t.Fatal(screenText(a))
		}
		s := screenText(a)
		checkCursor(t, a, a.restored(a.desktop())[helper])
		if a.current() != helper || helper.Row() != 90 || helper.Col() != 2 || !strings.Contains(s, "unsaved") || helper.Text() != src || !helper.dirty() || a.target != target {
			t.Fatal(s)
		}
		dest := a.bookmark()
		a.execute("back")
		a.draw()
		if a.bookmark() != origin || !caller.Selected() {
			t.Fatal("Back lost caller position, viewport or selection")
		}
		if a.jumpBookmark(4) || a.bookmark() != origin || len(a.lang.back) != 0 || len(a.lang.forward) != 1 {
			t.Fatal("missing bookmark changed navigation")
		}
		a.execute("forward")
		a.draw()
		if a.bookmark() != dest || !a.jumpBookmark(0) || helper.Row() != 91 || helper.Col() != 0 {
			t.Fatal("Forward or whitespace jump failed")
		}
		a.execute("back")
		if !a.jumpBookmark(9) || len(a.lang.forward) != 1 || len(a.lang.back) != 1 {
			t.Fatal("unchanged jump changed history")
		}
		helper.SelectFrom(editor.Position{Row: 90})
		if !a.jumpBookmark(9) || helper.Selected() || len(a.lang.forward) != 0 {
			t.Fatal("selection-only jump did not replace Forward")
		}
	}
}

func TestBookmarkReassignment(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	first := newDocument("first.go", "first\ntail")
	a.add(first)
	for digit := range a.bookmarks {
		a.setBookmark(digit)
	}
	old := a.bookmarks[3].id
	first.Move(1, 0)
	first.SelectFrom(editor.Position{})
	first.Erase(false)
	checkSlot(t, a, 3, nil, 0)
	second := newDocument("second.go", "second")
	a.add(second)
	a.setBookmark(3)
	a.clearBookmark(4)
	if a.bookmarks[3].id == old {
		t.Fatal("reused assignment")
	}
	for range 2 {
		first.Undo()
		checkSlot(t, a, 3, second, 1)
		checkSlot(t, a, 4, nil, 0)
		checkSlot(t, a, 5, first, 1)
		first.Redo()
		checkSlot(t, a, 3, second, 1)
		checkSlot(t, a, 5, nil, 0)
	}
}

func TestBookmarkStarterAndSave(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	root := t.TempDir()
	d := a.current()
	d.Move(2, 0)
	a.setBookmark(1)
	other := openPath(t, a, writeFixture(t, root, "other.go", "package other"))
	a.setBookmark(2)
	if !a.jumpBookmark(1) || a.current() != d || d.name() != "NONAME.GO" {
		t.Fatal("lost marked starter")
	}
	submitName(a, tcell.KeyCtrlS, filepath.Join(root, "first.go"))
	checkSlot(t, a, 1, d, 3)
	if a.windowName(d) != "first.go" {
		t.Fatal(screenText(a))
	}
	submitName(a, "fa", "renamed.go")
	checkSlot(t, a, 1, d, 3)
	d.Insert("draft")
	submitName(a, "fc", "copy.go")
	submitName(a, "fa", "other.go")
	if a.problem == "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "fa", tcell.KeyEsc)
	checkSlot(t, a, 1, d, 3)
	if a.windowName(d) != "renamed.go *" || a.current() != d {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlW, tcell.KeyEsc)
	checkSlot(t, a, 1, d, 3)
	stale := a.bookmarks[1]
	press(a, tcell.KeyCtrlW)
	typeText(a, "d")
	checkSlot(t, a, 2, other, 1)
	if a.bookmarks[1].doc != nil {
		t.Fatal("closed document retained")
	}
	openPath(t, a, filepath.Join(root, "copy.go"))
	d.SetBookmark(stale.id)
	a.bookmarks[1] = stale
	before := a.bookmark()
	if a.jumpBookmark(1) || a.bookmark() != before {
		t.Fatal("stale assignment changed focus")
	}
	press(a, tcell.KeyCtrlP, "wo")
	if a.bookmarks != [10]bookmarkSlot{} {
		t.Fatal("Close All retained bookmarks")
	}
}

func TestBookmarkWorkspaceLifetime(t *testing.T) {
	isolateState(t)
	root, other := commandsFixture(t), commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	d := a.current()
	a.setBookmark(8)
	submitName(a, "fw", filepath.Join(root, "missing"))
	finishSwitch(t, a)
	checkSlot(t, a, 8, d, 1)
	press(a, tcell.KeyEsc)
	submitName(a, "fw", other)
	press(a, tcell.KeyEsc)
	finishSwitch(t, a)
	checkSlot(t, a, 8, d, 1)
	submitName(a, "fw", other)
	finishSwitch(t, a)
	if a.current() == d || a.bookmarks != [10]bookmarkSlot{} {
		t.Fatal("switch retained bookmarks")
	}
	a.setBookmark(6)
	exitSession(t, a)
	if a.bookmarks != [10]bookmarkSlot{} {
		t.Fatal("exit retained bookmarks")
	}
	b := launch(t, other, false, 80, 25)
	checkSlot(t, b, 6, nil, 0)
}

func TestBookmarkFormatStatus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "package p\n\n\nvar x=1\n")
	a.add(d)
	d.Move(2, 0)
	a.setBookmark(9)
	a.setBookmark(0)
	d.Move(3, 0)
	a.setBookmark(5)
	d.ToggleBreakpoint()
	press(a, tcell.KeyCtrlG)
	checkSlot(t, a, 5, d, 3)
	checkSlot(t, a, 9, nil, 0)
	checkSlot(t, a, 0, nil, 0)
	if a.status != "Formatted • bookmarks 0,9 cleared" || !d.Marked(3) {
		t.Fatal(screenText(a))
	}
	d.Move(2, 0)
	a.setBookmark(9)
	a.clearBookmark(5)
	press(a, tcell.KeyCtrlZ)
	checkSlot(t, a, 9, d, 4)
	checkSlot(t, a, 0, d, 3)
	checkSlot(t, a, 5, nil, 0)
	press(a, tcell.KeyCtrlY, tcell.KeyCtrlG)
	checkSlot(t, a, 9, d, 3)
	checkSlot(t, a, 0, nil, 0)
	if a.status != "Formatted" {
		t.Fatal(a.status)
	}
}

func TestFormatPartialBreakpointStatus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "package p\nfunc f(){\na()\nb()\nc()\na()\nb()\nc()\nd()\n}")
	a.add(d)
	for _, row := range []int{3, 6, 8} {
		d.Move(row, 0)
		d.ToggleBreakpoint()
	}
	press(a, tcell.KeyCtrlG)
	if !strings.Contains(screenText(a), "Formatted • 2 breakpoints cleared") || d.BreakpointCount() != 1 || !d.Marked(10) {
		t.Fatal(screenText(a))
	}
}

func TestBookmarkFormatTiledStatus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "package main\n\n\nfunc main(){}\n")
	a.add(d)
	a.execute("tile")
	d.Move(2, 0)
	for digit := range a.bookmarks {
		a.setBookmark(digit)
	}
	d.ToggleBreakpoint()
	press(a, tcell.KeyCtrlG)
	for _, size := range []struct {
		w, h int
		want string
	}{
		{80, 25, "Cleared 0123456789 +1 BP"},
		{132, 43, "Marks cleared 0123456789 + 1 BP"},
		{64, 25, "Lost 0123456789+BP"},
	} {
		a.screen.SetSize(size.w, size.h)
		if screen := screenText(a); !strings.Contains(screen, size.want) {
			t.Fatal(screen)
		}
	}
}

func TestBookmarkFormatError(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument("main.go", "package main\nfunc main(\n")
	a.add(d)
	d.Move(1, 0)
	a.setBookmark(4)
	d.ToggleBreakpoint()
	press(a, tcell.KeyCtrlG)
	checkSlot(t, a, 4, d, 2)
	if a.view != "Messages" || d.CanUndo() || !d.Marked(2) {
		t.Fatal(screenText(a))
	}
}

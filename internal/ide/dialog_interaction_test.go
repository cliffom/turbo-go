package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestModalButtonRelease(t *testing.T) {
	isolateState(t)
	for _, label := range []string{"[ Discard ]", "D Discard"} {
		a := setup(t, 80, 25)
		d := openPath(t, a, fixture(t, t.TempDir(), "test.go"))
		typeText(a, "draft")
		press(a, tcell.KeyCtrlW)
		before := screenText(a)
		x, y := modalPosition(t, a, label)
		mouse(a, x, y, tcell.Button1)
		if a.prompt != "discard" || a.current() != d {
			t.Fatal(label, "activated on press")
		}
		if label == "[ Discard ]" {
			nx, ny := modalPosition(t, a, label)
			if nx != x+1 || ny != y {
				t.Fatal("missing pressed state", screenText(a))
			}
			if ch, _, _ := a.screen.Get(x+2, y+1); ch == "▀" {
				t.Fatal("pressed button still casts a shadow")
			}
		}
		mouse(a, 0, 0, tcell.Button1)
		if screenText(a) != before {
			t.Fatal("dragging off did not restore the button")
		}
		mouse(a, 0, 0, tcell.ButtonNone)
		if screenText(a) != before {
			t.Fatal("release outside discarded the edit")
		}
		mouse(a, x, y, tcell.Button1)
		press(a, tcell.KeyCtrlP, "?")
		mouse(a, x, y, tcell.ButtonNone)
		press(a, tcell.KeyEsc)
		if screenText(a) != before {
			t.Fatal("press survived a layer change")
		}
		mouse(a, x, y, tcell.Button1)
		a.screen.SetSize(40, 14)
		mouse(a, x, y, 0)
		a.screen.SetSize(80, 25)
		if screenText(a) != before {
			t.Fatal("resize transferred the press")
		}
		click(a, x, y)
		if a.prompt != "" || a.current() == d {
			t.Fatal("normal click did not discard")
		}
	}
}

func TestDialogCloseBox(t *testing.T) {
	isolateState(t)
	for _, w := range []int{40, 80} {
		a := setup(t, w, 14)
		a.queries = []string{"prior"}
		press(a, tcell.KeyCtrlF)
		typeText(a, "draft")
		before := screenText(a)
		press(a, tcell.KeyDown)
		x, y := modalPosition(t, a, "[■]")
		click(a, x-1, y)
		click(a, x+3, y)
		if a.history == nil {
			t.Fatal("close box extended into the frame")
		}
		clickModalText(t, a, "[■]")
		if screenText(a) != before {
			t.Fatal("history close lost field")
		}
		press(a, tcell.KeyCtrlP, "??")
		clickModalText(t, a, "[■]")
		if a.topic == nil || a.topic.shortcuts {
			t.Fatal("lost help")
		}
		clickModalText(t, a, "[■]")
		press(a, tcell.KeyEsc)
		if screenText(a) != before {
			t.Fatal("help close lost draft")
		}
		clickModalText(t, a, "[■]")
		if a.prompt != "" {
			t.Fatal("dialog still open")
		}
	}
}

func TestPickerDoubleClick(t *testing.T) {
	isolateState(t)
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	openPath(t, a, fixture(t, dir, "entry.go"))
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	file := fixture(t, folder, "nested.go")
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	clickModalText(t, a, "folder/")
	a.mouse.lastWhen = a.mouse.lastWhen.Add(-time.Second)
	clickModalText(t, a, "folder/")
	if a.results != nil || a.prompt != "open" {
		t.Fatal("two slow clicks opened a folder")
	}
	clickModalText(t, a, "folder/")
	waitPicker(t, a)
	if a.picker == nil || a.picker.root != folder {
		t.Fatal("did not enter folder", screenText(a))
	}
	clickModalText(t, a, "nested.go")
	if a.prompt != "open" {
		t.Fatal("click carried into new folder")
	}
	clickModalText(t, a, "nested.go")
	if a.current().path != file || a.prompt != "" {
		t.Fatal("did not open file")
	}
}

func TestNestedSaveAsReturnsToReview(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := a.current()
	typeText(a, "draft")
	press(a, tcell.KeyCtrlW)
	before := screenText(a)
	press(a, tcell.KeyEnter)
	typeText(a, "draft.go")
	press(a, tcell.KeyEsc)
	if a.batch == nil || a.prompt != "discard" || screenText(a) != before {
		t.Fatal("Esc skipped unsaved decision")
	}
	press(a, tcell.KeyEsc)
	if a.batch != nil || !d.dirty() || a.current() != d {
		t.Fatal("second Esc lost edits")
	}
	press(a, tcell.KeyCtrlW, tcell.KeyEnter)
	path := filepath.Join(t.TempDir(), "test.go")
	typeText(a, path)
	press(a, tcell.KeyEnter)
	checkFile(t, path, d.Text())
	if a.batch != nil || a.prompt != "" || a.current() == d {
		t.Fatal("save did not finish close")
	}
}

func TestResultTabCancelsNotice(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	writeFixture(t, root, "a.txt", "needle")
	a.workspacePath = root
	press(a, tcell.KeyCtrlQ, "i")
	typeText(a, "needle")
	press(a, tcell.KeyEnter)
	waitFileSearch(t, a)
	press(a, tcell.KeyEnter)
	if a.navigation == nil || !strings.Contains(screenText(a), "Opening…") {
		t.Fatal("did not start opening")
	}
	read := a.navigation
	press(a, tcell.KeyTab)
	<-read
	if a.navigation != nil || strings.Contains(screenText(a), "Opening…") || a.focus != 1 {
		t.Fatal("stale progress after Tab")
	}
}

func TestReplacementIntent(t *testing.T) {
	isolateState(t)
	for _, width := range []int{40, 80} {
		a := setup(t, width, 14)
		suffix := strings.Repeat("東京", 20)
		a.dialogState = dialogState{prompt: "confirmReplace", searchOptions: search{query: "Old" + suffix}, preview: []replacement{{doc: a.current()}}}
		preview := func(value string) string {
			a.newText = textField{input: []rune(value)}
			return a.previewForm().lines[0]
		}
		if preview("") == preview("(delete)") || !strings.Contains(preview("(delete)"), `"(delete)"`) {
			t.Error("ambiguous deletion", preview("(delete)"))
		}
		if s := preview("New" + suffix); !strings.Contains(s, "Old") || !strings.Contains(s, "New") || widthOf(s) > width-6 {
			t.Error("hidden rename", s)
		}
		a.searchOptions.query = suffix + "old" + suffix
		if s := preview(suffix + "new" + suffix); !strings.Contains(s, "old") || !strings.Contains(s, "new") || widthOf(s) > width-6 {
			t.Error("hidden middle", s)
		}
	}
}

func TestDistinguishLongRows(t *testing.T) {
	isolateState(t)
	for _, w := range []int{40, 80} {
		a := setup(t, w, 14)
		tail := strings.Repeat("東京/", 24) + "settings.json"
		p := &picker{root: "/repo", rows: []project.Item{{Path: "one/" + tail}, {Path: "two/" + tail}}, total: 2}
		a.dialogState = dialogState{prompt: "quick", picker: p}
		check := func() {
			s := screenText(a)
			if !strings.Contains(s, "one") || !strings.Contains(s, "two") {
				t.Error("same clipped rows", s)
			}
			press(a, tcell.KeyDown, tcell.KeyCtrlP, "?")
			_, body := a.helpTopic()
			if !strings.Contains(body, "two/"+tail) {
				t.Error("missing selected path", body)
			}
			press(a, tcell.KeyEsc)
		}
		check()
		a.dialogState = dialogState{prompt: "fileResults"}
		a.files = &fileResults{root: "/repo", hits: []fileHit{{relative: "one/" + tail, path: "/repo/one/" + tail}, {relative: "two/" + tail, path: "/repo/two/" + tail}}}
		check()
	}
}

func TestActiveDialogMnemonics(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlF)
	check := func(label string, on bool) {
		t.Helper()
		x, y := modalPosition(t, a, label)
		_, st, _ := a.screen.Get(x, y)
		_, _, attrs := st.Decompose()
		if (attrs&tcell.AttrUnderline != 0) != on {
			t.Errorf("focus %d: %q underline should be %v", a.focus, label, on)
		}
	}
	check("Case sensitive", false)
	check("OK »", false)
	press(a, tcell.KeyTab)
	check("Case sensitive", true)
	check("Backward", false)
	check("OK »", true)
	press(a, tcell.KeyTab)
	check("Case sensitive", false)
	check("Backward", true)
}

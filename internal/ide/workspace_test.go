package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func fixture(t *testing.T, dir, name string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("package main\n"), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func openPath(t *testing.T, a *app, path string) *document {
	t.Helper()
	press(a, tcell.KeyCtrlO)
	typeText(a, path)
	press(a, tcell.KeyEnter)
	if a.prompt != "" || a.view != "" {
		t.Fatal(screenText(a))
	}
	return a.current()
}

func TestReopenPreservesDocument(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	path := fixture(t, dir, "main.go")
	first := openPath(t, a, path)
	first.Insert(strings.Repeat("// line\n", 50) + strings.Repeat("字", 80))
	first.ToggleBreakpoint()
	first.Insert("x")
	first.Undo()
	a.draw()
	row, col, top, left := first.Row(), first.Col(), first.top, first.left
	second := openPath(t, a, fixture(t, dir, "helper.go"))
	typeText(a, "// other")
	if second == first || second.Marked(row+1) || second.top != 0 || second.left != 0 {
		t.Fatal("second window inherited editor state")
	}
	link := filepath.Join(dir, "alias")
	if err := os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	for _, alias := range []string{link, dir, path} {
		got := openPath(t, a, alias)
		if got != first || len(a.windows) != 2 || !got.Marked(row+1) || !got.CanRedo() || !got.dirty() ||
			got.Row() != row || got.Col() != col || got.top != top || got.left != left {
			t.Fatal("lost document state on reopen", alias)
		}
	}
	press(a, tcell.KeyCtrlY)
	if !strings.Contains(first.Text(), "字x") || !strings.HasPrefix(second.Text(), "// other") {
		t.Fatal("history crossed windows")
	}
}

func TestBatchReview(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	first := openPath(t, a, fixture(t, dir, "one.go"))
	typeText(a, "// first")
	second := openPath(t, a, fixture(t, dir, "two.go"))
	typeText(a, "// second")

	a.execute("closeAll")
	if !strings.Contains(screenText(a), "one.go") {
		t.Fatal("missing filename")
	}
	typeText(a, "y")
	if a.prompt != "discard" || a.current() != first {
		t.Fatal("an unlisted key discarded the first document")
	}
	typeText(a, "d")
	if a.current() != second || a.prompt != "discard" {
		t.Fatal("expected second prompt")
	}
	press(a, tcell.KeyEsc)
	if a.current() != second || len(a.windows) != 2 || !first.dirty() || !second.dirty() {
		t.Fatal("cancellation discarded edits")
	}

	a.execute("closeAll")
	typeText(a, "sd")
	if len(a.windows) != 1 || a.current().path != "" || !a.editable() {
		t.Fatal("no usable scratch after close")
	}
	for d, want := range map[*document]string{first: first.Text(), second: "package main\n"} {
		data, err := os.ReadFile(d.path)
		if err != nil || string(data) != want {
			t.Fatal(d.path, string(data), err)
		}
	}
}

func TestBuildSavesSiblingsAndReusesDiagnosticWindow(t *testing.T) {
	a := setup(t, 80, 25)
	root := t.TempDir()
	dir := filepath.Join(root, "demo")
	if _, err := project.New(dir); err != nil {
		t.Fatal(err)
	}
	other := openPath(t, a, fixture(t, root, "other.go"))
	typeText(a, "// unrelated")
	sibling := openPath(t, a, fixture(t, dir, "helper.go"))
	sibling.Move(1, 0)
	sibling.Insert("var x = missingName")
	main := openPath(t, a, dir)
	// The first window belongs to another project. Select this module.
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if a.current() != main || sibling.dirty() || !other.dirty() || !strings.Contains(screenText(a), "undefined: missingName") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	if a.current() != sibling || len(a.windows) != 3 || sibling.Row() != 1 || sibling.Col() != 8 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ)
	if sibling.Text() != "package main\n" {
		t.Fatal("diagnostic jump lost undo history")
	}
}

func TestSaveAllConflict(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	dir := t.TempDir()
	first := openPath(t, a, fixture(t, dir, "first.go"))
	first.Insert("// saved first\n")
	d := openPath(t, a, fixture(t, dir, "conflict.go"))
	waitDiscovery(t, a)
	if a.target.Dir == "" {
		t.Fatal("expected a standalone target")
	}
	typeText(a, "// IDE")
	other := openPath(t, a, fixture(t, dir, "second.go"))
	typeText(a, "// unsaved")
	if err := os.WriteFile(d.path, []byte("// external"), 0644); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlP, "fl")
	checkFile(t, first.path, first.Text())
	if first.dirty() || a.current() != d || a.batch != nil || !strings.Contains(screenText(a), "Cannot save conflict.go") ||
		!d.dirty() || !other.dirty() {
		t.Fatal(screenText(a))
	}
	data, err := os.ReadFile(d.path)
	if err != nil || string(data) != "// external" {
		t.Fatal("overwrote external changes", err)
	}
	press(a, tcell.KeyEsc)
	a.raise(other)
	a.execute("run")
	wait(t, a)
	if a.job != nil || a.current() != d || !d.dirty() || !strings.Contains(screenText(a), "Cannot save conflict.go") || a.output != "" {
		t.Fatal("ran with a save conflict", screenText(a), a.items)
	}
}

func TestScratchSaveAll(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	scratch := a.current()
	typeText(a, "// scratch")
	next := openPath(t, a, fixture(t, dir, "next.go"))
	typeText(a, "// second")
	press(a, tcell.KeyCtrlP, "fl")
	if a.prompt != "save" || a.current() != scratch {
		t.Fatal("did not ask for scratch filename")
	}
	press(a, tcell.KeyEsc)
	if a.current() != next || !scratch.dirty() || !next.dirty() {
		t.Fatal("lost scratch on cancel")
	}
	a.execute("saveAll")
	typeText(a, filepath.Join(dir, "scratch.go"))
	press(a, tcell.KeyEnter)
	if a.current() != next || len(a.windows) != 2 || scratch.dirty() || next.dirty() {
		t.Fatal("save all failed")
	}
	for _, d := range a.windows {
		data, err := os.ReadFile(d.path)
		if err != nil || string(data) != d.Text() {
			t.Fatal("saved different text", d.path, err)
		}
	}
}

func TestPackageSaveScope(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	for _, name := range []string{"notes.txt", "main_test.go", "_ignored.go", ".hidden.go"} {
		openPath(t, a, fixture(t, dir, name))
		typeText(a, "// draft")
	}
	sibling := openPath(t, a, fixture(t, dir, "helper.go"))
	main := openPath(t, a, fixture(t, dir, "main.go"))
	main.Move(1, 0)
	main.Insert("func main(){}")
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if a.status != "Build successful" || main.dirty() || a.current() != main {
		t.Fatal("could not prepare build")
	}
	for _, d := range a.windows[:4] {
		if data, err := os.ReadFile(d.path); err != nil || string(data) != "package main\n" || !d.dirty() {
			t.Errorf("building saved an unrelated draft in %s", d.path)
		}
	}
	if err := os.WriteFile(sibling.path, []byte("// external"), 0644); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if a.view != "Messages" || a.current() != sibling || !strings.Contains(screenText(a), "changed on disk") {
		t.Fatal("build would use source different from the open sibling")
	}
}

func TestSaveAsRespectsOpenPath(t *testing.T) {
	a := setup(t, 80, 25)
	scratch := a.current()
	typeText(a, "// first")
	dir := t.TempDir()
	file := openPath(t, a, fixture(t, dir, "gone.go"))
	typeText(a, "// second")
	if err := os.Remove(file.path); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "parent")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlS)
	typeText(a, filepath.Join(link, "gone.go"))
	press(a, tcell.KeyEnter)
	if a.current() != scratch || a.prompt != "save" || !strings.Contains(a.problem, "open") || scratch.path != "" || !file.dirty() {
		t.Fatal("Save As reused an open document's path")
	}
	if _, err := os.Stat(file.path); !os.IsNotExist(err) {
		t.Fatal("created a file before checking the workspace", err)
	}
}

func TestCaseAliasReusesBuffer(t *testing.T) {
	a := setup(t, 80, 25)
	dir := t.TempDir()
	d := openPath(t, a, fixture(t, dir, "main.go"))
	typeText(a, "// unsaved")
	alias := filepath.Join(dir, "MAIN.go")
	if _, err := os.Stat(alias); os.IsNotExist(err) {
		t.Skip("case-sensitive filesystem")
	}
	if got := openPath(t, a, alias); got != d || !got.dirty() || len(a.windows) != 1 {
		t.Fatal("two buffers for one file")
	}
}

func TestExitReviewKeepsRunningDocument(t *testing.T) {
	a := setup(t, 80, 25)
	d := openPath(t, a, fixture(t, t.TempDir(), "other.go"))
	typeText(a, "// dirty")
	main := openPath(t, a, fixture(t, t.TempDir(), "main.go"))
	if err := os.WriteFile(d.path, []byte("// external"), 0600); err != nil {
		t.Fatal(err)
	}
	a.job = &job{action: "run"}
	defer func() { a.job = nil }()
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	if a.current() != main || !strings.Contains(screenText(a), "other.go") {
		t.Error("review stole focus from the running program")
	}
	typeText(a, "s")
	if a.current() != main || a.batch != nil || a.exiting || !d.dirty() || a.view != "Messages" {
		t.Fatal("save conflict detached the active job from its source")
	}
}

func TestCancelCloseRestoresView(t *testing.T) {
	a := setup(t, 80, 25)
	typeText(a, "// scratch")
	a.messages("demo.go:1:2: test")
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyPgDn)
	before := screenText(a)
	press(a, tcell.KeyCtrlW)
	typeText(a, "s")
	press(a, tcell.KeyEsc)
	if a.prompt != "discard" || a.view != "Help" {
		t.Fatal("lost close decision over Help")
	}
	press(a, tcell.KeyEsc)
	if a.view != "Help" || screenText(a) != before {
		t.Fatal("cancel lost previous Help page")
	}
	press(a, tcell.KeyEsc)
	if a.view != "Messages" {
		t.Fatal("cancel lost diagnostics")
	}
}

func TestLongDiscardNamesRemainDistinct(t *testing.T) {
	a := setup(t, 40, 14)
	name := strings.Repeat("file", 15) + ".go"
	for range 2 {
		openPath(t, a, fixture(t, t.TempDir(), name))
		typeText(a, "// draft")
	}
	press(a, tcell.KeyCtrlP, "wo")
	title := func() string {
		t.Helper()
		for _, row := range strings.Split(screenText(a), "\n") {
			if strings.Contains(row, "Unsaved • #") {
				return row
			}
		}
		t.Fatal(screenText(a))
		return ""
	}
	first := title()
	typeText(a, "d")
	second := title()
	if first == second {
		t.Fatal("indistinguishable discard questions", first)
	}
}

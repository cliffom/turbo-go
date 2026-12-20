package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
)

func isolateState(t testing.TB) string {
	t.Helper()
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("GOCACHE") == "" {
		t.Setenv("GOCACHE", filepath.Join(cache, "go-build"))
	}
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	// Delve 1.27.2 migrates the real account's ~/.dlv into a fresh XDG
	// directory even with HOME set. Block creation of that directory so
	// DAP runs with defaults instead of moving files into t.TempDir().
	writeFixture(t, dir, "dlv", "")
	t.Setenv("GOWORK", "auto")
	// A fresh HOME can start a detached Go telemetry helper that races
	// TempDir cleanup after a short-lived or cancelled discovery.
	telemetry := filepath.Join(dir, "telemetry")
	writeFixture(t, telemetry, "mode", "off\n")
	t.Setenv("TEST_TELEMETRY_DIR", telemetry)
	cfg, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Join(cfg, "turbo-go", "workspaces")
}

func launch(t *testing.T, path string, clean bool, w, h int) *app {
	t.Helper()
	a := setup(t, w, h)
	a.beginStartup(t.Context(), path, clean)
	select {
	case r := <-a.startup:
		if err := a.applyStartup(r); err != nil {
			t.Fatal(err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("startup timed out")
	}
	return a
}

// Most workspace tests start from the editor behind the directory picker.
func dismissQuickOpen(t *testing.T, a *app) {
	t.Helper()
	if a.prompt != promptQuick {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	requireBlankEditor(t, a)
}

func restoreWorkspace(t *testing.T, path string, w, h int) *app {
	t.Helper()
	a := setup(t, w, h)
	submitName(a, "fw", path)
	finishSwitch(t, a)
	if a.workspacePath == "" {
		t.Fatal(screenText(a))
	}
	return a
}

func exitSession(t *testing.T, a *app) {
	t.Helper()
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	if !a.exiting {
		t.Fatal(screenText(a))
	}
	if err := a.persist(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func TestLiteralProjectDirectory(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "demo[1]")
	writeFixture(t, root, "demo1/go.mod", "module example.org/sibling\n")
	writeFixture(t, root, "demo1/main.go", "package main\nfunc main(){println(\"sibling\")}\n")
	writeFixture(t, dir, "go.mod", "module example.org/requested\n")
	const src = "package main\nfunc main(){println(\"requested\")}\n"
	path := writeFixture(t, dir, "main.go", src)
	checkProject := func(t *testing.T, a *app) {
		t.Helper()
		if a.discovery != nil {
			waitDiscovery(t, a)
		}
		if a.current().path != path || a.current().Text() != src || a.target.Dir != dir {
			t.Fatal(a.current().path, a.target, screenText(a))
		}
	}
	t.Run("startup and reopen", func(t *testing.T) {
		isolateState(t)
		a := launch(t, dir, false, 80, 25)
		checkProject(t, a)
		exitSession(t, a)
		checkProject(t, restoreWorkspace(t, dir, 80, 25))
	})
	t.Run("open, recent and switch", func(t *testing.T) {
		isolateState(t)
		a := launch(t, commandsFixture(t), false, 80, 25)
		dismissQuickOpen(t, a)
		openPath(t, a, "go.mod")
		press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
		waitPicker(t, a)
		target := a.target
		if target.Label() != "./cmd/two" {
			t.Fatal(screenText(a))
		}
		openPath(t, a, dir)
		if a.current().path != path || a.current().Text() != src || a.target != target {
			t.Fatal("F3", screenText(a))
		}
		// Close the file and choose the module below it in Open Recent.
		press(a, tcell.KeyCtrlW, tcell.KeyCtrlE, tcell.KeyDown, tcell.KeyEnter)
		if a.current().path != path || a.current().Text() != src || a.target != target {
			t.Fatal("Open Recent", screenText(a))
		}
		submitName(a, "fw", dir)
		finishSwitch(t, a)
		checkProject(t, a)
	})
}

func TestSessionRoundTrip(t *testing.T) {
	state := isolateState(t)
	root := commandsFixture(t)
	shared := filepath.Join(root, "shared/value.go")
	f, err := os.OpenFile(shared, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(strings.Repeat("//\t界 "+strings.Repeat("z", 120)+"\n", 80)); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	a := launch(t, root, false, 132, 43)
	dismissQuickOpen(t, a)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	if a.target.Label() != "./cmd/two" {
		t.Fatal(screenText(a))
	}
	first := openPath(t, a, "go.mod")
	first.Move(0, 3)
	d := openPath(t, a, shared)
	openPath(t, a, filepath.Join(root, "cmd/one/app.go"))
	press(a, tcell.KeyCtrlQ, tcell.KeyUp, tcell.KeyCtrlP, "wt", tcell.KeyCtrlP, "ws", tcell.KeyLeft, tcell.KeyTab, tcell.KeyLeft, tcell.KeyEnter)
	d.Move(70, 110)
	a.draw()
	rect := a.custom[d]
	if rect.Empty() || d.top == 0 || d.left == 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "z")
	before := screenText(a)
	exitSession(t, a)
	files, err := filepath.Glob(filepath.Join(state, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	b := launch(t, root, false, 132, 43)
	waitDiscovery(t, b)
	doc := b.current()
	if !b.maximized || !b.tiled || b.custom[doc] != rect || b.windows[1] != doc || doc.path != d.path || doc.Row() != 70 || doc.Col() != 110 || doc.top != d.top || doc.left != d.left || b.windows[0].Col() != 3 || screenText(b) != before {
		t.Fatalf("before\n%s\nafter\n%s", before, screenText(b))
	}
	press(b, tcell.KeyCtrlQ, "z", tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlQ, tcell.KeyUp, tcell.KeyCtrlB)
	wait(t, b)
	if b.status != "Build successful" || b.current() != doc {
		t.Fatal(screenText(b))
	}
	press(b, tcell.KeyCtrlR)
	wait(t, b)
	if b.output != "two 42\n" || b.current() != doc {
		t.Fatal(screenText(b), b.items)
	}
	c := restoreWorkspace(t, root, 80, 25)
	press(c, tcell.KeyCtrlQ, "z")
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		s := c.screen.(tcell.SimulationScreen)
		s.SetSize(size[0], size[1])
		c.draw()
		x, y, on := s.GetCursor()
		if !on || x < 0 || y < 1 || x >= size[0] || y >= size[1]-1 || c.current().path != d.path {
			t.Fatal(x, y, on, screenText(c))
		}
	}
	if got := c.restored(c.desktop())[c.current()]; got != rect {
		t.Fatal(got, rect)
	}
	press(c, tcell.KeyCtrlW)
	if c.current() != c.windows[1] {
		t.Fatal("lost focus stack")
	}
}

func TestSessionIdentity(t *testing.T) {
	isolateState(t)
	root := filepath.Join(t.TempDir(), "Go Space")
	writeFixture(t, root, "go.work", "go 1.22\nuse (\n ./one\n ./two\n)\n")
	for _, name := range []string{"one", "two"} {
		writeFixture(t, root, name+"/go.mod", "module example.org/"+name+"\ngo 1.22\n")
		writeFixture(t, root, name+"/main.go", "package main\nfunc main(){}\n")
	}
	t.Chdir(root)
	a := launch(t, ".", false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.work")
	one := openPath(t, a, "one/main.go")
	two := openPath(t, a, "../two/main.go")
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlP, "wa", tcell.KeyCtrlQ, tcell.KeyUp)
	one.Move(1, 5)
	exitSession(t, a)
	other := commandsFixture(t)
	b := launch(t, other, false, 80, 25)
	dismissQuickOpen(t, b)
	openPath(t, b, "go.mod")
	if len(b.windows) != 1 || b.current().path == one.path {
		t.Fatal(screenText(b))
	}
	openPath(t, b, filepath.Join(other, "shared/value.go"))
	exitSession(t, b)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	paths := []string{link, filepath.Join(root, "two")}
	alias := filepath.Join(filepath.Dir(root), "GO SPACE")
	if _, err := os.Stat(alias); err == nil {
		paths = append(paths, alias)
	}
	for _, path := range paths {
		c := restoreWorkspace(t, path, 80, 25)
		waitDiscovery(t, c)
		if len(c.windows) != 3 || c.current().path != one.path || c.current().Col() != 5 || c.tiled || c.maximized || c.target.Label() != "./two" || c.recent[0].Path != two.path || !strings.Contains(screenText(c), "one/main.go") {
			t.Fatal(path, c.target, c.recent, screenText(c))
		}
	}
	c := launch(t, two.path, false, 80, 25)
	if c.current().path != two.path || len(c.windows) != 3 {
		t.Fatal(screenText(c))
	}
	fresh := launch(t, root, true, 80, 25)
	dismissQuickOpen(t, fresh)
	waitDiscovery(t, fresh)
	if !fresh.maximized || len(fresh.windows) != 1 || fresh.target.Dir != "" {
		t.Fatal(screenText(fresh))
	}
	scratch := launch(t, "", false, 80, 25)
	typeText(scratch, "draft")
	if scratch.current().path != "" || !scratch.current().dirty() || scratch.discovery != nil {
		t.Fatal(screenText(scratch))
	}
	again := restoreWorkspace(t, other, 80, 25)
	if len(again.windows) != 2 || again.current().name() != "value.go" {
		t.Fatal(screenText(again))
	}
}

func TestStaleSessionTarget(t *testing.T) {
	for _, change := range []string{"removed", "module"} {
		t.Run(change, func(t *testing.T) {
			isolateState(t)
			root := commandsFixture(t)
			a := launch(t, root, false, 80, 25)
			dismissQuickOpen(t, a)
			press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
			waitPicker(t, a)
			exitSession(t, a)
			if change == "removed" {
				if err := os.Rename(filepath.Join(root, "cmd/two/app.go"), filepath.Join(root, "cmd/two/app.old")); err != nil {
					t.Fatal(err)
				}
			} else {
				writeFixture(t, root, "go.mod", "module example.org/replacement\ngo 1.22\n")
			}
			for _, early := range []bool{true, false} {
				b := launch(t, root, false, 80, 25)
				dismissQuickOpen(t, b)
				if !early {
					waitDiscovery(t, b)
				}
				press(b, tcell.KeyCtrlR)
				wait(t, b)
				if b.output != "" || b.target.Dir != "" || b.view != "Messages" || !strings.Contains(screenText(b), "saved target unavailable: ./cmd/two") {
					t.Fatal(screenText(b), b.items)
				}
				press(b, tcell.KeyEsc)
				exitSession(t, b)
			}
			c := launch(t, root, false, 80, 25)
			dismissQuickOpen(t, c)
			old := c.discovery
			press(c, tcell.KeyCtrlP, "ct", tcell.KeyHome, tcell.KeyEnter)
			waitPicker(t, c)
			<-old
			if c.target.Label() != "./cmd/one" || c.discovery != nil || c.savedTarget.Dir != "" {
				t.Fatal(screenText(c))
			}
		})
	}
}

func TestSessionExclusionsAndRecovery(t *testing.T) {
	dir := isolateState(t)
	root := commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	waitDiscovery(t, a)
	file := writeFixture(t, root, "kept.txt", "private source\nsecond line\nlong last line")
	d := openPath(t, a, file)
	d.Move(2, 10)
	d.top, d.left = 2, 8
	d.ToggleBreakpoint()
	removed := writeFixture(t, root, "missing.txt", "old")
	openPath(t, a, removed)
	bad := writeFixture(t, root, "bad.txt", "old")
	openPath(t, a, bad)
	a.raise(d)
	d.Insert("unsaved-secret")
	a.output = "private-output"
	a.items = []string{"private-message"}
	a.source = newDocument(filepath.Join(root, "debug-only.go"), "private-frame")
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	press(a, tcell.KeyEsc)
	if err := a.persist(t.Context()); err != nil || a.exiting || !d.dirty() {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("saved on cancel", err)
	}
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	typeText(a, "d")
	if err := a.persist(t.Context()); err != nil || !a.exiting {
		t.Fatal(err)
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private source", "unsaved-secret", "private-output", "private-message", "debug-only", "private-frame", "Breakpoint"} {
		if strings.Contains(string(data), secret) {
			t.Fatal("persisted", secret)
		}
	}
	if data, err := os.ReadFile(file); err != nil || strings.Contains(string(data), "unsaved-secret") {
		t.Fatal("wrote source", err)
	}
	if err := os.Remove(removed); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, root, "kept.txt", "x")
	writeFixture(t, root, filepath.Base(bad), "\x00")
	b := restoreWorkspace(t, root, 80, 25)
	got := b.current()
	if len(b.windows) != 2 || got.path != d.path || got.Row() != 0 || got.Col() != 1 || got.top != 0 || got.left != 1 || got.CanUndo() || len(got.Breakpoints()) != 0 || b.source != nil || b.job != nil || b.output != "" {
		t.Fatal(screenText(b))
	}
	for _, invalid := range []string{"{", `{"Version":99}`} {
		writeFixture(t, dir, filepath.Base(files[0]), invalid)
		c := launch(t, root, false, 80, 25)
		dismissQuickOpen(t, c)
		if len(c.windows) != 1 || !c.editable() || !strings.Contains(c.status, "unavailable") {
			t.Fatal(screenText(c))
		}
		exitSession(t, c)
		if data, err := os.ReadFile(files[0]); err != nil || string(data) != invalid {
			t.Fatal("overwrote invalid state", err)
		}
	}
}

func requireBlankEditor(t *testing.T, a *app) {
	t.Helper()
	d := a.current()
	if len(a.windows) != 1 || d.path != "" || d.Text() != "" || d.dirty() || d.CanUndo() || d.CanRedo() ||
		d.Row() != 0 || d.Col() != 0 || !a.sourceFocused() || !a.editable() {
		t.Fatal(screenText(a))
	}
	a.draw()
	if _, _, visible := a.screen.(tcell.SimulationScreen).GetCursor(); !visible {
		t.Fatal("missing insertion cursor")
	}
}

func TestBlankEditor(t *testing.T) {
	isolateState(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Chdir(root)
	writeFixture(t, root, "go.mod", "module example.org/blank\n")
	main := fixture(t, root, "main.go")
	other := fixture(t, root, "other.go")

	a := launch(t, "", false, 80, 25)
	requireBlankEditor(t, a)
	exitSession(t, a)
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 3 {
		t.Fatal(entries, err)
	}
	a = launch(t, "main.go", false, 80, 25)
	if len(a.windows) != 1 || a.current().path != main {
		t.Fatal(screenText(a))
	}
	openPath(t, a, other)
	press(a, "draft", tcell.KeyCtrlP, "fp", tcell.KeyEsc)
	if a.switching || len(a.windows) != 2 || !a.current().dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fpd")
	finishSwitch(t, a)
	requireBlankEditor(t, a)
	for _, path := range []string{".", root + "/"} {
		a = launch(t, path, false, 80, 25)
		if len(a.windows) != 2 || a.current().path != other {
			t.Fatal(screenText(a))
		}
		exitSession(t, a)
	}
	a = launch(t, "main.go", false, 80, 25)
	if len(a.windows) != 2 || a.current().path != main || a.windows[1].path != other {
		t.Fatal(screenText(a))
	}
	if clean := launch(t, ".", true, 80, 25); len(clean.windows) != 1 || clean.current().path != main {
		t.Fatal(screenText(clean))
	}
	missing := loadStartup(t.Context(), "missing.go", false)
	if missing.err == nil || !strings.Contains(missing.err.Error(), "missing.go") {
		t.Fatalf("missing launch path: %v", missing.err)
	}

	a = launch(t, "", false, 40, 14)
	requireBlankEditor(t, a)
	openPath(t, a, main)
	press(a, tcell.KeyCtrlW)
	requireBlankEditor(t, a)
	draft := a.current()
	press(a, "界")
	openPath(t, a, other)
	if len(a.windows) != 2 || a.windows[0] != draft || draft.Text() != "界" || !draft.dirty() {
		t.Fatal(screenText(a))
	}
}

func TestDirectoryLaunch(t *testing.T) {
	isolateState(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "repo")
	writeFixture(t, dir, "go.mod", "module example.org/repo\n")
	writeFixture(t, dir, "cmd/keydiag/main.go", "package main\nfunc main() {}\n")
	main := writeFixture(t, dir, "cmd/tgo/main.go", "package main\nfunc main() {}\n")
	for _, path := range []string{".", "repo/", dir} {
		if path == "." {
			t.Chdir(dir)
		} else {
			t.Chdir(root)
		}
		a := launch(t, path, false, 80, 25)
		waitPicker(t, a)
		if a.prompt != promptQuick || a.picker.root != dir || !strings.Contains(screenText(a), "cmd/tgo/main.go") {
			t.Fatal(path, screenText(a))
		}
		dismissQuickOpen(t, a)
		press(a, tcell.KeyCtrlO)
		waitPicker(t, a)
		if a.picker.root != dir || !strings.Contains(screenText(a), "cmd/") {
			t.Fatal(path, a.picker.root, screenText(a))
		}
		press(a, "cmd/tgo/main.go", tcell.KeyEnter)
		if len(a.windows) != 1 || a.current().path != main {
			t.Fatal(path, screenText(a))
		}
		press(a, tcell.KeyCtrlW, tcell.KeyCtrlO)
		if a.picker.root != dir {
			t.Fatal(a.picker.root)
		}
	}
}

func TestDirectoryEntryChoices(t *testing.T) {
	for _, tc := range []struct {
		name, rootSource, otherPath string
	}{
		{"library", "package graphics\n", ""},
		{"nested command", "", "cmd/demo/main.go"},
		{"multiple commands", "package main\nfunc main() {}\n", "cmd/demo/main.go"},
		{"excluded main", "//go:build ignore\n\npackage main\n", "program.go"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			root := filepath.Join(t.TempDir(), "turbo-graphics")
			writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
			if tc.rootSource != "" {
				writeFixture(t, root, "main.go", tc.rootSource)
			}
			if tc.otherPath != "" {
				writeFixture(t, root, tc.otherPath, "package main\nfunc main() {}\n")
			}
			a := launch(t, root, false, 80, 25)
			waitPicker(t, a)
			if a.prompt != promptQuick || !strings.Contains(screenText(a), "turbo-graphics") {
				t.Fatal(screenText(a))
			}
			dismissQuickOpen(t, a)
			if !strings.Contains(screenText(a), "═ NONAME.GO ═") || !strings.Contains(footerText(a), "turbo-graphics│") {
				t.Fatal(screenText(a))
			}
			exitSession(t, a)
			if _, err := os.Stat(filepath.Join(root, "NONAME.GO")); !os.IsNotExist(err) {
				t.Fatal(err)
			}
		})
	}
}

func TestDirectorySavedTargetWithoutWindows(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	writeFixture(t, root, "main.go", "package main\nfunc main() {}\n")
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	if a.target.Label() != "./cmd/two" {
		t.Fatal(screenText(a))
	}
	exitSession(t, a)
	b := launch(t, root, false, 80, 25)
	if b.discovery != nil || b.target != a.target || len(b.targetList) != 3 {
		t.Fatal(b.target, screenText(b))
	}
	dismissQuickOpen(t, b)
}

func TestDirectoryInput(t *testing.T) {
	isolateState(t)
	parent, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(parent, "turbo-graphics")
	writeFixture(t, root, "go.mod", "module example.org/graphics\n")
	canvas := writeFixture(t, root, "canvas.go", "package graphics\n")
	writeFixture(t, root, "examples/a/main.go", "package main\nfunc main() {}\n")
	writeFixture(t, root, "examples/b/main.go", "package main\nfunc main() {}\n")
	start := func(path, input string) *app {
		t.Helper()
		a := setup(t, 80, 25)
		a.beginStartup(t.Context(), path, false)
		a.inputEvent(tcell.NewEventKey(tcell.KeyRune, rune(input[0]), 0))
		a.inputEvent(tcell.NewEventPaste(true))
		for _, ch := range input[1:] {
			a.inputEvent(tcell.NewEventKey(tcell.KeyRune, ch, 0))
		}
		a.inputEvent(tcell.NewEventPaste(false))
		if err := a.applyStartup(<-a.startup); err != nil {
			t.Fatal(err)
		}
		return a
	}
	a := start(root, "canvas")
	press(a, tcell.KeyEnter)
	waitPicker(t, a)
	waitDiscovery(t, a)
	if a.current().path != canvas || a.current().dirty() || a.target.Dir != "" ||
		!strings.Contains(screenText(a), "═ canvas.go ═") || !strings.Contains(footerText(a), "turbo-graphics│") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	if a.target.Label() != "./examples/b" || !strings.Contains(screenText(a), "═ canvas.go ═") || !strings.Contains(footerText(a), "turbo-graphics│") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlN)
	if !strings.Contains(screenText(a), "═ NONAME.GO ═") || !strings.Contains(footerText(a), "turbo-graphics│") {
		t.Fatal(screenText(a))
	}
	exitSession(t, a)
	b := start(root, "// restored 界")
	if b.current().path != canvas || !strings.HasPrefix(b.current().Text(), "// restored 界package") {
		t.Fatal(screenText(b))
	}
	other := filepath.Join(parent, "console")
	main := writeFixture(t, other, "main.go", "package main\nfunc main() {}\n")
	c := start(other, "// fresh 界")
	if c.current().path != main || !strings.HasPrefix(c.current().Text(), "// fresh 界package") {
		t.Fatal(screenText(c))
	}
}

func TestWorkspaceFooter(t *testing.T) {
	isolateState(t)
	root := filepath.Join(t.TempDir(), "graphics-"+strings.Repeat("界", 30)+"-demo")
	writeFixture(t, root, "go.mod", "module example.org/graphics\n")
	path := writeFixture(t, root, "sub/canvas.go", "package graphics\n")
	a := launch(t, path, false, 80, 25)
	waitDiscovery(t, a)
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		s := screenText(a)
		row := footerText(a)
		status := "│No command"
		if size[0] == 40 {
			status = "│No cmd"
		}
		if !strings.Contains(s, "═ canvas.go ═") || !strings.Contains(row, "Ctrl+R Run") ||
			!strings.Contains(row, status) || !strings.Contains(row, "gr") || !strings.Contains(row, "o│") {
			t.Fatal(s)
		}
	}
	other := filepath.Join(t.TempDir(), "second")
	writeFixture(t, other, "main.go", "package main\nfunc main() {}\n")
	submitName(a, "fw", other)
	finishSwitch(t, a)
	if !strings.Contains(screenText(a), "═ main.go ═") || !strings.Contains(footerText(a), "second│") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fp")
	finishSwitch(t, a)
	if a.workspaceName != "" || strings.Contains(screenText(a), "second") {
		t.Fatal(screenText(a))
	}
}

func TestCancelLaunchToBlankEditor(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	path := filepath.Join(root, "shared/value.go")
	saved := launch(t, path, false, 80, 25)
	saved.current().Move(1, 3)
	exitSession(t, saved)
	a := setup(t, 80, 25)
	a.beginStartup(t.Context(), root, false)
	pending := a.startup
	a.inputEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, 0))
	requireBlankEditor(t, a)
	press(a, "界")
	<-pending
	if a.startup != nil || a.loading || a.current().Text() != "界" || a.workspaceName != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ)
	exitSession(t, a)
	reopened := launch(t, root, false, 80, 25)
	if reopened.current().path != saved.current().path || reopened.current().Col() != 3 {
		t.Fatal(screenText(reopened))
	}
}

func TestStartupInput(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	for _, cancel := range []bool{true, false} {
		a := setup(t, 80, 25)
		a.beginStartup(t.Context(), filepath.Join(root, "go.mod"), false)
		old := a.startup
		a.inputEvent(tcell.NewEventPaste(true))
		a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
		a.inputEvent(tcell.NewEventPaste(false))
		a.inputEvent(tcell.NewEventKey(tcell.KeyRune, 'y', 0))
		if cancel {
			a.inputEvent(tcell.NewEventKey(tcell.KeyCtrlC, 0, 0))
			<-old
		} else if err := a.applyStartup(<-old); err != nil {
			t.Fatal(err)
		}
		if a.startup != nil || (a.current().path == "") != cancel || !strings.HasPrefix(a.current().Text(), "xy") {
			t.Fatal(screenText(a))
		}
	}
	scratch := setup(t, 80, 25)
	scratch.beginStartup(t.Context(), "", false)
	typeText(scratch, "typed early")
	if err := scratch.applyStartup(<-scratch.startup); err != nil || scratch.current().Text() != "typed early" {
		t.Fatal(err)
	}
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	a := create(s)
	a.beginStartup(t.Context(), filepath.Join(root, "go.mod"), false)
	a.shutdown()
	s.Fini()
}

func TestUnavailableLayoutWithRootProgram(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/console\n")
	writeFixture(t, root, "main.go", "package main\nfunc main() {}\n")
	file := writeFixture(t, root, "helper.go", "package main\n")
	saved := launch(t, file, false, 80, 25)
	saved.current().Move(0, 4)
	exitSession(t, saved)
	if err := os.Rename(file, file+".away"); err != nil {
		t.Fatal(err)
	}
	fallback := launch(t, root, false, 80, 25)
	if fallback.current().name() != "main.go" {
		t.Fatal(screenText(fallback))
	}
	exitSession(t, fallback)
	if err := os.Rename(file+".away", file); err != nil {
		t.Fatal(err)
	}
	restored := launch(t, root, false, 80, 25)
	if restored.current().name() != "helper.go" || restored.current().Col() != 4 {
		t.Fatal(screenText(restored))
	}
}

func TestUnavailableEntryRecovery(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "main.go", "package main\nfunc main(){}\n")
	a := launch(t, filepath.Join(root, "main.go"), false, 80, 25)
	a.current().Move(1, 3)
	waitDiscovery(t, a)
	exitSession(t, a)
	writeFixture(t, root, "main.go", "\x00")
	b := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, b)
	if !b.editable() || b.current().path != "" {
		t.Fatal(screenText(b))
	}
	exitSession(t, b)
	writeFixture(t, root, "main.go", "package main\nfunc main(){}\n")
	c := launch(t, filepath.Join(root, "main.go"), false, 80, 25)
	if c.current().Col() != 3 || c.savedTarget.Dir == "" {
		t.Fatal(screenText(c))
	}
}

func TestSessionSaveConflict(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	d := a.current()
	d.Insert("// unsaved draft\n")
	writeFixture(t, root, "go.mod", "module example.org/change\n")
	press(a, tcell.KeyCtrlQ)
	typeText(a, "q")
	typeText(a, "s")
	if a.exiting || !d.dirty() || a.current() != d || a.view != "Messages" || !strings.Contains(d.Text(), "unsaved draft") {
		t.Fatal(screenText(a))
	}
}

func TestRestoreNewProgramTarget(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	openPath(t, a, "go.mod")
	press(a, tcell.KeyCtrlP, "fn")
	typeText(a, filepath.Join(t.TempDir(), "another module"))
	press(a, tcell.KeyEnter)
	want := a.target
	if want.Dir == "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	exitSession(t, a)
	b := restoreWorkspace(t, root, 80, 25)
	waitDiscovery(t, b)
	if b.target != want || b.current().path != a.current().path {
		t.Fatal(screenText(b))
	}
	c := launch(t, root, false, 80, 25)
	press(c, tcell.KeyCtrlR)
	wait(t, c)
	if c.target != want || !strings.Contains(c.output, "Hello, Turbo Go! 42") {
		t.Fatal(screenText(c), c.items)
	}
}

func TestRestoreKeepsRecentDeletion(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	file := openPath(t, a, filepath.Join(root, "shared/value.go"))
	press(a, tcell.KeyCtrlE, tcell.KeyDelete, tcell.KeyEsc)
	exitSession(t, a)
	b := restoreWorkspace(t, root, 80, 25)
	if b.current().path != file.path {
		t.Fatal(screenText(b))
	}
	press(b, tcell.KeyCtrlE)
	for _, row := range b.picker.rows {
		if row.Path == file.path {
			t.Fatal("restored a deleted recent path")
		}
	}
	c := launch(t, file.path, false, 80, 25)
	if c.recent[0].Path != file.path {
		t.Fatal(c.recent)
	}
}

func TestCancelRescanKeepsMissingTarget(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, a)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	saved := a.target
	exitSession(t, a)
	if err := os.Rename(filepath.Join(root, "cmd/two/app.go"), filepath.Join(root, "cmd/two/app.old")); err != nil {
		t.Fatal(err)
	}
	b := launch(t, root, false, 80, 25)
	dismissQuickOpen(t, b)
	waitDiscovery(t, b)
	requireHint(t, b, "│Missing")
	for _, complete := range []bool{true, false} {
		press(b, tcell.KeyCtrlP, "ct")
		if complete {
			waitPicker(t, b)
			if b.picker == nil || len(b.picker.targets) != 1 {
				t.Fatal(screenText(b))
			}
		}
		press(b, tcell.KeyEsc)
		if b.savedTarget != saved || b.target.Dir != "" || !strings.Contains(b.targetHelp(), saved.Dir) {
			t.Fatal("rescan lost the saved command", b.targetHelp())
		}
		requireHint(t, b, "│Missing")
	}
}

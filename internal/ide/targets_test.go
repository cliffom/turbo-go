package ide

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func writeFixture(t testing.TB, root, name, contents string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func commandsFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\n\ngo 1.22\n")
	for _, name := range []string{"one", "two"} {
		writeFixture(t, root, "cmd/"+name+"/app.go", `package main
import (
	"example.org/demo/shared"
	"os"
)
func main() {
	if _, err := os.Stat("app.go"); err != nil { panic(err) }
	println("`+name+`", shared.Value())
}
`)
	}
	writeFixture(t, root, "shared/value.go", `package shared
func Value() int {
	n := 40
	n += 2
	return n
}
`)
	return root
}

func waitDiscovery(t *testing.T, a *app) {
	t.Helper()
	select {
	case r := <-a.discovery:
		a.discovered(r)
	case <-time.After(10 * time.Second):
		t.Fatal("discovery timeout", screenText(a))
	}
}

func TestSelectTarget(t *testing.T) {
	isolateState(t)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	shared := openPath(t, a, filepath.Join(root, "shared/value.go"))
	waitDiscovery(t, a)
	if a.target.Dir != "" || !strings.Contains(screenText(a), "Ctrl+P, C, T Select Target") {
		t.Fatal(screenText(a))
	}
	requireHint(t, a, "│No target")
	shared.Insert("// draft\n")
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	press(a, tcell.KeyCtrlP, "?")
	if _, body := a.helpTopic(); a.topic == nil || !strings.Contains(body, "Choose which program to build, run or debug. Selecting a target resumes the pending command.") {
		t.Fatal(body)
	}
	press(a, tcell.KeyEsc)
	for _, size := range [][2]int{{80, 25}, {132, 43}, {40, 14}, {80, 25}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		s := screenText(a)
		if !strings.Contains(s, "Select Target") || !strings.Contains(s, "./cmd/one") || !strings.Contains(s, "./cmd/two") {
			t.Fatal(s)
		}
	}
	press(a, tcell.KeyDown, tcell.KeyEsc)
	if !a.editable() || !shared.dirty() || a.job != nil || a.target.Dir != "" || a.current() != shared {
		t.Fatal(screenText(a))
	}
	requireHint(t, a, "│No target")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	press(a, tcell.KeyDown, tcell.KeyEnter)
	wait(t, a)
	if a.output != "two 42\n" || shared.dirty() || a.current() != shared {
		t.Fatal(screenText(a), a.items)
	}
	press(a, tcell.KeyEsc)
	one := openPath(t, a, filepath.Join(root, "cmd/one/app.go"))
	one.Insert("// draft\n")
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlB)
	wait(t, a)
	if !one.dirty() || a.current() != shared || a.status != "Build successful" || !strings.Contains(screenText(a), "│./cmd/two") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "hh", tcell.KeyPgDn)
	before := screenText(a)
	press(a, tcell.KeyCtrlP, "ct")
	waitPicker(t, a)
	if a.picker.index != 1 || !strings.Contains(screenText(a), "✓") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyHome, tcell.KeyEsc)
	if screenText(a) != before || a.target.Label() != "./cmd/two" {
		t.Fatal("lost Help or target on cancel", screenText(a))
	}
	press(a, tcell.KeyEsc)
	press(a, tcell.KeyCtrlP, "c")
	typeText(a, "t")
	// Queue input before discovery returns. Start at the checked command.
	press(a, tcell.KeyUp, tcell.KeyEnter)
	waitPicker(t, a)
	if a.current() != shared || !a.editable() || a.target.Label() != "./cmd/one" || strings.Contains(screenText(a), "Ctrl+P, C, T Select Target") {
		t.Fatal(screenText(a))
	}
	requireHint(t, a, "│./cmd/one")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "one 42\n" || one.dirty() {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlW)
	if a.target.Label() != "./cmd/one" || a.current() != shared {
		t.Fatal(screenText(a))
	}
	if err := os.Remove(filepath.Join(root, "cmd/one/app.go")); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.view != "Messages" || a.output != "" || a.target.Label() != "./cmd/one" || !strings.Contains(screenText(a), "Select Target") {
		t.Fatal(screenText(a))
	}
}

func TestWorkspaceTarget(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "go.work", "go 1.22\nuse (\n ./app\n ./lib\n)\n")
	writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	main := writeFixture(t, root, "app/main.go", "package main\nfunc main(){println(0)}\n")
	writeFixture(t, root, "lib/go.mod", "module example.org/lib\ngo 1.22\n")
	lib := writeFixture(t, root, "lib/lib.go", "package lib\nconst N = 4\n")
	a := setup(t, 80, 25)
	openPath(t, a, root)
	waitDiscovery(t, a)
	if a.target.Label() != "./app" || a.target.Work == "" {
		t.Fatal(screenText(a))
	}
	d := openPath(t, a, main)
	d.Move(1, 0)
	d.Insert("import \"example.org/lib\"\n")
	d.Move(2, 20)
	d.Erase(false)
	d.Insert("lib.N")
	dep := openPath(t, a, lib)
	dep.Move(1, 11)
	dep.Insert("2")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if d.dirty() || dep.dirty() || a.output != "42\n" || a.current() != dep {
		t.Fatal(screenText(a), a.items, d.Text(), dep.Text())
	}
	press(a, tcell.KeyEsc)
	dep.Insert("x")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.view != "Messages" || a.output != "" || dep.dirty() || !strings.Contains(screenText(a), "lib.go") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter)
	if a.current() != dep || a.view != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlB)
	wait(t, a)
	if a.status != "Build successful" {
		t.Fatal(screenText(a))
	}
	dep.Insert("// dirty")
	press(a, tcell.KeyCtrlQ, tcell.KeyDown)
	writeFixture(t, root, "lib/lib.go", "package lib\nconst N = 9\n")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.view != "Messages" || !strings.Contains(screenText(a), "changed on disk") || !dep.dirty() || a.current() != dep || a.output != "" {
		t.Fatal(screenText(a))
	}
}

func TestTargetDebug(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	shared := openPath(t, a, filepath.Join(root, "shared/value.go"))
	press(a, tcell.KeyCtrlP, "ct")
	waitPicker(t, a)
	press(a, tcell.KeyEnd, tcell.KeyEnter)
	shared.Move(3, 0)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlP, "rd")
	wait(t, a)
	if a.paused == nil || a.paused.Path != shared.path || !strings.Contains(screenText(a), "n = 40") {
		t.Fatal(screenText(a), a.items)
	}
	press(a, "o")
	wait(t, a)
	if !strings.Contains(screenText(a), "n = 42") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if !strings.Contains(a.output, "two 42") || a.current() != shared {
		t.Fatal(screenText(a))
	}
}

func TestCancelTargetWork(t *testing.T) {
	a := setup(t, 80, 25)
	file, err := project.New(filepath.Join(t.TempDir(), "hello"))
	if err != nil {
		t.Fatal(err)
	}
	openPath(t, a, file)
	old := a.discovery
	press(a, tcell.KeyCtrlP, "ct")
	if a.discovery != nil || a.results == nil {
		t.Fatal("selector did not supersede startup discovery")
	}
	press(a, tcell.KeyEsc)
	if a.results != nil || !a.editable() {
		t.Fatal(screenText(a))
	}
	select {
	case <-old:
	case <-time.After(time.Second):
		t.Fatal("startup scan not stopped")
	}
	a.current().Insert("// dirty\n")
	press(a, tcell.KeyCtrlR, tcell.KeyCtrlC)
	wait(t, a)
	if a.status != "Stopped" || a.output != "" || !a.current().dirty() || !a.editable() {
		t.Fatal(screenText(a))
	}
}

func TestTargetChangeKeepsDiagnosticBase(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	first := writeFixture(t, root, "first/main.go", "package main\nfunc main(){unknown()}\n")
	writeFixture(t, root, "second/main.go", "package main\nfunc main(){}\n")
	a := setup(t, 80, 25)
	d := openPath(t, a, first)
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyHome, tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if a.view != "Messages" || !strings.Contains(screenText(a), "undefined: unknown") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnd, tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyEnter)
	if a.current() != d || d.Row() != 1 || a.target.Label() != "./second" {
		t.Fatal(screenText(a))
	}
}

func TestInitialTargetDoesNotFollowFocus(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"first", "second"} {
		writeFixture(t, root, name+"/go.mod", "module example.org/"+name+"\ngo 1.22\n")
		writeFixture(t, root, name+"/main.go", "package main\nfunc main(){println(\""+name+"\")}\n")
	}
	for _, finished := range []bool{false, true} {
		a := setup(t, 80, 25)
		openPath(t, a, filepath.Join(root, "first"))
		if finished {
			waitDiscovery(t, a)
		}
		second := openPath(t, a, filepath.Join(root, "second"))
		press(a, tcell.KeyCtrlR)
		wait(t, a)
		if a.output != "first\n" || a.current() != second {
			t.Fatal(finished, screenText(a))
		}
	}
}

func TestDirectoryDiscoverySkipsNestedEntryModule(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/parent\ngo 1.22\n")
	writeFixture(t, root, "cmd/a/go.mod", "module example.org/nested\ngo 1.22\n")
	writeFixture(t, root, "cmd/a/main.go", "package main\nfunc main(){println(1)}\n")
	writeFixture(t, root, "cmd/b/main.go", "package main\nfunc main(){println(2)}\n")
	a := setup(t, 80, 25)
	d := openPath(t, a, root)
	waitDiscovery(t, a)
	if a.target.Label() != "./cmd/b" || filepath.Base(filepath.Dir(d.path)) != "a" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnter)
	waitPicker(t, a)
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.current() != d || a.output != "2\n" {
		t.Fatal(screenText(a))
	}
}

func TestDiscoverUnsavedMain(t *testing.T) {
	for _, explicit := range []bool{false, true} {
		root := t.TempDir()
		writeFixture(t, root, "go.mod", "module example.org/repair\ngo 1.22\n")
		file := writeFixture(t, root, "main.go", "package mainx\nfunc main(){println(42)}\n")
		a := setup(t, 80, 25)
		d := openPath(t, a, file)
		waitDiscovery(t, a)
		if a.target.Dir != "" {
			t.Fatal("selected a library")
		}
		press(a, tcell.KeyEnd, tcell.KeyBackspace2)
		if explicit {
			press(a, tcell.KeyCtrlP, "ct", tcell.KeyEnter)
			waitPicker(t, a)
			if a.target.Dir == "" || !d.dirty() {
				t.Fatal(screenText(a))
			}
		}
		press(a, tcell.KeyCtrlR)
		wait(t, a)
		if a.output != "42\n" || d.dirty() {
			t.Fatal(screenText(a))
		}
	}
}

func TestTargetQueuedBoundaries(t *testing.T) {
	a := setup(t, 80, 25)
	openPath(t, a, filepath.Join(commandsFixture(t), "shared/value.go"))
	for _, tc := range []struct {
		keys []tcell.Key
		want string
	}{
		{[]tcell.Key{tcell.KeyUp, tcell.KeyDown}, "./cmd/two"},
		{[]tcell.Key{tcell.KeyEnd, tcell.KeyPgDn, tcell.KeyUp}, "./cmd/one"},
		{[]tcell.Key{tcell.KeyHome, tcell.KeyPgUp, tcell.KeyDown}, "./cmd/two"},
	} {
		press(a, tcell.KeyCtrlP, "ct")
		for _, k := range tc.keys {
			press(a, k)
		}
		press(a, tcell.KeyEnter)
		waitPicker(t, a)
		if a.target.Label() != tc.want {
			t.Fatal(tc.keys, screenText(a))
		}
	}
}

func TestCancelImplicitSelectorRestoresView(t *testing.T) {
	root := commandsFixture(t)
	for _, view := range []string{"Help", "Messages", "User Screen"} {
		a := setup(t, 80, 25)
		openPath(t, a, filepath.Join(root, "shared/value.go"))
		waitDiscovery(t, a)
		a.output = strings.Repeat("last run\n", 50)
		a.status = "Program finished"
		switch view {
		case "Help":
			press(a, tcell.KeyCtrlP, "hh", tcell.KeyPgDn)
		case "Messages":
			a.messages("first\nsecond")
			press(a, tcell.KeyDown)
		case "User Screen":
			press(a, tcell.KeyCtrlQ, "u", tcell.KeyUp)
		}
		before := screenText(a)
		for _, key := range []tcell.Key{tcell.KeyCtrlB, tcell.KeyCtrlR} {
			press(a, key)
			wait(t, a)
			if a.prompt != "target" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			if a.view != view || a.output == "" || screenText(a) != before {
				t.Fatal(view, screenText(a))
			}
		}
	}
}

func TestBuildThroughCaseAlias(t *testing.T) {
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	main := writeFixture(t, root, "cmd/main.go", "package main\nimport \"example.org/demo/shared\"\nfunc main(){println(shared.N)}\n")
	writeFixture(t, root, "shared/lib.go", "package shared\nconst N=1\n")
	alias := filepath.Join(root, "SHARED", "LIB.GO")
	if _, err := os.Stat(alias); os.IsNotExist(err) {
		t.Skip("case-sensitive filesystem")
	}
	extra := writeFixture(t, root, "extra/n.go", "package extra\nconst N=4\n")
	a := setup(t, 80, 25)
	openPath(t, a, main)
	waitDiscovery(t, a)
	n := openPath(t, a, extra)
	n.Move(1, 9)
	n.Insert("2")
	lib := openPath(t, a, alias)
	lib.Move(1, 0)
	lib.Insert("import \"example.org/demo/extra\"\n")
	lib.Move(2, 8)
	lib.Erase(false)
	lib.Insert("extra.N")
	press(a, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "42\n" || n.dirty() || lib.dirty() {
		t.Fatal(screenText(a), a.items)
	}
	entries, err := os.ReadDir(filepath.Join(root, "shared"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "lib.go" {
		t.Fatal("save changed the source filename", entries, err)
	}
	press(a, tcell.KeyEsc)
	lib.Insert("// draft")
	writeFixture(t, root, "shared/lib.go", "package shared\nconst N=9\n")
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "" || a.current() != lib || !lib.dirty() || !strings.Contains(screenText(a), "changed on disk") {
		t.Fatal(screenText(a))
	}
}

func TestDiscoveryAfterLibrary(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	lib := t.TempDir()
	cmd, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	writeFixture(t, lib, "go.mod", "module example.org/lib\n\ngo 1.22\n")
	openPath(t, a, writeFixture(t, lib, "lib.go", "package lib\n"))
	waitDiscovery(t, a)
	if a.targetHint != "No command" {
		t.Fatal(a.targetHint)
	}
	writeFixture(t, cmd, "go.mod", "module example.org/cmd\n\ngo 1.22\n")
	openPath(t, a, writeFixture(t, cmd, "main.go", "package main\nfunc main() {}\n"))
	if a.discovery == nil {
		t.Fatalf("second scan blocked by %q", a.targetOrigin)
	}
	waitDiscovery(t, a)
	if a.target.Dir != cmd {
		t.Fatal(a.target, a.targetHint)
	}
}

func TestDebugPickerWithoutDelve(t *testing.T) {
	isolateState(t)
	sdk, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	tools := t.TempDir()
	if err := os.Symlink(sdk, filepath.Join(tools, "go")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", tools)
	root := commandsFixture(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, filepath.Join(root, "shared/value.go"))
	waitDiscovery(t, a)
	press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlP, "rd")
	wait(t, a)
	if a.prompt != promptTarget || a.pending != cmdDebug {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.target.Dir != "" || a.job != nil || !d.Marked(1) {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "rd")
	wait(t, a)
	press(a, tcell.KeyHome, tcell.KeyEnter)
	wait(t, a)
	if a.view != viewMessages || !strings.Contains(strings.Join(a.items, " "), "starting Delve") || !strings.Contains(screenText(a), "Delve missing") || a.output != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlR)
	wait(t, a)
	if a.output != "one 42\n" || !d.Marked(1) {
		t.Fatal(screenText(a))
	}
}

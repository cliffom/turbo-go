package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/runner"
)

func TestAmbiguousTestName(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
	writeFixture(t, root, "lib.go", "package lib\n")
	body := "\nimport \"testing\"\nfunc TestSame(t *testing.T) {}\n"
	src := writeFixture(t, root, "lib_test.go", "package lib"+body)
	writeFixture(t, root, "excluded_test.go", "//go:build ignore\n\npackage lib_test"+body)
	a := setup(t, 80, 25)
	d := openPath(t, a, src)
	d.Move(2, 0)
	runMenu(a, "c")
	wait(t, a)
	if a.tests.result.Outcome != runner.Passed {
		t.Fatal(a.tests.result)
	}
	writeFixture(t, root, "other_test.go", "package lib_test"+body)
	for _, key := range []string{"u", "c", "result"} {
		press(a, tcell.KeyEsc)
		if key == "result" {
			runMenu(a, "t")
			wait(t, a)
			key = "c"
		}
		runMenu(a, key)
		wait(t, a)
		if !strings.Contains(a.tests.result.Problem, "ambiguous") {
			t.Errorf("key %s: %+v", key, a.tests.result)
		}
	}
}

func TestLinkedTestSelection(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
	writeFixture(t, root, "lib/lib.go", "package lib\n")
	body := "package lib\nimport \"testing\"\nfunc TestLinked(t *testing.T) {}\n"
	src := writeFixture(t, root, "sources/test.go", body)
	alias := filepath.Join(root, "lib", "alias_test.go")
	if err := os.Symlink(src, alias); err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	d := openPath(t, a, alias)
	d.Move(2, 0)
	runMenu(a, "c")
	wait(t, a)
	if a.tests.result.Outcome != runner.Passed {
		t.Fatal(a.tests.result, a.status)
	}
}

func TestRedirectedTestPackage(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "app/go.mod", "module example.org/lib\ngo 1.22\n")
	for _, s := range []string{"one", "two"} {
		writeFixture(t, root, s+"/lib_test.go", "package lib\nimport \"testing\"\nfunc TestLinked(t *testing.T) {}\n")
	}
	alias := filepath.Join(root, "app", "pkg")
	if err := os.Symlink("../one", alias); err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	openPath(t, a, filepath.Join(alias, "lib_test.go"))
	runMenu(a, "t")
	wait(t, a)
	if a.tests.result.Outcome != runner.Passed {
		t.Fatal(a.tests.result)
	}
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../two", alias); err != nil {
		t.Fatal(err)
	}
	runMenu(a, "c")
	wait(t, a)
	if !strings.Contains(a.tests.result.Problem, "changed") {
		t.Fatal("ran a different package", a.tests.result)
	}
}

func TestLaunchTestOrigin(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
	writeFixture(t, root, "lib.go", "package lib\n")
	dir := filepath.Dir(writeFixture(t, root, "demo.go/value.go", "package value\n"))
	body := "package value\nimport \"testing\"\nfunc TestLink(t *testing.T) {}\n"
	src := writeFixture(t, root, "sources/test.go", body)
	alias := filepath.Join(dir, "linked_test.go")
	if err := os.Symlink(src, alias); err != nil {
		t.Fatal(err)
	}
	a := launch(t, dir, true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	if r := a.tests.result; r.Package != "example.org/lib/demo.go" || r.Passed != 1 {
		t.Errorf("directory: %+v", r)
	}
	a = launch(t, alias, true, 80, 25)
	for _, path := range []string{"", root, alias} {
		if path != "" {
			a = launch(t, path, false, 80, 25)
		}
		a.current().Move(2, 0)
		runMenu(a, "c")
		wait(t, a)
		if r := a.tests.result; r.Package != "example.org/lib/demo.go" || r.Passed != 1 {
			t.Errorf("linked test: %+v (%s)", r, a.status)
		}
		exitSession(t, a)
	}
}

func TestTestConflictRetainsCompiler(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
	src := writeFixture(t, root, "lib.go", "package lib\n")
	a := setup(t, 80, 25)
	d := openPath(t, a, src)
	d.Insert("// dirty\n")
	a.items, a.messageDir, a.selected = []string{"old", "lib.go:1:1: compiler"}, root, 1
	writeFixture(t, root, "lib.go", "package lib // conflict\n")
	runMenu(a, "t")
	wait(t, a)
	if a.view != testResults || a.tests.result.Problem == "" || !d.dirty() || a.messageDir != root || a.selected != 1 || a.items[0] != "old" {
		t.Fatal(screenText(a))
	}
}

func TestUniqueRunnableTest(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
	writeFixture(t, root, "lib.go", "package lib\n")
	writeFixture(t, root, "lib_test.go", "package lib\nimport \"testing\"\nfunc TestMain(m *testing.M) {m.Run()}\nfunc Example(){}\n")
	src := writeFixture(t, root, "other_test.go", "package lib_test\nimport \"testing\"\nfunc TestMain(t *testing.T) {}\nfunc Example(){\n// Output:\n}\n")
	a := setup(t, 80, 25)
	openPath(t, a, src)
	for _, name := range []string{"TestMain", "Example"} {
		runMenu(a, "t")
		wait(t, a)
		for i, c := range a.tests.result.Cases {
			if c.Name == name {
				a.tests.selected = i
			}
		}
		runMenu(a, "c")
		wait(t, a)
		if a.tests.result.Passed != 1 || a.tests.current().Name != name {
			t.Errorf("%s: %+v", name, a.tests.result)
		}
	}
}

func TestLinkedFailureRepair(t *testing.T) {
	isolateState(t)
	for _, name := range []string{"_check.go", "check.txt", "test.go"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/lib\ngo 1.22\n")
			lib := writeFixture(t, root, "lib/lib.go", "package lib\n")
			src := writeFixture(t, root, "source/"+name, "package lib\nimport \"testing\"\nfunc TestLink(t *testing.T) {\nt.Error()\n}\n")
			link := filepath.Join(root, "lib", "check_test.go")
			if err := os.Symlink(src, link); err != nil {
				t.Fatal(err)
			}
			a := launch(t, lib, true, 80, 25)
			if name == "test.go" {
				openPath(t, a, src)
				openPath(t, a, lib)
			}
			runMenu(a, "t")
			wait(t, a)
			press(a, tcell.KeyEnter)
			waitSource(t, a)
			if a.current().name() != name || a.current().Row() != 3 {
				t.Fatal(screenText(a))
			}
			typeText(a, "//")
			if a.disabled("testCurrent") != "" {
				t.Error(a.disabled("testCurrent"))
			}
			runMenu(a, "u")
			wait(t, a)
			if a.current().dirty() || a.tests.result.Passed != 1 {
				t.Fatal(a.tests.result)
			}
		})
	}
}

func TestAmbiguousResultPath(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.view = testResults
	a.tests.result.Cases = []runner.TestCase{{Name: "TestP/a"}, {Name: "TestP/a/b"}, {Name: "TestP/ab", Outcome: runner.Failed}, {Name: "TestP/ab", Outcome: runner.Panicked}}
	for i := range a.tests.result.Cases {
		a.tests.selected = i
		if reason := a.disabled("testCurrent"); strings.Contains(reason, "ambiguous") != (i < 2) {
			t.Errorf("row %d: %s", i, reason)
		}
	}
}

func TestLinkedDirectoryEntry(t *testing.T) {
	isolateState(t)
	for _, name := range []string{"check.txt", "shared_test.go"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
			src := writeFixture(t, root, "shared/"+name, "package lib\nimport \"testing\"\nfunc TestEntry(t *testing.T) {}\n")
			dir := filepath.Join(root, "lib")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(src, filepath.Join(dir, "alias_test.go")); err != nil {
				t.Fatal(err)
			}
			check := func(a *app) {
				a.current().Move(2, 0)
				runMenu(a, "c")
				wait(t, a)
				if r := a.tests.result; r.Package != "example.org/demo/lib" || r.Passed != 1 {
					t.Errorf("%s: %s / %s", name, r.Package, a.status)
				}
				press(a, tcell.KeyEsc)
			}
			a := launch(t, dir, true, 80, 25)
			b := setup(t, 80, 25)
			openPath(t, b, dir)
			check(a)
			writeFixture(t, root, "lib/main.go", "package lib\n")
			check(b)
			exitSession(t, a)
			check(launch(t, dir, false, 80, 25))
		})
	}
}

func TestRedirectedFailure(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/test\ngo 1.22\n")
	lib := writeFixture(t, root, "lib/lib.go", "package lib\n")
	link := filepath.Join(root, "lib", "failure_test.go")
	body := "package lib\nimport \"testing\"\nfunc TestFailure(t *testing.T){ t.Error(\"failed\") }\n"
	from := writeFixture(t, root, "one/saved.go", body)
	to := writeFixture(t, root, "two/other.go", body)
	if err := os.Symlink(from, link); err != nil {
		t.Fatal(err)
	}
	a := launch(t, lib, true, 80, 25)
	src := a.current()
	runMenu(a, "t")
	wait(t, a)
	if a.tests.current().File == "" {
		t.Fatal(a.tests.result)
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, link); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	if a.current() != src || a.view != testResults || len(a.lang.back) != 0 || !strings.Contains(a.status, "changed") {
		t.Fatal(a.current().name(), a.status)
	}
}

func TestCreateInLinkedPackage(t *testing.T) {
	isolateState(t)
	for _, action := range []string{"save", "newFile", "relative"} {
		t.Run(action, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
			writeFixture(t, root, "shared/lib.go", "package lib\n")
			link := filepath.Join(root, "app", "pkg")
			if err := os.Symlink("../shared", link); err != nil {
				t.Fatal(err)
			}
			a := setup(t, 80, 25)
			dst := filepath.Join(link, "new_test.go")
			if action == "relative" {
				openPath(t, a, filepath.Join(link, "lib.go"))
				dst = "new_test.go"
				action = "newFile"
			}
			a.prompt = action
			body := "package lib\nimport \"testing\"\nfunc TestCreate(t *testing.T){}\n"
			if action == "save" {
				a.current().ReplaceText(body)
			}
			if err := a.submitPath(dst); err != nil {
				t.Fatal(err)
			}
			a.prompt = ""
			if action == "newFile" {
				press(a, tcell.KeyCtrlE, tcell.KeyEnter)
				a.current().ReplaceText(body)
			}
			a.current().Move(2, 0)
			runMenu(a, "c")
			wait(t, a)
			if r := a.tests.result; r.Package != "example.org/app/pkg" || r.Passed != 1 {
				t.Fatal(r.Package, r.Problem)
			}
		})
	}
}

func TestReplacedSourceDirectory(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	const body = "package lib\n"
	src := writeFixture(t, root, "pkg/lib.go", body)
	other := writeFixture(t, root, "other/lib.go", body)
	a := launch(t, src, true, 80, 25)
	d := a.current()
	d.Insert("// unsaved\n")
	if err := os.Rename(filepath.Dir(src), filepath.Join(root, "old")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other", filepath.Dir(src)); err != nil {
		t.Fatal(err)
	}
	runMenu(a, "t")
	wait(t, a)
	if data, err := os.ReadFile(other); err != nil || string(data) != body || !d.dirty() || !strings.Contains(a.tests.result.Problem, "changed") {
		t.Fatal(string(data), err, a.tests.result)
	}
}

func TestLinkedCompilerJump(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	src := writeFixture(t, root, "lib/lib.go", "package lib\n")
	helper := writeFixture(t, root, "shared/helper.go", "package lib\n")
	if err := os.Symlink(helper, filepath.Join(root, "lib", "helper.go")); err != nil {
		t.Fatal(err)
	}
	a := launch(t, src, true, 80, 25)
	a.messages("helper.go:1:1: compiler")
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	runMenu(a, "t")
	wait(t, a)
	if a.tests.result.Package != "example.org/app/lib" || len(a.lang.back) != 0 {
		t.Fatal(a.tests.result)
	}
}

func TestLinkedTestAndDependency(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	writeFixture(t, root, "lib/lib.go", "package lib\nimport _ \"example.org/app/shared\"\n")
	src := writeFixture(t, root, "shared/check.go", "package lib\nimport \"testing\"\nfunc TestBoth(t *testing.T){}\n")
	link := filepath.Join(root, "lib", "alias_test.go")
	if err := os.Symlink(src, link); err != nil {
		t.Fatal(err)
	}
	a := launch(t, link, true, 80, 25)
	a.current().Move(2, 0)
	runMenu(a, "c")
	wait(t, a)
	if a.tests.result.Passed != 1 {
		t.Fatal(a.tests.result)
	}
}

func TestOpenLinkedSibling(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	writeFixture(t, root, "shared/lib.go", "package lib\n")
	writeFixture(t, root, "shared/check_test.go", "package lib\nimport \"testing\"\nfunc TestLink(t *testing.T){}\n")
	link := filepath.Join(root, "app", "pkg")
	if err := os.Symlink("../shared", link); err != nil {
		t.Fatal(err)
	}
	a := launch(t, filepath.Join(link, "lib.go"), true, 80, 25)
	openPath(t, a, "check_test.go")
	for i := range 2 {
		if i > 0 {
			press(a, tcell.KeyEsc, tcell.KeyCtrlE, tcell.KeyEnter)
		}
		runMenu(a, "t")
		wait(t, a)
		if r := a.tests.result; r.Package != "example.org/app/pkg" {
			t.Errorf("%d: %s %s", i, r.Package, r.Problem)
		}
	}
}

func TestLinkedResultHistory(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/app\ngo 1.22\n")
	src := writeFixture(t, root, "shared/test.go", "package lib\nimport \"testing\"\nfunc TestLink(t *testing.T){t.Error()}\n")
	for _, dir := range []string{"a", "b"} {
		writeFixture(t, root, dir+"/lib.go", "package lib\n")
		if err := os.Symlink(src, filepath.Join(root, dir, "alias_test.go")); err != nil {
			t.Fatal(err)
		}
	}
	a := launch(t, filepath.Join(root, "a", "alias_test.go"), true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	press(a, tcell.KeyEsc)
	openPath(t, a, filepath.Join(root, "b", "alias_test.go"))
	runMenu(a, "l")
	press(a, tcell.KeyEnter)
	waitSource(t, a)
	for _, check := range []struct{ cmd, pkg string }{{"back", "b"}, {"forward", "a"}} {
		a.execute(check.cmd)
		runMenu(a, "t")
		wait(t, a)
		if r := a.tests.result; r.Package != "example.org/app/"+check.pkg {
			t.Errorf("%s: %s %s", check.cmd, r.Package, r.Problem)
		}
		press(a, tcell.KeyEsc)
	}
}

func TestModuleBehindDirectoryAlias(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	writeFixture(t, root, "app/lib/lib_test.go", "package lib\nimport \"testing\"\nfunc TestAlias(t *testing.T){}\n")
	link := filepath.Join(root, "outside")
	if err := os.Symlink("app/lib", link); err != nil {
		t.Fatal(err)
	}
	a := launch(t, filepath.Join(link, "lib_test.go"), true, 80, 25)
	a.current().Move(2, 0)
	runMenu(a, "c")
	wait(t, a)
	if r := a.tests.result; r.Passed != 1 || r.Package != "example.org/app/lib" {
		t.Fatal(r)
	}
}

func TestRecheckLinkedRequest(t *testing.T) {
	isolateState(t)
	for _, command := range []string{"u", "c"} {
		t.Run(command, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/test\ngo 1.22\n")
			writeFixture(t, root, "lib/lib.go", "package lib\n")
			link := filepath.Join(root, "lib", "alias_test.go")
			body := "package lib\nimport \"testing\"\nfunc TestLink(t *testing.T){ t.Error() }\n"
			src := writeFixture(t, root, "shared/one.txt", body)
			dst := writeFixture(t, root, "shared/two.txt", strings.Replace(body, "t.Error()", "", 1))
			if err := os.Symlink(src, link); err != nil {
				t.Fatal(err)
			}
			a := launch(t, link, true, 80, 25)
			d := a.current()
			d.Move(2, 0)
			runMenu(a, "c")
			wait(t, a)
			if a.tests.result.Failed != 1 {
				t.Fatal(a.tests.result)
			}
			press(a, tcell.KeyEsc)
			typeText(a, "/*pending*/")
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(dst, link); err != nil {
				t.Fatal(err)
			}
			runMenu(a, "l")
			runMenu(a, command)
			wait(t, a)
			if !d.dirty() || !strings.Contains(a.tests.result.Problem, "changed") {
				t.Fatal(a.tests.result)
			}
		})
	}
}

func TestRerunAfterUnrelatedRemoval(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "app/go.mod", "module example.org/app\ngo 1.22\n")
	unrelated := writeFixture(t, root, "shared/unused.go", "package lib\n")
	writeFixture(t, root, "shared/link_test.go", "package lib\nimport \"testing\"\nfunc TestLink(t *testing.T){}\n")
	link := filepath.Join(root, "app", "pkg")
	if err := os.Symlink("../shared", link); err != nil {
		t.Fatal(err)
	}
	a := launch(t, filepath.Join(link, "link_test.go"), true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	if err := os.Remove(unrelated); err != nil {
		t.Fatal(err)
	}
	runMenu(a, "u")
	wait(t, a)
	if a.tests.result.Passed != 1 {
		t.Fatal(a.tests.result)
	}
}

func TestTruncatedSubtestSelection(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	src := writeFixture(t, root, "name_test.go", `package demo
import ("testing"; "strings")
func TestP(t *testing.T) {
	t.Run("a",func(t *testing.T){t.Error(strings.Repeat("x",70000))})
	for range 2047 { t.Run("next",func(t *testing.T){}) }
	t.Run("a/b",func(t *testing.T){})
}`)
	a := launch(t, src, true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	if a.tests.current().Name != "TestP/a" || a.disabled("testCurrent") == "" {
		t.Fatal(a.tests.current().Name, a.tests.result.Problem)
	}
	press(a, tcell.KeyEsc)
	d := a.current()
	d.ReplaceText(strings.Replace(strings.Replace(d.Text(), "2047", "1", 1), "a/b", "other", 1))
	runMenu(a, "t")
	wait(t, a)
	if !a.tests.result.Truncated || a.disabled("testCurrent") != "" {
		t.Fatal(a.disabled("testCurrent"), a.tests.result.Problem)
	}
}

func TestOtherLinkedEdit(t *testing.T) {
	isolateState(t)
	for _, change := range []string{"redirect", "removed", "excluded", "ignored"} {
		t.Run(change, func(t *testing.T) {
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
			lib := writeFixture(t, root, "lib/lib.go", "package lib\n")
			writeFixture(t, root, "lib/keep_test.go", "package lib\nimport \"testing\"\nfunc TestPass(t *testing.T){}\n")
			body := "package lib\n"
			ignored := "//go:build ignore\n\n" + body
			from := writeFixture(t, root, "shared/from.txt", body)
			if change == "ignored" {
				writeFixture(t, root, "shared/from.txt", ignored)
			}
			if change == "excluded" || change == "ignored" {
				body = ignored
			}
			to := writeFixture(t, root, "shared/to.txt", body)
			link := filepath.Join(root, "lib", "alias_test.go")
			if err := os.Symlink(from, link); err != nil {
				t.Fatal(err)
			}
			a := launch(t, link, true, 80, 25)
			d := a.current()
			d.Insert("// edit\n")
			openPath(t, a, writeFixture(t, root, "other/from.txt", "other"))
			active := openPath(t, a, lib)
			if err := os.Remove(link); err != nil {
				t.Fatal(err)
			}
			if change != "removed" {
				if err := os.Symlink(to, link); err != nil {
					t.Fatal(err)
				}
			}
			runMenu(a, "t")
			wait(t, a)
			if !d.dirty() || a.current() != active {
				t.Fatal("edit or focus lost")
			}
			r := a.tests.result
			if change == "ignored" {
				if r.Passed != 1 {
					t.Fatal(r)
				}
			} else if !strings.Contains(r.Problem, "changed") || !strings.Contains(r.Problem, "shared/from.txt") || !strings.Contains(r.Problem, "Switch to window 1") {
				t.Fatal(r)
			}
		})
	}
}

func TestHiddenSubtestParent(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	src := writeFixture(t, root, "demo_test.go", `package demo
import "testing"
func TestP(t *testing.T) {
	t.Run("a",func(t *testing.T){ t.Run("x", func(t *testing.T){}) })
	t.Run("a/b",func(t *testing.T){})
}`)
	a := launch(t, src, true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	if a.tests.current().Name != "TestP/a/x" || a.disabled("testCurrent") != "" {
		t.Fatal(a.tests.result)
	}
	press(a, tcell.KeyDown)
	a.tests.last.name = "TestP/a"
	if a.tests.current().Name != "TestP/a/b" || a.disabled("testCurrent") == "" || a.disabled("rerun") == "" {
		t.Fatal("hidden prefix", a.tests.result)
	}
	a.tests.result.Outcome = runner.Canceled
	press(a, tcell.KeyUp)
	if a.disabled("testCurrent") == "" {
		t.Error("trusted a partial result")
	}
	a.tests.last.name = "TestP/a/x"
	for _, outcome := range []runner.TestOutcome{runner.Canceled, runner.TimedOut} {
		a.tests.result.Outcome = outcome
		if reason := a.disabled("rerun"); reason != "" {
			t.Errorf("cannot retry after %s: %s", outcome, reason)
		}
	}
}

func TestScrollAssertion(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.view = testResults
	a.tests.result = runner.TestResult{Outcome: runner.Failed, Cases: []runner.TestCase{{Name: "TestLong", Detail: strings.Repeat("x", 75) + "expected 42", Outcome: runner.Failed}}}
	for range 3 {
		press(a, tcell.KeyRight)
	}
	if !strings.Contains(screenText(a), "expected 42") {
		t.Fatal(screenText(a))
	}
}

func TestConcurrentSlashSelection(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
	src := writeFixture(t, root, "demo_test.go", `package demo
import ("testing"; "os")
func TestP(t *testing.T) {
	start, done, exit := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func(){
		t.Run("a",func(t *testing.T){os.WriteFile("marker",nil,0600);close(start);<-done})
		close(exit)
	}()
	<-start
	t.Run("a/b",func(t *testing.T){})
	close(done)
	<-exit
}`)
	a := launch(t, src, true, 80, 25)
	runMenu(a, "t")
	wait(t, a)
	if a.tests.current().Name != "TestP/a/b" {
		t.Fatal(a.tests.result)
	}
	marker := filepath.Join(root, "marker")
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	runMenu(a, "c")
	wait(t, a)
	if _, err := os.Stat(marker); !os.IsNotExist(err) || !strings.Contains(a.tests.result.Problem, "ambiguous") {
		t.Fatal(a.tests.result)
	}
}

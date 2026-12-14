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

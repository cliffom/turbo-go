package project

import (
	"go/parser"
	"go/token"
	"testing"
)

func TestCursorSelection(t *testing.T) {
	src := `package demo_test
import check "testing"
//line virtual:23
func Test界(t *check.T) {
	t.Run("dynamic", func(*check.T) {})
}
func TestMain(m *check.M) {}
func Testlower(t *check.T) {}
func (s Suite) TestMethod(t *check.T) {}
func TestA(*check.T) {}; func TestB(*check.T) {}
func Test(*check.T) {}
`
	for line, want := range map[int]string{2: "", 4: "Test界", 5: "Test界", 6: "Test界", 7: "", 8: "", 9: "", 10: "", 11: "Test"} {
		got, err := TestAt("demo_test.go", src, line)
		if got != want || (err == nil) != (want != "") {
			t.Errorf("line %d: got %q, %v", line, got, err)
		}
	}
	if _, err := TestAt("demo.go", src, 4); err == nil {
		t.Fatal("non-test file")
	}
	if _, err := TestAt("demo_test.go", src+"func", 4); err == nil {
		t.Fatal("invalid syntax")
	}
}

func TestNamedRunPaths(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "demo_test.go", `package p
func TestA(t *testing.T){
 t.Run("a",func(t *testing.T){
  t.Run("b c",func(t *testing.T){t.Run("d",leaf)})
  t.Run("b c/e",leaf)
 })
 t.Run("a/x",leaf)
 t.Run("literal/slash",leaf)
}
func TestB(t *testing.T){t.Run(name,leaf)}
`, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{"a/b_c/d": true, "a/b_c/e": false, "a/x": false, "literal/slash": true} {
		if uniqueTestPath(file, "TestA", path) != want || uniqueTestPath(file, "TestB", path) {
			t.Error(path)
		}
	}
}

func TestIndirectRunPaths(t *testing.T) {
	for _, source := range []string{
		`run := t.Run; run("a", leaf); t.Run("a/b", leaf)`,
		`helper(t); t.Run("a/b",leaf)`,
		`t.Run("a",leaf); helper(t)`,
		`go func(){run := t.Run; run("a", leaf)}(); t.Run("a/b", leaf)`,
		`t.Run("a",func(t *testing.T){}); t.Run("a/b",leaf)`,
	} {
		file, err := parser.ParseFile(token.NewFileSet(), "demo_test.go", "package p; func TestA(t *testing.T){"+source+"}", parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		if uniqueTestPath(file, "TestA", "a/b") {
			t.Error(source)
		}
	}
}

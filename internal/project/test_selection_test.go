package project

import "testing"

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

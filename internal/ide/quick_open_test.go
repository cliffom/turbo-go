package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestQuickOpenHighlights(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{files: []project.Item{
		{Path: "cmd/gotris/main.go"},
		{Path: "cmd/gotris/main_test.go"},
		{Path: "cmd/gotris/rotation.go"},
		{Path: "界/École.go"},
	}}
	a.dialogState = dialogState{prompt: promptQuick, picker: p}
	check := func(label, want string, selected bool) {
		t.Helper()
		waitPicker(t, a)
		x, y := modalPosition(t, a, label)
		base := a.palette[inputText]
		if selected {
			base = a.palette[selection]
			if mark, st, _ := a.screen.Get(x-2, y); mark != "›" || st != base {
				t.Fatal("missing selection", screenText(a))
			}
		}
		yellow, _, _ := a.palette[statusText].Decompose()
		var got strings.Builder
		for end := x + displayCells(label); x < end; {
			glyph, st, w := a.screen.Get(x, y)
			if st == base.Foreground(yellow) {
				got.WriteString(glyph)
			} else if st != base {
				t.Fatalf("unexpected style for %q in %q", glyph, label)
			}
			x += max(1, w)
		}
		if got.String() != want {
			t.Fatalf("%q highlighted %q, want %q", label, got.String(), want)
		}
	}
	typeText(a, "MaIn.Go")
	check("cmd/gotris/main.go", "main.go", true)
	check("cmd/gotris/main_test.go", "main.go", false)
	check("cmd/gotris/rotation.go", "main.go", false)
	press(a, tcell.KeyDown, tcell.KeyDown)
	check("cmd/gotris/rotation.go", "main.go", true)
	press(a, tcell.KeyCtrlU)
	check("cmd/gotris/main.go", "", false)
	typeText(a, "界éG")
	check("界/École.go", "界Ég", true)

	press(a, tcell.KeyCtrlU)
	p.files = []project.Item{{Path: "cmd/" + strings.Repeat("a", 35) + "/rotation.go"}}
	a.screen.SetSize(40, 14)
	typeText(a, "main.go")
	waitPicker(t, a)
	label := a.pickerRow(0, a.formInner(a.pickerForm().width)-4)
	if !strings.Contains(label, "…") {
		t.Fatal(label)
	}
	check(label, "main.go", true)
}

func TestQuickOpenClippedOffsets(t *testing.T) {
	for _, tc := range []struct{ first, second, query, want string }{
		{"common/hidden/alpha/rotation.go", "common/hidden/beta/rotation.go", "main.go", "ain.go"},
		{"cmd/longlonglongalonglonglong/rotation.go", "cmd/longlonglongalonglonglong/another.go", "main.go", "min.go"},
		{"cmd/00000a000000000000000000000000/rotation.go", "cmd/00000aa00000000000000000000000/rotation.go", "main.go", "ain.go"},
	} {
		labels := pathLabels{edits: make(map[int][]pathEdit)}
		label := labels.label(0, 2, 20, func(i int) (string, string, string) { return "", []string{tc.first, tc.second}[i], "" })
		var got strings.Builder
		for _, pos := range labels.visibleOffsets(0, project.MatchOffsets(tc.first, tc.query, nil)) {
			got.WriteByte(label[pos])
		}
		if got.String() != tc.want {
			t.Errorf("%q displayed as %q highlighted %q, want %q", tc.first, label, got.String(), tc.want)
		}
	}
}

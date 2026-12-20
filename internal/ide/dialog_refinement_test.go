package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestPathGroups(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo"}
	r := &fileResults{root: p.root}
	for _, service := range []string{"client", "server"} {
		for _, env := range []string{"dev", "prod"} {
			path := filepath.Join(service, "internal/platform/config", env, "generated/service/defaults/settings.json")
			p.rows = append(p.rows, project.Item{Path: path})
			r.hits = append(r.hits, fileHit{path: filepath.Join(p.root, path), relative: path})
		}
	}
	p.files, p.total = p.rows, len(p.rows)
	a.files = r
	for _, width := range []int{40, 80, 132} {
		a.screen.SetSize(width, 25)
		a.dialogState = dialogState{prompt: "fileResults"}
		check := func(row func(int, int) string, cells int) {
			t.Helper()
			seen := map[string]bool{}
			for i := range p.rows {
				label := row(i, cells)
				if seen[label] || widthOf(label) > cells {
					t.Errorf("%s %d: duplicate or overflowing row %q", a.prompt, width, label)
				}
				seen[label] = true
				parts := strings.Split(p.rows[i].Path, "/")
				if cells >= 30 && (a.prompt == "quick" || cells >= 70) && (!strings.Contains(label, parts[0]) || !strings.Contains(label, parts[4])) {
					t.Errorf("missing service or environment in %q", label)
				}
			}
		}
		check(a.resultsForm().list.row, min(108, width-2)-8)
		a.dialogState = dialogState{prompt: "quick", picker: p}
		check(a.pickerForm().list.row, min(74, width-2)-8)
	}
}

func TestReplacementHistoryIntent(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	a.replacements = []string{"", "(empty)", "Delete", `"quoted"`}
	labels := []string{"Delete", `"(empty)"`, `"Delete"`, `"\"quoted\""`}
	press(a, tcell.KeyCtrlQ, "a", tcell.KeyTab)
	for i, value := range a.replacements {
		press(a, tcell.KeyDown)
		for range i {
			press(a, tcell.KeyDown)
		}
		s := screenText(a)
		if !strings.Contains(s, "› "+labels[i]) {
			t.Errorf("entry %d not distinguishable", i)
		}
		press(a, tcell.KeyEnter)
		if string(a.newText.input) != value {
			t.Fatalf("got %q for %q", string(a.newText.input), value)
		}
	}
}

func TestThumbFollowsDrag(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo", rows: make([]project.Item, 20), total: 20}
	for i := range p.rows {
		p.rows[i].Path = fmt.Sprintf("item%02d", i)
	}
	a.dialogState = dialogState{prompt: "open", picker: p}
	x, y := modalPosition(t, a, "█")
	mouse(a, x, y+1, tcell.Button1)
	// Eight visible rows leave twelve hidden rows and four cells of thumb travel.
	for _, d := range []int{2, 4, 2, 0} {
		mouse(a, x, y+1+d, tcell.Button1)
		_, top := modalPosition(t, a, "█")
		if top != y+d || a.listTop != 3*d || p.index < a.listTop || p.index >= a.listTop+a.pickerPage() {
			t.Errorf("offset %d: thumb %d, first %d, selection %d", d, top-y, a.listTop, p.index)
		}
	}
	mouse(a, x, y+1, tcell.ButtonNone)
}

func TestCancelDuringRootLookup(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.workspacePath = t.TempDir()
	writeFixture(t, a.workspacePath, "go.mod", "module test.local/demo\ngo 1.22\n")
	press(a, tcell.KeyCtrlQ, "i")
	x, y := modalPosition(t, a, "[ Cancel ]")
	mouse(a, x+3, y, tcell.Button1)
	waitFileSearch(t, a)
	mouse(a, x+3, y, 0)
	if a.prompt != "" {
		t.Fatalf("release over unchanged Cancel left %q open", a.prompt)
	}
}

func TestListingRefreshInvalidatesRows(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo", files: make([]project.Item, 2)}
	a.dialogState = dialogState{prompt: "quick", picker: p}
	a.applyListing(listing{rows: []project.Item{{Path: "a.go"}, {Path: "old.go"}}, total: 2})
	x, y := modalPosition(t, a, "old.go")
	mouse(a, x, y, tcell.Button1)
	a.applyListing(listing{rows: []project.Item{{Path: "b.go"}, {Path: "new.go"}}, total: 2})
	mouse(a, x, y, 0)
	if s := screenText(a); p.index != 0 || !strings.Contains(s, "new.go") || strings.Contains(s, "old.go") {
		t.Fatal("stale label or row press after refresh", s)
	}
}

func TestHelpOwnsFocus(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	p := &picker{root: "/repo", rows: make([]project.Item, 20), total: 20}
	a.dialogState = dialogState{prompt: "open", picker: p}
	for _, focus := range []int{0, 1, 2} {
		a.focus = focus
		before := screenText(a)
		press(a, tcell.KeyCtrlP, "?")
		if s := screenText(a); strings.Count(s, "▶") != 1 || strings.Count(s, "«") != 1 || !strings.Contains(s, "▶« Back »") {
			t.Errorf("parent still active at focus %d", focus)
		}
		press(a, tcell.KeyEsc, tcell.KeyEsc)
		if screenText(a) != before {
			t.Fatal("parent state changed")
		}
	}
}

func TestActiveFrameAndListSurface(t *testing.T) {
	isolateState(t)
	for _, palette := range []palette{classicPalette(), limitedPalette()} {
		a := setup(t, 80, 25)
		a.palette = palette
		press(a, tcell.KeyCtrlJ)
		if s := screenText(a); !strings.Contains(s, "╔═[■]") || !strings.Contains(s, "▶ Line number") || !strings.Contains(s, "« OK »") {
			t.Error("missing full line label, padded buttons or active frame")
		}
		a.dialogState = dialogState{prompt: "open", picker: &picker{rows: []project.Item{{Path: "first"}, {Path: "second"}}, total: 2}}
		x, y := modalPosition(t, a, "second")
		_, st, _ := a.screen.Get(x, y)
		_, bg, _ := st.Decompose()
		for _, other := range []role{dialogText, selection} {
			_, otherBG, _ := palette[other].Decompose()
			if bg == otherBG {
				t.Errorf("list background matches role %d", other)
			}
		}
		if !strings.Contains(screenText(a), "┌  Folders") {
			t.Error("list must retain a single frame")
		}
	}
}

func TestOpenFileInfo(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	writeFixture(t, root, "a.go", "abc")
	writeFixture(t, root, "b東京.go", "second")
	a := setup(t, 80, 25)
	t.Chdir(root)
	press(a, tcell.KeyCtrlO)
	waitPicker(t, a)
	if !strings.Contains(screenText(a), "Open: "+shortName(filepath.Join(a.picker.root, "a.go"), 64)) {
		t.Error("missing selected path")
	}
	first := a.nextFileInfo()
	press(a, tcell.KeyDown)
	if first == nil || a.nextFileInfo() != first {
		t.Fatal("lookups must be serialized")
	}
	a.applyFileInfo(<-first)
	if strings.Contains(screenText(a), "3 bytes") {
		t.Fatal("stale file information")
	}
	second := a.nextFileInfo()
	if second == nil {
		t.Fatal("missing lookup for new selection")
	}
	a.applyFileInfo(<-second)
	if s := screenText(a); !strings.Contains(s, "b東京.go") || !strings.Contains(s, "6 bytes") || a.nextFileInfo() != nil {
		t.Fatal(s)
	}
	a.screen.SetSize(40, 14)
	modalPosition(t, a, "b東京.go")
	if s := screenText(a); !strings.Contains(s, "Open: ") || strings.Contains(s, "6 bytes") {
		t.Fatal(s)
	}
	a.screen.SetSize(80, 25)
	typeText(a, "typed")
	if strings.Contains(screenText(a), "Open: ") {
		t.Fatal("stale selection behind typed path")
	}
	press(a, tcell.KeyCtrlU)
	if err := os.Remove(filepath.Join(root, "a.go")); err != nil {
		t.Fatal(err)
	}
	missing := a.nextFileInfo()
	if missing == nil {
		t.Fatal("missing request")
	}
	a.applyFileInfo(<-missing)
	if a.nextFileInfo() != nil || strings.Contains(screenText(a), " bytes") {
		t.Fatal("failed stat should leave just the path")
	}
	press(a, tcell.KeyDown)
	late := a.nextFileInfo()
	if late == nil {
		t.Fatal("expected lookup")
	}
	press(a, tcell.KeyEsc)
	<-late
	if a.nextFileInfo() != nil || a.prompt != "" {
		t.Fatal("cancelled picker owns no replies")
	}
}

package ide

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestFormListNavigation(t *testing.T) {
	index := 0
	l := formList{index: &index, count: 11, page: 4}
	for _, tc := range []struct {
		key  tcell.Key
		want int
	}{
		{tcell.KeyUp, 0}, {tcell.KeyPgDn, 4}, {tcell.KeyEnd, 10}, {tcell.KeyDown, 10}, {tcell.KeyPgUp, 6}, {tcell.KeyHome, 0},
	} {
		l.move(tc.key)
		if index != tc.want {
			t.Fatalf("key %d: got %d, want %d", tc.key, index, tc.want)
		}
	}
	l.count = 0
	l.move(tcell.KeyEnd)
	if index != 0 {
		t.Fatal("moved into empty list")
	}
}

func TestModalDecisions(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := openPath(t, a, fixture(t, t.TempDir(), "file.go"))
	typeText(a, "draft")
	original := d.Text()
	for _, tc := range []struct {
		id     string
		letter rune
	}{{"reload", 'r'}, {"discard", 'd'}, {"endings", 'w'}} {
		if tc.id == "discard" {
			a.beginBatch("close", "")
		} else {
			a.dialogState = dialogState{prompt: tc.id}
		}
		for _, mod := range []tcell.ModMask{tcell.ModCtrl, tcell.ModAlt, tcell.ModMeta} {
			a.key(tcell.NewEventKey(tcell.KeyRune, tc.letter, mod))
		}
		a.inputEvent(tcell.NewEventPaste(true))
		typeText(a, "drslw")
		a.inputEvent(tcell.NewEventPaste(false))
		if a.prompt != tc.id || a.current() != d || d.Text() != original || !d.dirty() {
			t.Fatal(tc.id, screenText(a))
		}
		if tc.id == "discard" {
			press(a, tcell.KeyBacktab)
		}
		press(a, tcell.KeyEnter)
		if a.prompt != "" || a.batch != nil || !d.dirty() || d.Text() != original {
			t.Fatal(tc.id, screenText(a))
		}
	}
}

func TestOpenFormMouseAndPaste(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.dialogState = dialogState{prompt: "open", picker: &picker{rows: []project.Item{{Path: "one.go"}, {Path: "two.go"}}, total: 2}}
	find := func(label string) (int, int) {
		for y, line := range strings.Split(screenText(a), "\n") {
			if i := strings.Index(line, label); i >= 0 {
				return widthOf(line[:i]), y
			}
		}
		t.Fatal(label, screenText(a))
		return 0, 0
	}
	x, y := find("[ Browse ]")
	click(a, x, y)
	if a.focus != 0 || a.results != nil {
		t.Fatal("disabled action accepted mouse")
	}
	press(a, tcell.KeyTab, tcell.KeyTab, tcell.KeyTab)
	if !strings.Contains(screenText(a), "▶[ Cancel ]") {
		t.Fatal("Tab did not skip Browse", screenText(a))
	}
	press(a, tcell.KeyBacktab, tcell.KeyBacktab, tcell.KeyBacktab)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "böhn.go")
	a.inputEvent(tcell.NewEventPaste(false))
	if string(a.input) != "böhn.go" || a.results != nil || strings.Contains(screenText(a), "› one.go") {
		t.Fatal("ambiguous typed path", screenText(a))
	}
	x, y = find("two.go")
	click(a, x, y)
	if a.picker.index != 1 || !a.picker.useRow || a.focus != 1 {
		t.Fatal(screenText(a))
	}
	before := screenText(a)
	press(a, tcell.KeyF1, tcell.KeyF1)
	click(a, x, y)
	press(a, tcell.KeyEsc, tcell.KeyEsc)
	if before != screenText(a) {
		t.Fatal("nested help changed selection", screenText(a))
	}
}

func TestModalResizeRecovery(t *testing.T) {
	isolateState(t)
	t.Chdir(t.TempDir())
	for _, palette := range []palette{classicPalette(), limitedPalette()} {
		a := setup(t, 80, 25)
		a.palette = palette
		for _, id := range []string{"new", "newFile", "save", "copy", "project", "openWorkspace", "goToLine", "find", "replace", "findFiles"} {
			a.dialogState = dialogState{prompt: id}
			typeText(a, "draftcafé")
			press(a, tcell.KeyTab)
			before := screenText(a)
			for _, size := range [][2]int{{132, 43}, {40, 14}, {24, 8}, {80, 25}} {
				a.screen.SetSize(size[0], size[1])
				s := screenText(a)
				if size[0] < 40 {
					if !strings.Contains(s, "Resize to") {
						t.Fatal(s)
					}
					press(a, tcell.KeyEnter)
					continue
				}
				if !strings.Contains(s, "▶") || !strings.Contains(s, "Cancel") || !strings.Contains(s, "draftcafé") || string(a.input) != "draftcafé" {
					t.Fatal(id, s)
				}
			}
			if screenText(a) != before {
				t.Fatal(id, screenText(a))
			}
			press(a, tcell.KeyEsc)
		}
	}
}

func TestPickerUsesAvailableRows(t *testing.T) {
	isolateState(t)
	a := setup(t, 132, 43)
	p := &picker{rows: make([]project.Item, 2), total: 2}
	a.dialogState = dialogState{prompt: "open", picker: p}
	if page := a.pickerForm().list.page; page < 2 || page > 10 {
		t.Fatalf("two files used %d rows", page)
	}
	p.rows = make([]project.Item, 60)
	p.total = len(p.rows)
	page := a.pickerForm().list.page
	press(a, tcell.KeyPgDn)
	if page <= 15 || p.index != page || a.focus != 0 {
		t.Fatal(page, p.index, a.focus)
	}
	a.prompt = "quick"
	p.files = p.rows
	p.rows = p.rows[:1]
	p.index, p.total = 0, 1
	if a.pickerForm().list.page != page {
		t.Fatal("filtering moved the query field")
	}
}

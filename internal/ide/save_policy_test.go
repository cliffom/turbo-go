package ide

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestProtectedSave(t *testing.T) {
	for _, tc := range []struct{ name, disk, problem string }{
		{"read-only", "package main\nfunc main(){}\n", "read-only"},
		{"mixed", "package main\r\nfunc main(){}\n", "mixed"},
		{"external", "package main\nfunc main(){}\n", "changed on disk"},
	} {
		for _, key := range []any{tcell.KeyCtrlS, "fl", tcell.KeyCtrlB, tcell.KeyCtrlR} {
			t.Run(tc.name+"/"+fmt.Sprint(key), func(t *testing.T) {
				isolateState(t)
				root := t.TempDir()
				writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
				path := writeFixture(t, root, "main.go", tc.disk)
				a := launch(t, path, false, 80, 25)
				waitDiscovery(t, a)
				d := a.current()
				// The workspace resolves symlinks in the temporary directory.
				original := d.path
				d.Insert("// café\n")
				draft, disk := d.Text(), tc.disk
				switch tc.name {
				case "read-only":
					if err := os.Chmod(path, 0444); err != nil {
						t.Fatal(err)
					}
				case "external":
					disk = strings.ReplaceAll(disk, "\n", "\r\n")
					writeFixture(t, root, "main.go", disk)
				}
				if path, ok := key.(string); ok {
					press(a, tcell.KeyCtrlP, path)
				} else {
					press(a, key)
				}
				wait(t, a)
				checkFile(t, path, disk)
				screen := screenText(a)
				if !strings.Contains(strings.ToLower(screen), tc.problem) || !strings.Contains(screen, "Save a Copy") ||
					a.job != nil || a.output != "" || a.current() != d || !d.dirty() || d.Text() != draft || !d.CanUndo() {
					t.Fatal(screen, a.items)
				}
				if tc.name == "mixed" && key == tcell.KeyCtrlS {
					typeText(a, "c")
				} else {
					press(a, tcell.KeyCtrlP, "fc")
				}
				typeText(a, "rescue.txt")
				press(a, tcell.KeyEnter)
				checkFile(t, filepath.Join(root, "rescue.txt"), draft)
				checkFile(t, path, disk)
				if a.current() != d || !d.dirty() || d.Text() != draft || d.path != original {
					t.Fatal("copy changed original document")
				}
			})
		}
	}
}

func TestEditHistoryAfterSaveConflict(t *testing.T) {
	isolateState(t)
	root := t.TempDir()
	path := writeFixture(t, root, "note.txt", "original")
	a := setup(t, 80, 25)
	d := openPath(t, a, path)
	d.Insert("λ\n")
	writeFixture(t, root, "note.txt", "external")
	press(a, tcell.KeyCtrlS)
	if !strings.Contains(screenText(a), "changed on disk") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlZ)
	if d.Text() != "original" || d.dirty() || !d.CanRedo() {
		t.Fatal("undo after failed save lost the original revision")
	}
	press(a, tcell.KeyCtrlY, "界", tcell.KeyCtrlZ, "新")
	if d.Text() != "λ\n新original" || !d.dirty() || d.CanRedo() {
		t.Fatal("edit after failed save retained the wrong branch", d.Text())
	}
	checkFile(t, path, "external")
}

func TestChooseLineEndings(t *testing.T) {
	for _, tc := range []struct{ key, ending string }{{"l", "\n"}, {"w", "\r\n"}} {
		t.Run(tc.key, func(t *testing.T) {
			isolateState(t)
			const mixed = "first\r\nsecond\nlast"
			path := writeFixture(t, t.TempDir(), "note.txt", mixed)
			a := setup(t, 80, 25)
			d := openPath(t, a, path)
			d.Insert("界")
			press(a, tcell.KeyCtrlS)
			if !strings.Contains(screenText(a), "Mixed line endings") {
				t.Fatal(screenText(a))
			}
			// Menu shortcuts must never confirm a whole-file conversion.
			for _, key := range "wlc" {
				press(a, tcell.KeyCtrlP, string(key))
				checkFile(t, path, mixed)
				if a.prompt != "endings" {
					t.Fatal("menu shortcut chose a format or copy")
				}
			}
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "lw")
			a.inputEvent(tcell.NewEventPaste(false))
			if a.prompt != "endings" || len(a.input) != 0 {
				t.Fatal("paste reached conversion prompt")
			}
			press(a, tcell.KeyEsc)
			checkFile(t, path, mixed)
			if !d.dirty() || a.prompt != "" {
				t.Fatal("cancel lost edits")
			}
			press(a, tcell.KeyCtrlS)
			typeText(a, tc.key)
			for i := range 2 {
				if i == 1 {
					d.Insert("é")
					press(a, tcell.KeyCtrlS)
				}
				checkFile(t, path, strings.ReplaceAll(d.Text(), "\n", tc.ending))
				if d.dirty() || a.prompt != "" {
					t.Fatal(screenText(a))
				}
			}
		})
	}
}

func TestMixedRevisionConflict(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root := t.TempDir()
	first := openPath(t, a, writeFixture(t, root, "a.txt", "first"))
	first.Insert("saved ")
	path := writeFixture(t, root, "b.txt", "a\r\nb\nc")
	d := openPath(t, a, path)
	d.Insert("draft ")
	last := openPath(t, a, writeFixture(t, root, "c.txt", "last"))
	last.Insert("pending ")
	press(a, tcell.KeyCtrlP, "fl")
	checkFile(t, first.path, first.Text())
	checkFile(t, last.path, "last")
	if first.dirty() || a.current() != d || !last.dirty() || !d.dirty() || a.batch != nil {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlS)
	// Same normalized text and numbers of each ending, different positions.
	const external = "a\nb\r\nc"
	writeFixture(t, root, "b.txt", external)
	typeText(a, "l")
	checkFile(t, path, external)
	if !d.dirty() || !strings.Contains(screenText(a), "changed on disk") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "fd")
	typeText(a, "r")
	if d.dirty() || d.Text() != "a\nb\nc" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlZ, tcell.KeyCtrlS)
	typeText(a, "w")
	checkFile(t, path, "draft a\r\nb\r\nc")
}

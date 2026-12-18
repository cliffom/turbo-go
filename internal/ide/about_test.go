package ide

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestAbout(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		a := setupWithProgram(t, size[0], size[1])
		a.bundleVersions = &project.BundleVersions{Go: "1.2.3", Gopls: "v0.4.5", Delve: "v1.6.7", Graphics: "v0.8.9"}
		press(a, "// draft")
		before := screenText(a)
		press(a, tcell.KeyCtrlP, "ha")
		screen := screenText(a)
		for _, want := range []string{"About", "Turbo Go", "Michael Clifford (@cliffom)", "A Suite Potato Spud", project.IDEVersion(), "1.2.3", "v0.4.5", "v1.6.7", "Turbo Graphics  v0.8.9", "Enter OK"} {
			if !strings.Contains(screen, want) {
				t.Fatalf("missing %q\n%s", want, screen)
			}
		}
		press(a, tcell.KeyCtrlP, "?")
		if !strings.Contains(screenText(a), "Help • About") {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if screenText(a) != screen {
			t.Fatal("lost About", screenText(a))
		}
		press(a, tcell.KeyEnter)
		if !a.current().dirty() || screenText(a) != before {
			t.Fatal("changed draft", screenText(a))
		}
		press(a, tcell.KeyCtrlP, "hh", tcell.KeyDown)
		help := screenText(a)
		press(a, tcell.KeyCtrlP, "ha")
		if a.prompt != promptAbout {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyEsc)
		if screenText(a) != help {
			t.Fatal("lost help position", screenText(a))
		}
	}
}

func TestAboutPreservesDiagnosticPreview(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.current().path = filepath.Join(t.TempDir(), "main.go")
	a.messages("main.go:8:2: typo")
	for _, mode := range []string{" ", "p"} {
		press(a, mode)
		before := screenText(a)
		preview := a.peek
		if preview == nil || preview.doc == nil {
			t.Fatal(before)
		}
		press(a, tcell.KeyCtrlP, "ha")
		if s := screenText(a); a.prompt != promptAbout || !strings.Contains(s, "About") {
			t.Fatal(s)
		}
		press(a, tcell.KeyEsc)
		if after := screenText(a); a.peek != preview || after != before {
			t.Fatal("About changed the diagnostic preview", after)
		}
		press(a, tcell.KeyEsc)
	}
}

func TestAboutMouseAndMissingBundle(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	a.graphicsBundle = filepath.Join(t.TempDir(), project.GraphicsBundle)
	clickModalText(t, a, "Help")
	clickModalText(t, a, "About")
	pending := a.versionResult
	if pending == nil || a.prompt != promptAbout {
		t.Fatal(screenText(a))
	}
	clickModalText(t, a, "OK")
	if a.prompt != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlQ, "/version", tcell.KeyEnter)
	if a.prompt != promptAbout {
		t.Fatal(screenText(a))
	}
	if a.versionResult != pending {
		t.Fatal("restarted bundle read")
	}
	versions := <-pending
	a.bundleVersions, a.versionResult = &versions, nil
	if s := screenText(a); strings.Count(s, "unavailable") != 4 || !strings.Contains(s, "Bundled Go SDK  unavailable") {
		t.Fatal(s)
	}
}

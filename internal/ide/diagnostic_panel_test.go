package ide

import (
	"image"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestDiagnosticPanel(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	d.path = filepath.Join(t.TempDir(), "main.go")
	d.Insert("// dirty\n")
	a.add(newDocument("other.go", "package main"))
	a.target.Dir = t.TempDir()
	target := a.target
	press(a, tcell.KeyCtrlP, "wt")
	a.messages("header\n" + d.path + ":2:2: mistake\n" + strings.Repeat("note ", 30))
	press(a, tcell.KeyCtrlP, "cl", tcell.KeyDown, tcell.KeyRight)
	if s := screenText(a); !strings.Contains(s, "▶ Messages") || !strings.Contains(s, "┐╔") || a.selected != 2 || a.messageOffset != 8 {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	if s := screenText(a); !a.editable() || !strings.Contains(s, " Messages ") || strings.Contains(s, "▶ Messages") {
		t.Fatal(s)
	}
	for _, size := range [][2]int{{40, 14}, {39, 13}, {80, 25}, {132, 43}} {
		a.screen.(tcell.SimulationScreen).SetSize(size[0], size[1])
		s := screenText(a)
		if size[0] == 39 {
			if len(a.mouse.windows) != 0 || len(a.mouse.controls) != 0 {
				t.Fatal("hidden controls")
			}
			continue
		}
		for _, window := range a.mouse.windows {
			if !window.rect.In(a.desktop()) {
				t.Fatal("stale window hit area", s)
			}
		}
		if _, ok := a.windowAt(image.Pt(6, size[1]-3)); ok || !strings.Contains(s, " Messages ") {
			t.Fatal(s)
		}
	}
	press(a, tcell.KeyCtrlP, "cm")
	if a.messageOffset != 8 || a.selected != 2 || a.view != "Messages" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyUp, tcell.KeyEnter)
	if a.current() != d || d.Col() != 1 || d.Row() != 1 || !a.editable() || !a.docked {
		t.Fatal(screenText(a))
	}
	typeText(a, "x")
	if !strings.Contains(d.Text(), "pxackage") || a.target != target {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlF)
	if a.diagnosticHeight() != 0 {
		t.Fatal("dialog did not get priority")
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlP, "cll")
	if !a.editable() || a.docked || !a.tiled || a.desktop().Dy() != 41 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "cm")
	if a.diagnosticHeight() != 0 || a.selected != 1 {
		t.Fatal("lost original list")
	}
}

func TestDiagnosticPanelYields(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	press(a, tcell.KeyCtrlP, "cl")
	if s := screenText(a); !strings.Contains(s, "▶ Live Problems") || !strings.Contains(s, "No problems reported") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	defer func() { a.job = nil }()
	a.job = &job{running: true}
	a.view = "User Screen"
	if a.diagnosticHeight() != 0 {
		t.Fatal("panel over program input")
	}
	a.view = ""
	a.paused = &debug.Stop{Locals: []string{"answer = 40"}}
	a.source = a.current()
	s := screenText(a)
	a.job, a.paused, a.source = nil, nil, nil
	if !strings.Contains(s, "answer = 40") || strings.Contains(s, "Live Problems") {
		t.Fatal(s)
	}
	if s := screenText(a); !strings.Contains(s, "Live Problems") {
		t.Fatal(s)
	}
	a.messages("new failure")
	if s := screenText(a); !strings.Contains(s, "▶ Messages") || !strings.Contains(s, "new failure") {
		t.Fatal(s)
	}
}

func TestDiagnosticPreview(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	d := newDocument(writeFixture(t, root, "main.go", "πx"), "πx")
	a.add(d)
	d.Insert("draft\n")
	press(a, tcell.KeyCtrlA)
	other := writeFixture(t, root, "other.go", "package other\nvar x = y")
	before := a.bookmark()
	a.messages("main.go:2:3: first\nother.go:2:9: second\nmissing.go:1:1: gone\nmain.go:2:2: bad byte\nheader")
	press(a, " ")
	if s := screenText(a); !strings.Contains(s, "draft") || !strings.Contains(s, "2:2  Read only") || a.bookmark() != before || a.view != "Messages" {
		t.Fatal(s)
	}
	press(a, tcell.KeyDown)
	if a.peek != nil || a.selected != 1 {
		t.Fatal("single preview followed selection")
	}
	press(a, "p")
	delayed := a.previewResult
	if delayed == nil {
		t.Fatal("no read")
	}
	press(a, tcell.KeyUp)
	select {
	case <-delayed:
	case <-time.After(3 * time.Second):
		t.Fatal("first read failed to finish")
	}
	if a.previewResult != nil || a.peek.doc.path != d.path {
		t.Fatal("stale response still attached")
	}
	waitPreview := func() {
		t.Helper()
		select {
		case n := <-a.previewResult:
			a.showPreview(n)
		case <-time.After(3 * time.Second):
			t.Fatal(screenText(a))
		}
	}
	press(a, tcell.KeyDown)
	waitPreview()
	if s := screenText(a); !strings.Contains(s, "var x = y") || a.peek.doc.path != other || a.peek.doc.Col() != 8 || len(a.windows) != 2 || len(a.recent) != 0 || len(a.lang.back) != 0 || a.bookmark() != before {
		t.Fatal(s)
	}
	press(a, tcell.KeyDown)
	waitPreview()
	if s := screenText(a); !strings.Contains(s, "Cannot open") {
		t.Fatal(s)
	}
	press(a, tcell.KeyDown)
	if s := screenText(a); !strings.Contains(s, "Invalid position") {
		t.Fatal(s)
	}
	press(a, tcell.KeyDown)
	if s := screenText(a); !strings.Contains(s, "Select a source location") {
		t.Fatal(s)
	}
	press(a, tcell.KeyUp, tcell.KeyUp, tcell.KeyUp, tcell.KeyEsc)
	if a.previewResult != nil || a.peek != nil || a.view != "Messages" || a.bookmark() != before || !d.dirty() || len(a.recent) != 0 {
		t.Fatal(screenText(a))
	}
	press(a, "p", tcell.KeyEnter)
	waitSource(t, a)
	if a.current().path != other || a.current().Row() != 1 || a.current().Col() != 8 || a.peek != nil || !a.editable() || len(a.windows) != 3 {
		t.Fatal(screenText(a))
	}
}

func TestDiagnosticPreviewRefresh(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 40, 14)
	d := a.current()
	d.path = "file.go"
	d.Insert("draft\n")
	file := a.lang.snapshotFile(d)
	first := lsp.Diagnostic{Message: "one"}
	second := lsp.Diagnostic{Message: strings.Repeat("wide 日本語\n", 12) + "last word"}
	second.Range.Start.Line = 1
	publish := func(rows ...lsp.Diagnostic) {
		a.languageEvent(lsp.Event{Path: file.Path, Version: file.Version, Problems: rows})
	}
	publish(first, second)
	press(a, tcell.KeyCtrlK, "pl", tcell.KeyDown, "p")
	if s := screenText(a); !strings.Contains(s, "2:1  Read only") || !strings.Contains(s, "▶ Live Problems") {
		t.Fatal(s)
	}
	for range 20 {
		press(a, tcell.KeyRight)
	}
	if s := screenText(a); !strings.Contains(s, "last word") {
		t.Fatal(s)
	}
	second.Range.Start.Line = 2
	publish(second)
	if s := screenText(a); !strings.Contains(s, "3:1  Read only") || a.lang.problem != 0 {
		t.Fatal(s)
	}
	publish()
	if s := screenText(a); !strings.Contains(s, "No problems reported") || strings.Contains(s, "3:1  Read only") {
		t.Fatal(s)
	}
	publish(first, second)
	a.draw()
	press(a, tcell.KeyDown, tcell.KeyEnter)
	if !a.editable() || d.Row() != 2 || a.peek != nil || !a.docked {
		t.Fatal(screenText(a))
	}
	publish(first)
	a.draw()
	press(a, tcell.KeyCtrlQ, "n")
	if d.Row() != 0 {
		t.Fatal(screenText(a))
	}
}

func TestDiagnosticPreviewOptions(t *testing.T) {
	isolateState(t)
	a := setupWithProgram(t, 80, 25)
	d := a.current()
	d.path = filepath.Join(t.TempDir(), "main.go")
	a.messages("main.go:8:2: typo")
	press(a, "p")
	s := screenText(a)
	if _, style, _ := a.screen.Get(7, 2); style != a.palette[keyword] || !strings.Contains(s, "  1│package main") {
		t.Fatal("missing syntax color", s)
	}
	if _, style, _ := a.screen.Get(7+5, 6); style != a.palette[callName] {
		t.Fatal("missing function color in preview", s)
	}
	press(a, tcell.KeyCtrlP, "os", tcell.KeyCtrlP, "ol")
	s = screenText(a)
	if _, style, _ := a.screen.Get(4, 2); style != a.palette[sourceText] || !strings.Contains(s, "│  │package main") {
		t.Fatal("unexpected style or line numbers", s)
	}
	press(a, tcell.KeyCtrlP, "w1")
	if s := screenText(a); !a.editable() || a.peek != nil || len(a.mouse.windows) != 1 {
		t.Fatal(s)
	}
}

func TestDiagnosticPreviewCancellation(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.current().path = filepath.Join(t.TempDir(), "main.go")
	a.messages("other.go:1:1: missing")
	press(a, "p")
	if a.previewResult == nil {
		t.Fatal("expected pending read")
	}
	a.messages("new build")
	if a.previewResult != nil || a.peek != nil {
		t.Fatal("superseded preview survived rebuild")
	}
	a.messages("other.go:1:1: missing")
	press(a, "p", tcell.KeyCtrlP, "fw")
	if a.previewResult != nil || a.peek != nil || a.prompt != "openWorkspace" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, "p")
	a.screen.(tcell.SimulationScreen).SetSize(39, 13)
	press(a, "l", tcell.KeyEnter)
	if a.docked || a.peek == nil || a.navigation != nil {
		t.Fatal("hidden list accepted keys")
	}
	press(a, tcell.KeyEsc)
	if a.previewResult != nil || a.peek != nil || !a.diagnosticList() {
		t.Fatal("Esc lost original list")
	}
}

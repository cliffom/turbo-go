package ide

import (
	"archive/zip"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func graphicsApp(t *testing.T, width, height int) *app {
	t.Helper()
	tools := os.Getenv("TGO_TEST_GRAPHICS_DIR")
	if tools == "" {
		t.Skip("make test builds the graphics bundle")
	}
	isolateState(t)
	t.Setenv("GOPROXY", "off")
	t.Setenv("CGO_ENABLED", "0")
	t.Setenv("GOMODCACHE", t.TempDir())
	a := setup(t, width, height)
	a.graphicsBundle = filepath.Join(tools, project.GraphicsBundle)
	return a
}

func TestNewGraphicsProject(t *testing.T) {
	for _, size := range [][2]int{{80, 25}, {132, 43}, {40, 14}} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			a := graphicsApp(t, size[0], size[1])
			root, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			writeFixture(t, root, "go.work", "go 1.22\nuse ./other\n")
			writeFixture(t, root, "other/go.mod", "module example.org/other\ngo 1.22\n")
			d := a.current()
			press(a, "// keep me")
			target := project.NewProgramTarget(filepath.Join(root, "other", "main.go"))
			a.setTarget(target)
			dir := filepath.Join(root, "my drawing")
			submitName(a, "fg", dir)
			if !a.copyingGraphics() || !strings.Contains(screenText(a), "Copying graphics") {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			if a.prompt != "" || a.current() != d || a.target != target || !d.dirty() {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyCtrlP, "fg", root, tcell.KeyEnter)
			waitPicker(t, a)
			if a.problem == "" || a.current() != d || a.target != target {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			switch size[0] {
			case 132:
				clickModalText(t, a, "File")
				clickModalText(t, a, "New Graphics Project")
				typeText(a, dir)
				clickModalText(t, a, "Create »")
			case 40:
				press(a, tcell.KeyCtrlQ, "/", "new graphics", tcell.KeyEnter)
				a.screen.(tcell.SimulationScreen).SetSize(80, 25)
				press(a, dir, tcell.KeyEnter)
			default:
				press(a, tcell.KeyCtrlP, "fg", tcell.KeyCtrlP, "?")
				if !strings.Contains(screenText(a), "offline graphics") {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc, dir, tcell.KeyEnter)
			}
			waitPicker(t, a)
			if a.job != nil || a.prompt != "" || a.current().dirty() || !project.SamePath(a.current().path, filepath.Join(dir, "main.go")) || !strings.Contains(a.current().Text(), "screen.Circle(320, 240, 100, graphics.Yellow)") || !project.SamePath(a.target.Dir, dir) || a.target.Work != "" || d.Text() != "// keep me" || !d.dirty() {
				t.Fatal(screenText(a), a.target)
			}
			if size[0] == 80 {
				tip, _, _ := strings.Cut(a.current().Text(), "\n")
				if !strings.Contains(screenText(a), tip) {
					t.Fatal("starter tip clipped at 80×25", screenText(a))
				}
				for _, name := range []string{"main.go", "go.mod", "go.sum"} {
					want, err := os.ReadFile(filepath.Join("..", "..", "templates", "graphics", name))
					if err != nil {
						t.Fatal(err)
					}
					checkFile(t, filepath.Join(dir, name), string(want))
				}
				if _, err := os.Stat(filepath.Join(dir, "graphics")); !os.IsNotExist(err) {
					t.Fatal("unexpected local graphics package", err)
				}
				press(a, tcell.KeyCtrlB)
				wait(t, a)
				if !strings.Contains(screenText(a), "Build successful") {
					t.Fatal(screenText(a))
				}
			}
		})
	}
}

func TestGraphicsFailureAndRetry(t *testing.T) {
	isolateState(t)
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	a.graphicsBundle = filepath.Join(root, project.GraphicsBundle)
	dir := filepath.Join(root, "new")
	submitName(a, "fg", dir)
	a.inputEvent(tcell.NewEventPaste(true))
	typeText(a, "late paste")
	waitPicker(t, a)
	a.inputEvent(tcell.NewEventPaste(false))
	if !strings.Contains(a.problem, "template unavailable") || string(a.input) != dir {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	a.add(newDocument(filepath.Join(dir, "graphics", "canvas.go"), "// missing file"))
	submitName(a, "fg", dir)
	waitPicker(t, a)
	if !strings.Contains(a.problem, "already open") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	submitName(a, "fn", dir)
	if a.current().Text() != project.Starter() {
		t.Fatal(screenText(a))
	}
}

func TestLiveGraphicsTools(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	a := graphicsApp(t, 80, 25)
	submitName(a, "fg", filepath.Join(t.TempDir(), "circle"))
	waitPicker(t, a)
	d, target := a.current(), a.target
	src := d.Text()
	row := strings.Index(src, "screen.Circle")
	if row < 0 {
		t.Fatal(screenText(a))
	}
	line := strings.Count(src[:row], "\n")
	col := strings.Index(d.Line(line), "Circle")
	a.startLanguage(exe)
	d.ReplaceText(strings.Replace(src, "screen.Circle", "screen.Cir", 1))
	d.Move(line, col+len("Cir"))
	press(a, tcell.KeyCtrlK, "m")
	waitLanguageQuery(t, a)
	if len(a.lang.popup.items) == 0 || a.lang.popup.items[0].Label != "Circle" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	d.ReplaceText(strings.Replace(src, "graphics.Yellow)", "graphics.LightCyan)", 1))
	d.Move(line, col)
	origin := a.bookmark()
	press(a, tcell.KeyCtrlQ, "h")
	waitLanguageQuery(t, a)
	if !strings.Contains(a.lang.popup.doc, "Circle outlines") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc, tcell.KeyCtrlQ, "g")
	waitLanguageQuery(t, a)
	waitSource(t, a)
	if a.current().name() != "shapes.go" || a.target != target {
		t.Fatal(screenText(a))
	}
	shape := a.current()
	press(a, tcell.KeyCtrlQ, "p")
	waitSource(t, a)
	if a.bookmark() != origin || !d.dirty() || !strings.Contains(d.Text(), "LightCyan)") {
		t.Fatal(screenText(a))
	}
	d.ReplaceText(strings.Replace(src, "screen.Circle", "screen.Circlx", 1))
	for attempt := range 2 {
		if attempt > 0 {
			press(a, tcell.KeyCtrlP, "og")
		}
		a.syncLanguage()
		timeout := time.After(60 * time.Second)
		for len(d.problems) == 0 || !strings.Contains(d.problems[0].Message, "Circlx") {
			select {
			case e := <-a.lang.events:
				a.languageEvent(e)
				a.syncLanguage()
			case <-timeout:
				t.Fatal("missing diagnostic", screenText(a))
			}
		}
		checkFile(t, d.path, src)
	}
	d.ReplaceText(src)
	shape.ReplaceText("// pending\n" + shape.Text())
	if err := os.WriteFile(shape.path, []byte("// external\n"), 0644); err != nil {
		t.Fatal(err)
	}
	press(a, tcell.KeyCtrlB)
	wait(t, a)
	if !shape.dirty() || a.target != target || !strings.Contains(screenText(a), "changed on disk") {
		t.Fatal(screenText(a))
	}
	checkFile(t, shape.path, "// external\n")
}

func selectGraphicsExample(t *testing.T, a *app, source project.GraphicsExample) {
	t.Helper()
	press(a, tcell.KeyHome)
	for range graphicsExamples {
		if graphicsExamples[a.exampleIndex].source == source {
			return
		}
		press(a, tcell.KeyDown)
	}
	t.Fatal("missing gallery example", source)
}

func TestGraphicsExampleHelp(t *testing.T) {
	for _, test := range []struct {
		source project.GraphicsExample
		name   string
		want   []string
	}{
		{project.DrawingLayers, "Drawing Layers", []string{"LightRed", "LightBlue", "DrawSprite", "DrawCanvas"}},
		{project.DrawHouse, "Draw a House", []string{"roof peak", "{280, 90}", "FillPolygon", "window radius"}},
		{project.PieChart, "Pie Chart", []string{"90 to 60", "PieSlice", "Sector", "white arcs"}},
		{project.TextScoreboard, "Text Scoreboard", []string{"TOP SCORES", "1000", "TextSize"}},
		{project.RoadMap, "Road Map", []string{"9 to 5", "LineDashed", "LineDotted"}},
		{project.PatchworkQuilt, "Patchwork Quilt", []string{"0b00111100", "FillHorizontal", "FillVertical"}},
		{project.Skyline, "Skyline", []string{"48 to 72", "gap", "LineBy", "MoveBy"}},
		{project.Dashboard, "Split-Screen Dashboard", []string{"leftPeak", "24 to 48", "rightTop", "44 to 56"}},
		{project.ConfirmQuit, "Confirm Quit", []string{"N to resume", "Y to quit", "HandleClose"}},
		{project.ColoringBook, "Coloring Book", []string{"R to reset", "Boundary", "openBorder"}},
		{project.TechnicalDrawing, "Technical Drawing", []string{"2 to 4", "0b11000000", "axes"}},
		{project.ArcadeTitle, "Arcade Title Screen", []string{"Arcade5x7", "BitmapFace", "1000"}},
		{project.TileEditor, "Tile Editor", []string{"C captures", "source blue", "in memory", "L reloads", "-png garden.png"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			press(a, tcell.KeyCtrlP, "fmg")
			selectGraphicsExample(t, a, test.source)
			checkHelp := func() {
				t.Helper()
				press(a, tcell.KeyCtrlP, "?")
				screen := screenText(a)
				for _, want := range append([]string{test.name, "Ctrl+P, F, M, G"}, test.want...) {
					if !strings.Contains(screen, want) {
						t.Fatalf("missing %q in example help\n%s", want, screen)
					}
				}
				if strings.Contains(screen, `\n`) {
					t.Fatal("literal newline escape in example help", screen)
				}
				if strings.Contains(screen, "Ctrl+P, F, G") || strings.Contains(screen, "graphics.LightCyan") {
					t.Fatal("starter help in the gallery", screen)
				}
				press(a, tcell.KeyEsc)
			}
			checkHelp()
			press(a, tcell.KeyEnter, "drawing")
			checkHelp()
			if a.prompt != promptNewGraphics || string(a.input) != "drawing" {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc, tcell.KeyEsc, tcell.KeyCtrlP, "fg", tcell.KeyCtrlP, "?")
			if screen := screenText(a); !strings.Contains(screen, "Ctrl+P, F, G") || !strings.Contains(screen, "graphics.LightCyan") || strings.Contains(screen, test.name) {
				t.Fatal(screen)
			}
		})
	}
}

func TestGraphicsExamples(t *testing.T) {
	a := graphicsApp(t, 80, 25)
	bundle, err := zip.OpenReader(a.graphicsBundle)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = bundle.Close() }()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	draft := a.current()
	press(a, "// unsaved", tcell.KeyCtrlP, "fmg")
	if a.prompt != promptDrawExamples {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlP, "?")
	if text := screenText(a); !strings.Contains(text, "screen.Circle") || !strings.Contains(text, "radius") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc)
	selectGraphicsExample(t, a, project.BrickBreaker)
	press(a, tcell.KeyCtrlP, "?")
	if _, text := a.helpTopic(); !strings.Contains(text, "paddleWidth") || !strings.Contains(text, "Ctrl+K, M") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc, tcell.KeyDown, tcell.KeyCtrlP, "?")
	screenHelp := screenText(a)
	for _, want := range []string{"MustNewSprite panics", "Use NewSprite", "palette color", "Add a space"} {
		if !strings.Contains(screenHelp, want) {
			t.Fatalf("missing %q in Pixel Sprites help\n%s", want, screenHelp)
		}
	}
	press(a, tcell.KeyEsc, tcell.KeyDown, tcell.KeyCtrlP, "?")
	if _, text := a.helpTopic(); !strings.Contains(text, "first Sprite()") || !strings.Contains(text, "fill color") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc, tcell.KeyDown, tcell.KeyCtrlP, "?")
	if _, text := a.helpTopic(); !strings.Contains(text, "taking the snapshot") || !strings.Contains(text, "Which flowers change") {
		t.Fatal(text)
	}
	press(a, tcell.KeyEsc, tcell.KeyEnd, tcell.KeyEnter, root, tcell.KeyEnter)
	waitPicker(t, a)
	if a.problem == "" || a.current() != draft || a.target.Dir != "" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	if a.prompt != promptDrawExamples || a.exampleIndex != len(graphicsExamples)-1 {
		t.Fatal(screenText(a))
	}
	screen := a.screen.(tcell.SimulationScreen)
	screen.SetSize(40, 14)
	if !strings.Contains(screenText(a), "› Tile Editor") {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEnter, filepath.Join(root, "cancel"), tcell.KeyEnter, tcell.KeyEsc)
	if a.results != nil || a.prompt != promptDrawExamples {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyEsc)
	screen.SetSize(132, 43)
	for i, e := range graphicsExamples {
		if i == 0 {
			clickModalText(t, a, "File")
			clickModalText(t, a, "Examples")
			clickModalText(t, a, "Graphics…")
			clickModalText(t, a, e.name)
			clickModalText(t, a, "Choose »")
		} else {
			press(a, tcell.KeyCtrlP, "fmg")
			for range i {
				press(a, tcell.KeyDown)
			}
			press(a, tcell.KeyEnter)
		}
		dir := filepath.Join(root, e.name)
		if a.prompt != promptNewGraphics || !strings.Contains(screenText(a), e.name) {
			t.Fatal(screenText(a))
		}
		press(a, dir, tcell.KeyEnter)
		waitPicker(t, a)
		if a.prompt != "" || a.job != nil || a.target.Dir != dir || draft.Text() != "// unsaved" || !draft.dirty() {
			t.Fatal(screenText(a))
		}
		src, err := fs.ReadFile(bundle, "examples/"+string(e.source)+"/main.go")
		if err != nil {
			t.Fatal(err)
		}
		if a.current().Text() != string(src) {
			t.Fatal(e.name, "wrong source")
		}
		switch e.source {
		case project.PixelSprites, project.DrawingSprites, project.DrawingLayers, project.DrawHouse, project.PieChart,
			project.TextScoreboard, project.RoadMap, project.PatchworkQuilt, project.Skyline, project.Dashboard,
			project.ConfirmQuit, project.ColoringBook, project.TechnicalDrawing, project.ArcadeTitle, project.TileEditor:
			press(a, tcell.KeyCtrlB)
			wait(t, a)
			if !strings.Contains(screenText(a), "Build successful") {
				t.Fatal(screenText(a))
			}
		}
		if _, err := os.Stat(filepath.Join(dir, "examples")); !os.IsNotExist(err) {
			t.Fatal("copied unrelated examples", err)
		}
	}
	a.scans.Wait()
	if files, err := os.ReadDir(root); err != nil || len(files) != len(graphicsExamples) {
		t.Fatal(files, err)
	}
}

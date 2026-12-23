package debug_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestDelve(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("put dlv on PATH to exercise the real debugger")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "hello")
	file, err := project.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "hello")
	if err := runner.Build(ctx, dir, bin, true); err != nil {
		t.Fatal(err)
	}
	commands := make(chan debug.Command, 2)
	commands <- debug.StepOver
	commands <- debug.Continue
	var stops []debug.Stop
	var output strings.Builder
	session := debug.Session{Binary: bin, Dir: dir, Breakpoints: []debug.Breakpoints{{Path: file, Lines: []int{7}}}, Commands: commands,
		Paused: func(s debug.Stop) { t.Log(s); stops = append(stops, s) }, Output: func(s string) { output.WriteString(s) }}
	if err := session.Run(ctx); err != nil {
		t.Fatalf("%v\n%s", err, output.String())
	}
	if len(stops) != 2 {
		t.Fatalf("expected two stops, got %v, output %s", stops, output.String())
	}
	for i, want := range []string{"answer = 40", "answer = 42"} {
		s := stops[i]
		if s.Line != 7+i || filepath.Base(s.Path) != "main.go" || !strings.Contains(strings.Join(s.Locals, " "), want) {
			t.Errorf("stop %d: %+v, want %s", i, s, want)
		}
	}
	if !strings.Contains(output.String(), "Hello, Turbo Go! 42") {
		t.Errorf("output: %s", output.String())
	}
}

func TestStepInto(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "step")
	const fixture = `package main
func increment(n int) int {
	return n + 1
}

func main() {
	x := 1
	x = increment(x)
	println(x)
}
`
	file, err := project.Create(dir, fixture)
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "step")
	if err := runner.Build(ctx, dir, binary, true); err != nil {
		t.Fatal(err)
	}
	commands := make(chan debug.Command, 2)
	commands <- debug.StepInto
	commands <- debug.Continue
	var lines []int
	prefix, _, _ := strings.Cut(fixture, "x = increment")
	callLine := 1 + strings.Count(prefix, "\n")
	s := debug.Session{
		Dir: dir, Binary: binary, Breakpoints: []debug.Breakpoints{{Path: file, Lines: []int{callLine}}}, Commands: commands,
		Output: func(string) {},
		Paused: func(p debug.Stop) { lines = append(lines, p.Line) },
	}
	if err := s.Run(ctx); err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 || lines[0] != callLine || (lines[1] != 2 && lines[1] != 3) {
		t.Fatalf("did not step into increment: %v", lines)
	}
}

func TestCrossFileDelve(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "two files")
	main, err := project.Create(dir, "package main\nfunc main(){\n n := 40\n n = add(n)\n println(n)\n}\n")
	if err != nil {
		t.Fatal(err)
	}
	helper := filepath.Join(dir, "add.go")
	if err := project.SaveNew(helper, "package main\nfunc add(x int) int {\n y := x + 1\n return y + 1\n}\n"); err != nil {
		t.Fatal(err)
	}
	commands := make(chan debug.Command, 3)
	commands <- debug.StepInto
	commands <- debug.Continue
	commands <- debug.Continue
	close(commands)
	req := runner.Request{Debug: true, Dir: dir, Commands: commands, Breakpoints: []debug.Breakpoints{
		{Path: main, Lines: []int{4}},
		{Path: helper, Lines: []int{4}},
	}}
	var stops []debug.Stop
	if err := req.Run(ctx, func(e runner.Event) {
		if e.Paused != nil {
			stops = append(stops, *e.Paused)
		}
	}); err != nil {
		t.Fatal(err, stops)
	}
	t.Log(stops)
	if len(stops) != 3 || stops[0].Path != main || stops[0].Line != 4 || stops[1].Path != helper || stops[1].Line < 2 || stops[1].Line > 3 || stops[2].Path != helper || stops[2].Line != 4 || !strings.Contains(strings.Join(stops[2].Locals, " "), "y = 41") {
		t.Fatalf("unexpected stops: %+v", stops)
	}
}

func TestDelveInput(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	dir := filepath.Join(t.TempDir(), "input")
	file, err := project.Create(dir, `package main
import ("fmt";"os";"bufio")
func main(){
 s:=bufio.NewScanner(os.Stdin)
 s.Scan()
 name:=s.Text()
 s.Scan()
 second:=s.Text()
 fmt.Println(name,second,s.Scan())
}
`)
	if err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(dir, "app")
	if err := runner.Build(ctx, dir, exe, true); err != nil {
		t.Fatal(err)
	}
	in, out, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = in.Close(); _ = out.Close() }()
	cmds := make(chan debug.Command, 1)
	var output strings.Builder
	var stops []debug.Stop
	s := debug.Session{Dir: dir, Binary: exe, Input: in, Commands: cmds, Output: func(text string) { output.WriteString(text) }, Breakpoints: []debug.Breakpoints{{Path: file, Lines: []int{7}}}}
	s.Running = func() {
		if len(stops) == 0 {
			if _, err := out.WriteString("東京\n"); err != nil {
				t.Error(err)
			}
		}
	}
	s.Paused = func(p debug.Stop) {
		stops = append(stops, p)
		if len(stops) == 1 {
			cmds <- debug.StepOver
			if _, err := out.WriteString("café\n"); err != nil {
				t.Error(err)
			}
			if err := out.Close(); err != nil {
				t.Error(err)
			}
		} else {
			cmds <- debug.Continue
		}
	}
	if err := s.Run(ctx); err != nil {
		t.Fatalf("%v: %s", err, output.String())
	}
	if len(stops) != 2 || stops[1].Line != 8 || !strings.Contains(strings.Join(stops[0].Locals, " "), "東京") || !strings.Contains(output.String(), "東京 café false") {
		t.Fatalf("stops %v, output %q", stops, output.String())
	}
}

func TestCallerLocals(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	for _, terminal := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			dir := filepath.Join(t.TempDir(), "nested")
			exit := ""
			if fail {
				exit = " os.Exit(7)\n"
			}
			file, err := project.Create(dir, "package main;import \"os\"\nfunc inner(n int){\n println(n)\n}\nfunc main(){\n n:=7\n inner(n+35)\n _=os.Args\n"+exit+"}\n")
			if err != nil {
				cancel()
				t.Fatal(err)
			}
			commands := make(chan debug.Command, 1)
			requests := make(chan debug.Inspection, 1)
			req := runner.Request{Dir: dir, Debug: true, Commands: commands, Inspect: requests, Breakpoints: []debug.Breakpoints{{Path: file, Lines: []int{3}}}}
			if terminal {
				req.Terminal = runner.NewTerminal(80, 25)
			}
			inspected := false
			err = req.Run(ctx, func(e runner.Event) {
				if p := e.Paused; p != nil {
					if len(p.Frames) < 2 || !strings.Contains(strings.Join(p.Locals, " "), "n = 42") {
						t.Errorf("callee %+v", p)
						cancel()
						return
					}
					requests <- debug.Inspection{Pause: p.Pause, Revision: 1, Frame: p.Frames[1].ID}
				}
				if p := e.Inspected; p != nil {
					if p.Execution.Line != 3 || p.Line != 7 || !strings.Contains(strings.Join(p.Locals, " "), "n = 7") {
						t.Errorf("caller %+v", p)
					}
					inspected = true
					commands <- debug.Continue
				}
			})
			cancel()
			if fail && err != nil && strings.SplitN(err.Error(), "\n", 2)[0] == "exit status 7" && inspected {
				continue
			}
			if err != nil || !inspected || fail {
				t.Fatal(terminal, err, inspected)
			}
		}
	}
}

func TestStepOut(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil {
		t.Skip("requires dlv")
	}
	for _, terminal := range []bool{false, true} {
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		dir := filepath.Join(t.TempDir(), "steps")
		file, err := project.Create(dir, "package main\nfunc inner(n int)int{\n return n+2\n}\nfunc main(){\n n:=40\n n=inner(n)\n println(n)\n}\n")
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		commands := make(chan debug.Command, 1)
		requests := make(chan debug.Inspection, 1)
		req := runner.Request{Dir: dir, Debug: true, Commands: commands, Inspect: requests, Breakpoints: []debug.Breakpoints{{Path: file, Lines: []int{7}}}}
		if terminal {
			req.Terminal = runner.NewTerminal(80, 25)
		}
		count := 0
		err = req.Run(ctx, func(e runner.Event) {
			if p := e.Paused; p != nil {
				count++
				switch count {
				case 1:
					commands <- debug.StepInto
				case 2:
					if len(p.Frames) < 2 || p.Frames[0].Function != "main.inner" {
						t.Errorf("step in %+v", p)
						cancel()
						return
					}
					requests <- debug.Inspection{Pause: p.Pause, Revision: 1, Frame: p.Frames[1].ID}
				case 3:
					if len(p.Frames) == 0 || p.Frames[0].Function != "main.main" {
						t.Errorf("step out %+v", p)
					}
					commands <- debug.Continue
				default:
					cancel()
				}
			}
			if p := e.Inspected; p != nil {
				if p.Line != 7 {
					t.Errorf("caller %+v", p)
				}
				commands <- debug.StepOut
			}
		})
		cancel()
		if err != nil || count != 3 {
			t.Fatal(terminal, err, count)
		}
	}
}

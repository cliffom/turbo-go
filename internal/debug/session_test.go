package debug_test

import (
	"context"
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
	session := debug.Session{Binary: bin, File: file, Lines: []int{7}, Commands: commands,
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
		File: file, Binary: binary, Lines: []int{callLine}, Commands: commands,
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

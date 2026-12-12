package runner_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestFailedRebuildNeverStarts(t *testing.T) {
	file, err := project.Create(filepath.Join(t.TempDir(), "demo"), "package main\nfunc main(){println(value)}\n")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	req := runner.Request{Dir: filepath.Dir(file)}
	helper := filepath.Join(req.Dir, "value.go")
	for _, value := range []string{"42", "missing"} {
		if err := os.WriteFile(helper, []byte("package main\nconst value = "+value+"\n"), 0644); err != nil {
			t.Fatal(err)
		}
		var started bool
		var output string
		err := req.Run(ctx, func(e runner.Event) {
			started = started || e.Started
			output += e.Output
		})
		if value == "42" {
			if err != nil || !started || output != "42\n" {
				t.Fatalf("first run: started=%t output=%q err=%v", started, output, err)
			}
		} else if err == nil || !strings.Contains(err.Error(), "undefined: missing") || started || output != "" {
			t.Fatalf("failed rebuild: started=%t output=%q err=%v", started, output, err)
		}
	}
}

func TestCancellation(t *testing.T) {
	file, err := project.Create(filepath.Join(t.TempDir(), "demo"), "package main\nfunc main(){for {}}\n")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	started := false
	req := runner.Request{Dir: filepath.Dir(file)}
	err = req.Run(ctx, func(e runner.Event) {
		if e.Started {
			started = true
			cancel()
		}
	})
	if !started || !errors.Is(err, context.Canceled) {
		t.Fatalf("start %t, result %v", started, err)
	}
}

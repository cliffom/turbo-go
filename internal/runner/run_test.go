package runner_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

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

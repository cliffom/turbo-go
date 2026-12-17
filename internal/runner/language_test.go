package runner_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cliffom/turbo-go/internal/runner"
)

func TestLanguageServerShutdown(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	exe := filepath.Join(dir, "server")
	// The server needs EOF to shut down its own workers before losing TMPDIR.
	script := `#!/bin/sh
echo ready
cat >/dev/null
test -d "$TMPDIR" && printf %s "$TMPDIR" >"$0.done"
`
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	err := runner.LanguageServer(ctx, exe, func(in io.ReadCloser, _ io.WriteCloser) error {
		if _, err := io.ReadFull(in, make([]byte, len("ready\n"))); err != nil {
			return err
		}
		cancel()
		return ctx.Err()
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	path, err := os.ReadFile(exe + ".done")
	if err != nil {
		t.Fatalf("server did not finish shutdown: %v", err)
	}
	if _, err := os.Stat(string(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("server temp directory after shutdown: %v", err)
	}
}

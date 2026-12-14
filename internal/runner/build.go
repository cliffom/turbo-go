// Package runner builds and runs a single Go package per job.
package runner

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"syscall"
	"time"
)

// Go runs the configured SDK. Keep diagnostics separate from JSON on stdout.
// Stop the entire process group, including any compilers started by go.
func Go(ctx context.Context, dir string, env []string, args ...string) ([]byte, error) {
	cmd := goCommand(ctx, dir, env, args...)
	var diagnostics bytes.Buffer
	cmd.Stderr = &diagnostics
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("%s%sgo %s: %w", diagnostics.String(), out, args[0], err)
	}
	return out, nil
}

// Build compiles dir and all its sibling source files to a fresh target.
func Build(ctx context.Context, dir, binary string, debug bool, env ...string) error {
	args := []string{"build", "-o", binary}
	if debug {
		args = append(args, "-gcflags=all=-N -l")
	}
	_, err := Go(ctx, dir, env, append(args, ".")...)
	return err
}

func goCommand(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(cmd.Environ(), env...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	return cmd
}

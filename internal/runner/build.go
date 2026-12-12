// Package runner builds and runs a single Go package per job.
package runner

import (
	"context"
	"fmt"
	"os/exec"
)

// Build compiles dir and all its sibling source files to a fresh target.
func Build(ctx context.Context, dir, binary string, debug bool) error {
	args := []string{"build", "-o", binary}
	if debug {
		args = append(args, "-gcflags=all=-N -l")
	}
	cmd := exec.CommandContext(ctx, "go", append(args, ".")...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("%s%w", out, err)
	}
	return nil
}

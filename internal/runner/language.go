package runner

import (
	"context"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"
)

// LanguageServer gives serve exclusive access to a private gopls over stdio.
// Killing the group also interrupts a blocked write and child Go commands.
func LanguageServer(ctx context.Context, exe string, serve func(io.ReadCloser, io.WriteCloser) error) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	// Go may materialize overlays in TMPDIR. Remove them even if gopls
	// exits abnormally, without touching the caller's temporary files.
	temp, err := os.MkdirTemp("", "tgo-gopls-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(temp) }()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(cmd.Environ(), "TMPDIR="+temp)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		_ = in.Close()
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	err = serve(out, in)
	cancel()
	waitErr := cmd.Wait()
	if err != nil {
		return err
	}
	return waitErr
}

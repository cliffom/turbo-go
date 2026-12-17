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
// Close stdin first so gopls can cancel its Go commands in other process groups.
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
	if err := ctx.Err(); err != nil {
		return err
	}
	forceCtx, force := context.WithCancel(context.WithoutCancel(ctx))
	defer force()
	cmd := exec.CommandContext(forceCtx, exe)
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
	// EOF triggers gopls session shutdown. Keep a hard deadline for a
	// wedged server, including one that has stopped reading our writes.
	exited := make(chan struct{})
	stopped := make(chan struct{})
	go func() {
		defer close(stopped)
		<-ctx.Done()
		deadline := time.AfterFunc(time.Second, force)
		_ = in.Close()
		<-exited
		deadline.Stop()
	}()
	err = serve(out, in)
	cancel()
	waitErr := cmd.Wait()
	close(exited)
	<-stopped
	if err != nil {
		return err
	}
	return waitErr
}

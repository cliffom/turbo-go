package runner

import (
	"context"
	"errors"
	"io"
	"math"
	"os"
	"os/exec"
	"sync"
	"syscall"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"

	"github.com/cliffom/turbo-go/internal/debug"
)

const (
	inputLimit = 128 << 10
	readChunk  = 32 << 10
	// Bound the final drain even if another process keeps the slave open.
	drainLimit = 1 << 20
)

// Terminal belongs to one Request. Its methods never wait for the child.
type Terminal struct {
	mu      sync.Mutex
	size    unix.Winsize
	pending []byte
	wake    func()
	closed  bool
}

// NewTerminal reserves the whole host grid for the child.
func NewTerminal(cols, rows int) *Terminal {
	t := &Terminal{}
	t.Resize(cols, rows)
	return t
}

// Resize replaces any pending size, including during a build.
func (t *Terminal) Resize(cols, rows int) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed {
		return
	}
	t.size = unix.Winsize{Col: uint16(max(1, min(cols, math.MaxUint16))), Row: uint16(max(1, min(rows, math.MaxUint16)))}
	if t.wake != nil {
		t.wake()
	}
}

// ErrInputFull means no part of the submission was accepted.
var ErrInputFull = errors.New("terminal input queue full")

// Send queues one complete submission for ordered delivery.
func (t *Terminal) Send(data string) error {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.closed || t.wake == nil {
		return io.ErrClosedPipe
	}
	if len(data) > inputLimit-len(t.pending) {
		return ErrInputFull
	}
	t.pending = append(t.pending, data...)
	t.wake()
	return nil
}

func (t *Terminal) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.closed = true
	t.pending = nil
	t.wake = nil
}

func (r Request) runTerminal(ctx context.Context, exe string, emit func(Event)) error {
	t := r.Terminal
	master, slave, err := pty.Open()
	if err != nil {
		return err
	}
	defer func() { _ = master.Close(); _ = slave.Close() }()
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close(); _ = writer.Close() }()
	fd, signal, notify := int(master.Fd()), int(reader.Fd()), int(writer.Fd())
	for _, f := range []int{fd, signal, notify} {
		if err := unix.SetNonblock(f, true); err != nil {
			return err
		}
	}
	// A full notification pipe already guarantees a wakeup.
	wake := func() {
		for {
			if _, err := unix.Write(notify, []byte{1}); err != unix.EINTR {
				return
			}
		}
	}
	t.mu.Lock()
	if t.closed || t.wake != nil {
		t.mu.Unlock()
		return io.ErrClosedPipe
	}
	t.wake = wake
	size := t.size
	t.mu.Unlock()
	defer t.finish()
	if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	// One pump orders program bytes with debugger events. Keep the slave
	// open through the final drain so a quiet child never causes a hangup loop.
	events := make(chan Event, 1)
	send := func(e Event) {
		select {
		case events <- e:
			wake()
		case <-ctx.Done():
		}
	}
	result := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		result <- r.launchTerminal(ctx, exe, slave, send)
		wake()
	}()
	defer func() { cancel(); <-done }()
	return t.pump(fd, signal, size, events, result, emit)
}

// pump serializes all callbacks. At a stop or exit it reads pending bytes
// before publishing the transition, without waiting for the slave to close.
func (t *Terminal) pump(fd, signal int, size unix.Winsize, events <-chan Event, result <-chan error, emit func(Event)) error {
	buf := make([]byte, readChunk)
	drain := func(limit int) error {
		for limit > 0 {
			n, err := unix.Read(fd, buf)
			if n > 0 {
				emit(Event{Data: string(buf[:n])})
				limit -= n
			}
			if err == unix.EINTR {
				continue
			}
			if err == unix.EAGAIN || err == unix.EIO || n == 0 && err == nil {
				return nil
			}
			if err != nil {
				return err
			}
		}
		return nil
	}
	for {
		var exit error
		var ended bool
		select {
		case exit = <-result:
			ended = true
		default:
		}
		for count := len(events); count > 0; count-- {
			e := <-events
			if e.Paused != nil {
				if err := drain(drainLimit); err != nil {
					return err
				}
			}
			emit(e)
		}
		if ended {
			return errors.Join(exit, drain(drainLimit))
		}
		t.mu.Lock()
		next := t.size
		mask := int16(unix.POLLIN)
		if len(t.pending) > 0 {
			mask |= unix.POLLOUT
		}
		t.mu.Unlock()
		if next != size {
			size = next
			if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size); err != nil {
				return err
			}
		}
		polls := []unix.PollFd{{Fd: int32(signal), Events: unix.POLLIN}, {Fd: int32(fd), Events: mask}}
		if _, err := unix.Poll(polls, -1); err == unix.EINTR {
			continue
		} else if err != nil {
			return err
		}
		if polls[0].Revents != 0 {
			_, _ = unix.Read(signal, buf)
		}
		if polls[1].Revents&unix.POLLIN != 0 {
			if err := drain(readChunk); err != nil {
				return err
			}
		}
		if polls[1].Revents&unix.POLLOUT != 0 {
			t.mu.Lock()
			if t.size != size {
				size = t.size
				if err := unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &size); err != nil {
					t.mu.Unlock()
					return err
				}
			}
			if len(result) > 0 {
				t.mu.Unlock()
				continue
			}
			n, err := unix.Write(fd, t.pending)
			if n > 0 {
				t.pending = t.pending[n:]
			}
			t.mu.Unlock()
			if err != nil && err != unix.EAGAIN && err != unix.EINTR {
				return err
			}
		}
	}
}

func (r Request) launchTerminal(ctx context.Context, exe string, slave *os.File, send func(Event)) error {
	env := append(append([]string{}, r.Env...), "TERM=xterm-256color", "COLORTERM=truecolor")
	started := func() { send(Event{Started: true}) }
	if r.Debug {
		session := debug.Session{Binary: exe, Dir: r.Dir, Args: r.Args, Terminal: slave, ReapSession: reapSession, Env: env, Breakpoints: r.Breakpoints, Commands: r.Commands, Running: started,
			Paused: func(stop debug.Stop) { send(Event{Paused: &stop}) }, Output: func(s string) { send(Event{Output: s}) }}
		return session.Run(ctx)
	}
	cmd := exec.CommandContext(ctx, exe, r.Args...)
	cmd.Dir = r.Dir
	cmd.Env = append(cmd.Environ(), env...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = slave, slave, slave
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true, Setctty: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	if err := cmd.Start(); err != nil {
		return err
	}
	started()
	err := cmd.Wait()
	err = errors.Join(err, reapSession(cmd.Process.Pid))
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

// A controlling session can outlive its leader. Delve's debugserver and
// programs using job control can each create their own process group.
// Verify live membership before signaling a group from the process snapshot.
func reapSession(leader int) error {
	_ = syscall.Kill(-leader, syscall.SIGKILL)
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Geteuid())
	if err != nil {
		return err
	}
	for _, proc := range procs {
		pid, group := int(proc.Proc.P_pid), int(proc.Eproc.Pgid)
		if group <= 1 || group == leader {
			continue
		}
		if sid, err := unix.Getsid(pid); err == nil && sid == leader {
			if current, err := unix.Getpgid(pid); err == nil && current == group {
				if e := unix.Kill(-group, unix.SIGKILL); e != nil && e != unix.ESRCH {
					return e
				}
			}
		}
	}
	return nil
}

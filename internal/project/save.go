package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// lockExclusive holds an advisory lock until the caller closes f.
func lockExclusive(ctx context.Context, f *os.File) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func checkSource(path, expected string, writing bool) (os.FileInfo, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is no longer a regular file", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if string(old) != expected {
		return nil, fmt.Errorf("file changed on disk: %s", path)
	}
	if writing {
		if err := checkReplacement(path, st); err != nil {
			return nil, err
		}
	}
	return st, nil
}

// Rename needs only directory write permission. Check the source itself,
// including under the directory lock, before replacing its inode.
func checkReplacement(path string, info os.FileInfo) error {
	st := info.Sys().(*syscall.Stat_t)
	switch {
	case info.Mode().Perm()&0200 == 0:
		return errors.New("read-only file")
	case int(st.Uid) != os.Geteuid():
		return errors.New("cannot preserve file owner")
	case st.Nlink != 1:
		return errors.New("cannot replace a hard-linked file")
	case info.Mode() != info.Mode().Perm():
		return errors.New("cannot preserve special permission bits")
	}
	return checkMetadata(path, st)
}

// ErrMixedEndings asks the caller to obtain an explicit conversion choice.
var ErrMixedEndings = errors.New("mixed line endings, use Ctrl+S to choose LF or CRLF")

// Save checks the exact disk revision before committing a user-selected format.
// Interactive saves run on the event loop, so keep lock waits short.
func Save(path, src string, saved Revision, endings LineEnding) error {
	return saveSource(context.Background(), path, src, saved, endings, 100*time.Millisecond)
}

func saveSource(ctx context.Context, path, src string, saved Revision, endings LineEnding, wait time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	expected := saved.diskText()
	st, err := checkSource(path, expected, src != saved.Text)
	if err != nil || src == saved.Text {
		return err
	}
	if endings == Mixed {
		return ErrMixedEndings
	}
	src = (Revision{Text: src, Endings: endings}).diskText()
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tgo-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	staged, err := tmp.Stat()
	if err == nil && staged.Sys().(*syscall.Stat_t).Gid != st.Sys().(*syscall.Stat_t).Gid {
		err = errors.New("cannot preserve file group")
	}
	if err == nil {
		err = checkMetadata(tmp.Name(), staged.Sys().(*syscall.Stat_t))
	}
	if err == nil {
		_, err = tmp.WriteString(src)
	}
	if err == nil {
		err = tmp.Chmod(st.Mode().Perm())
	}
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}

	// The directory survives rename and is shared by all spellings of
	// the same directory. Serialize only the final check and replacement.
	lock, err := os.Open(dir)
	if runtime.GOOS == "darwin" && errors.Is(err, os.ErrPermission) {
		// Darwin's O_SEARCH (sys/fcntl.h) can lock the same directory
		// with search permission alone. syscall omits O_EXEC.
		const oSearch = 0x40000000 | syscall.O_DIRECTORY
		lock, err = os.OpenFile(dir, oSearch, 0)
	}
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	waitCtx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	if err := lockExclusive(waitCtx, lock); err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			return fmt.Errorf("folder busy, retry saving %s: %w", path, err)
		}
		return err
	}
	current, err := checkSource(path, expected, true)
	if err != nil {
		return err
	}
	if !os.SameFile(st, current) || st.Mode() != current.Mode() || st.Sys().(*syscall.Stat_t).Gid != current.Sys().(*syscall.Stat_t).Gid {
		return fmt.Errorf("file changed on disk: %s", path)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

package project

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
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

func checkSource(path, saved string) (os.FileInfo, []byte, error) {
	st, err := os.Lstat(path)
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%s is no longer a regular file", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if strings.ReplaceAll(string(old), "\r\n", "\n") != saved {
		return nil, nil, fmt.Errorf("file changed on disk: %s", path)
	}
	return st, old, nil
}

// Save replaces a source file only if it still matches the editor's saved text.
// Interactive saves run on the event loop, so keep lock waits short.
func Save(path, src, saved string) error {
	return saveSource(context.Background(), path, src, saved, 100*time.Millisecond)
}

func saveSource(ctx context.Context, path, src, saved string, wait time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	st, old, err := checkSource(path, saved)
	if err != nil || src == saved {
		return err
	}
	if bytes.Contains(old, []byte("\r\n")) {
		src = strings.ReplaceAll(src, "\n", "\r\n")
	}
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tgo-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.WriteString(src); err == nil {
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
	current, data, err := checkSource(path, saved)
	if err != nil {
		return err
	}
	if !os.SameFile(st, current) || st.Mode() != current.Mode() || !bytes.Equal(old, data) {
		return fmt.Errorf("file changed on disk: %s", path)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

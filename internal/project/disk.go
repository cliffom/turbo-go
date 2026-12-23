package project

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"os"
	"syscall"
)

// DiskChange is a comparable notice, not permission to overwrite a file.
// Its zero value means the file still matches the saved revision.
type DiskChange struct {
	Missing bool
	digest  [sha256.Size]byte
}

// CheckDisk compares exact bytes, including mixed line endings. Stream the
// replacement so an unexpectedly large file never becomes a second buffer.
func CheckDisk(ctx context.Context, path string, saved Revision) (DiskChange, error) {
	if err := ctx.Err(); err != nil {
		return DiskChange{}, err
	}
	// Refuse substituted links as Reload does. A replacement FIFO must not
	// strand the worker waiting for a writer during shutdown.
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if errors.Is(err, os.ErrNotExist) {
		return DiskChange{Missing: true}, nil
	}
	if err != nil {
		return DiskChange{}, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return DiskChange{}, err
	}
	if !info.Mode().IsRegular() {
		return DiskChange{}, errors.New("expected a regular file")
	}
	expected := saved.diskText()
	same := info.Size() == int64(len(expected))
	hash := sha256.New()
	const blockSize = 32 << 10
	buf := make([]byte, min(info.Size(), blockSize))
	for remaining := info.Size(); remaining > 0; {
		if err := ctx.Err(); err != nil {
			return DiskChange{}, err
		}
		n, err := io.ReadFull(f, buf[:min(remaining, blockSize)])
		if err != nil {
			return DiskChange{}, err
		}
		if same {
			same = string(buf[:n]) == expected[:n]
			expected = expected[n:]
		}
		hash.Write(buf[:n])
		remaining -= int64(n)
	}
	if same {
		return DiskChange{}, nil
	}
	var change DiskChange
	hash.Sum(change.digest[:0])
	return change, nil
}

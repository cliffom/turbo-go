package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

func TestCheckDisk(t *testing.T) {
	path := filepath.Join(t.TempDir(), "source")
	raw := strings.Repeat("abc\r\n", 20000)
	saved := revision(raw)
	check := func(text string) DiskChange {
		t.Helper()
		if err := os.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		change, err := CheckDisk(t.Context(), path, saved)
		if err != nil {
			t.Fatal(err)
		}
		return change
	}
	if check(raw) != (DiskChange{}) {
		t.Fatal("unchanged CRLF")
	}
	tail := check(raw[:len(raw)-1] + "x")
	if tail == (DiskChange{}) || tail == check("") || check("") == (DiskChange{}) {
		t.Fatal("lost replacement or truncation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CheckDisk(ctx, path, saved); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(path, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckDisk(t.Context(), path, saved); err == nil {
		t.Fatal("accepted replacement FIFO")
	}
}

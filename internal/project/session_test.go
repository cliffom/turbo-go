package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func sessionFixture(t *testing.T) (string, SessionFile) {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	root := t.TempDir()
	run := func(context.Context, string, []string, ...string) ([]byte, error) { return []byte("{}"), nil }
	scope, err := ResolveWorkspace(t.Context(), root, run)
	if err != nil {
		t.Fatal(err)
	}
	file, _, err := scope.LoadSession(t.Context(), false)
	if err != nil {
		t.Fatal(err)
	}
	return root, file
}

func TestSessionAtomicSave(t *testing.T) {
	root, file := sessionFixture(t)
	ctx := t.Context()
	first := Session{Maximized: true}
	if err := file.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(file.path)
	if err != nil || before.Mode().Perm()&0077 != 0 {
		t.Fatal(before, err)
	}
	dir := filepath.Dir(file.path)
	if st, err := os.Stat(dir); err != nil || st.Mode().Perm()&0077 != 0 {
		t.Fatal(st, err)
	}
	if paths, err := os.ReadDir(root); err != nil || len(paths) != 0 {
		t.Fatal("modified project", paths, err)
	}
	if err := file.Save(ctx, Session{}); err == nil {
		t.Fatal("stale writer replaced session")
	}
	load := func(clean bool) (SessionFile, Session, error) {
		return (WorkspaceScope{base: Target{Root: root}}).LoadSession(ctx, clean)
	}
	current, s, err := load(false)
	if err != nil || !s.Maximized {
		t.Fatal(s, err)
	}
	if err := current.Save(ctx, Session{Windows: []Window{{Path: strings.Repeat("a", maxMetadata)}}}); err == nil {
		t.Fatal("wrote unreadable oversized file")
	}
	if err := os.WriteFile(filepath.Join(dir, ".state-partial"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, s, err := load(false); err != nil || !s.Maximized {
		t.Fatal(s, err)
	}
	if err := current.Save(ctx, Session{Tiled: true}); err != nil {
		t.Fatal(err)
	}
	after, err := os.Stat(file.path)
	if err != nil || os.SameFile(before, after) {
		t.Fatal("expected atomic replacement", err)
	}
	if _, s, err := load(false); err != nil || !s.Tiled {
		t.Fatal(s, err)
	}
	if err := os.WriteFile(file.path, []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	clean, s, err := load(true)
	if err != nil || s.Version != 0 {
		t.Fatal(s, err)
	}
	if err := clean.Save(ctx, first); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file.path, []byte(`{"Version":42}`), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := load(true); err == nil {
		t.Fatal("downgraded newer session")
	}
}

func TestSessionLockCancellation(t *testing.T) {
	_, file := sessionFixture(t)
	if err := file.Save(t.Context(), Session{}); err != nil {
		t.Fatal(err)
	}
	lock, err := os.OpenFile(file.path+".lock", os.O_RDWR, 0600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if err := file.Save(ctx, Session{}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
}

func TestSessionUnavailable(t *testing.T) {
	_, file := sessionFixture(t)
	dir := filepath.Dir(file.path)
	if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := file.Save(t.Context(), Session{}); err == nil {
		t.Fatal("storage unavailable")
	}
}

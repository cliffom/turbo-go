package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func lockSourceDir(t *testing.T, dir string) *os.File {
	t.Helper()
	f, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestConcurrentSourceSave(t *testing.T) {
	const base = "package main\n"
	if path := os.Getenv("TGO_TEST_SAVE_PATH"); path != "" {
		err := saveSource(t.Context(), path, base+os.Getenv("TGO_TEST_EDIT"), base, 5*time.Second)
		switch {
		case err == nil:
			fmt.Println("saved")
		case strings.Contains(err.Error(), "changed on disk"):
			fmt.Println("conflict")
		default:
			t.Fatal(err)
		}
		return
	}

	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte(base), 0644); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(dir, alias); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(alias, "MAIN.GO")
	if _, err := os.Stat(other); os.IsNotExist(err) {
		// On a case-sensitive volume a distinct sibling must be untouched.
		if err := os.WriteFile(other, []byte("sibling"), 0644); err != nil {
			t.Fatal(err)
		}
		sibling := other
		defer func() {
			if data, err := os.ReadFile(sibling); err != nil || string(data) != "sibling" {
				t.Errorf("changed sibling: %q, %v", data, err)
			}
		}()
		other = filepath.Join(alias, "main.go")
	}

	// Hold both processes between staging and replacement. Both have
	// validated the same base before either can enter the commit section.
	gate := lockSourceDir(t, dir)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	type result struct {
		edit, output string
		err          error
	}
	results := make(chan result, 2)
	for i, name := range []string{path, other} {
		edit := fmt.Sprintf("// writer %d\n", i)
		cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestConcurrentSourceSave$")
		cmd.Env = append(os.Environ(), "TGO_TEST_SAVE_PATH="+name, "TGO_TEST_EDIT="+edit)
		go func() {
			out, err := cmd.CombinedOutput()
			results <- result{edit, string(out), err}
		}()
	}
	for {
		files, err := filepath.Glob(filepath.Join(dir, ".tgo-*"))
		if err != nil {
			t.Fatal(err)
		}
		if len(files) == 2 {
			break
		}
		select {
		case r := <-results:
			t.Fatalf("writer finished before both edits were staged: %v %s", r.err, r.output)
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		case <-time.After(time.Millisecond):
		}
	}
	if err := gate.Close(); err != nil {
		t.Fatal(err)
	}
	var winner string
	for range 2 {
		r := <-results
		if r.err != nil {
			t.Fatalf("%v: %s", r.err, r.output)
		}
		switch {
		case strings.HasPrefix(r.output, "saved\n") && winner == "":
			winner = r.edit
		case strings.HasPrefix(r.output, "conflict\n"):
		default:
			t.Fatalf("unexpected result for %q: %s", r.edit, r.output)
		}
	}
	data, err := os.ReadFile(path)
	if winner == "" || err != nil || string(data) != base+winner {
		t.Fatalf("winner %q, disk %q, error %v", winner, data, err)
	}
}

func TestSourceSaveLockTimeout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte("base"), 0644); err != nil {
		t.Fatal(err)
	}
	gate := lockSourceDir(t, dir)
	if err := Save(path, "draft", "base"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected bounded lock wait, got %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("staging file left behind", files, err)
	}
	if err := gate.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, "retry", "base"); err != nil {
		t.Fatal(err)
	}
	if err := SaveNew(path, "overwrite"); !errors.Is(err, os.ErrExist) {
		t.Fatal("expected exclusive creation", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "retry" {
		t.Fatal(string(data), err)
	}
}

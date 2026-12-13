package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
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
		err := saveSource(t.Context(), path, base+os.Getenv("TGO_TEST_EDIT"), revision(base), LF, 5*time.Second)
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

	// A literal bracket in the parent must not affect staging detection.
	dir := filepath.Join(t.TempDir(), "src[")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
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
		files, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		staged := 0
		for _, file := range files {
			if strings.HasPrefix(file.Name(), ".tgo-") {
				staged++
			}
		}
		if staged == 2 {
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

func TestSourceSaveWithoutDirectoryRead(t *testing.T) {
	if runtime.GOOS != "darwin" || os.Geteuid() == 0 {
		t.Skip("requires an unprivileged macOS user")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte("base"), 0644); err != nil {
		t.Fatal(err)
	}
	gate := lockSourceDir(t, dir)
	if err := os.Chmod(dir, 0300); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.ReadDir(dir); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("expected directory listing to be denied, got %v", err)
	}
	if err := Save(path, "blocked", revision("base"), LF); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("expected save to wait for the directory lock, got %v", err)
	}
	if err := gate.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, "retry", revision("base"), LF); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "retry" {
		t.Fatal(string(data), err)
	}
}

func TestSourceSaveLockTimeout(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "main.go")
	if err := os.WriteFile(path, []byte("base"), 0644); err != nil {
		t.Fatal(err)
	}
	gate := lockSourceDir(t, dir)
	if err := Save(path, "draft", revision("base"), LF); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected bounded lock wait, got %v", err)
	}
	if files, err := os.ReadDir(dir); err != nil || len(files) != 1 {
		t.Fatal("staging file left behind", files, err)
	}
	if err := gate.Close(); err != nil {
		t.Fatal(err)
	}
	if err := Save(path, "retry", revision("base"), LF); err != nil {
		t.Fatal(err)
	}
	if err := SaveNew(path, "overwrite"); !errors.Is(err, os.ErrExist) {
		t.Fatal("expected exclusive creation", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "retry" {
		t.Fatal(string(data), err)
	}
}

func TestSourceRoundTrip(t *testing.T) {
	for _, raw := range []string{"a\nb\n", "a\nb", "a\r\nb\r\n", "a\r\nb", "one line"} {
		t.Run(fmt.Sprintf("%q", raw), func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "src")
			if err := os.WriteFile(path, []byte(raw), 0644); err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(dir, "link")
			if err := os.Symlink(path, link); err != nil {
				t.Fatal(err)
			}
			src, err := LocateSource(t.Context(), link, nil)
			if err != nil || src.Text != strings.ReplaceAll(raw, "\r\n", "\n") {
				t.Fatal(src, err)
			}
			// Respect a new, still writable mode set after opening.
			if err := os.Chmod(path, 0750); err != nil {
				t.Fatal(err)
			}
			if err := Save(src.Path, "世界"+src.Text, src.Saved, src.Saved.Endings); err != nil {
				t.Fatal(err)
			}
			if got, err := os.Readlink(link); err != nil || got != path {
				t.Fatal("link replaced", got, err)
			}
			if data, err := os.ReadFile(link); err != nil || string(data) != "世界"+raw {
				t.Fatalf("on disk %q, %v", data, err)
			}
			if st, err := os.Stat(path); err != nil || st.Mode() != 0750 {
				t.Fatal("permissions changed", st, err)
			}
			if err := Save(link, "replace link", revision("世界"+raw), LF); err == nil {
				t.Fatal("accepted a substituted symlink")
			}
		})
	}
}

func TestStageFailure(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("requires directory permissions")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "source")
	if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	if err := Save(path, "new", revision("old"), LF); !errors.Is(err, os.ErrPermission) {
		t.Fatal("expected staging failure", err)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
		t.Fatal(string(data), err)
	}
}

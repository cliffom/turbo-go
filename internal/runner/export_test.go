package runner_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
	"github.com/cliffom/turbo-go/internal/runner"
)

func TestBuildAs(t *testing.T) {
	main, err := project.New(filepath.Join(t.TempDir(), "demo"))
	if err != nil {
		t.Fatal(err)
	}
	target := project.NewProgramTarget(main)
	out := t.TempDir()
	path := filepath.Join(out, "example β")
	var saved []byte
	var mode os.FileMode
	for _, value := range []string{"1", "missing", "2"} {
		if err := os.WriteFile(main, []byte("package main\nfunc main(){println("+value+")}\n"), 0644); err != nil {
			t.Fatal(err)
		}
		dest, err := project.BuildDestination(target, path, nil)
		if err != nil || dest.Exists() != (saved != nil) {
			t.Fatal(dest, err)
		}
		prep, err := target.Prepare(t.Context(), nil, runner.Go)
		if err != nil {
			t.Fatal(err)
		}
		exportErr := dest.Export(t.Context(), target, prep, runner.Export)
		files, err := os.ReadDir(out)
		if err != nil || len(files) != 1 {
			t.Fatal(files, err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if value == "missing" {
			if exportErr == nil || !strings.Contains(exportErr.Error(), "undefined: missing") || !bytes.Equal(saved, b) || mode != info.Mode() {
				t.Fatalf("failed rebuild did not protect prior executable: %v", exportErr)
			}
			continue
		}
		if exportErr != nil {
			t.Fatal(exportErr)
		}
		got, err := exec.CommandContext(t.Context(), path).CombinedOutput()
		if err != nil || string(got) != value+"\n" {
			t.Fatalf("launched exported command: %q %v", got, err)
		}
		saved, mode = b, info.Mode()
	}
}

func TestExportCleanup(t *testing.T) {
	dir := t.TempDir()
	main, err := project.New(filepath.Join(dir, "demo"))
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	root, err := os.OpenRoot(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	for _, stopped := range []bool{true, false} {
		ctx, cancel := context.WithCancel(t.Context())
		if stopped {
			cancel()
		}
		err := runner.Export(ctx, filepath.Dir(main), []string{"GOWORK=off"}, root, func(staged string) error {
			if stopped {
				t.Fatal("publication after Stop")
			}
			if _, err := root.Stat(staged); err != nil {
				t.Fatal(err)
			}
			return os.ErrPermission
		})
		cancel()
		if stopped && !errors.Is(err, context.Canceled) || !stopped && !errors.Is(err, os.ErrPermission) {
			t.Fatal(err)
		}
		if files, err := os.ReadDir(out); err != nil || len(files) != 0 {
			t.Fatal(files, err)
		}
	}
}

func TestExportKeepsPreviousExecutable(t *testing.T) {
	main, err := project.New(filepath.Join(t.TempDir(), "demo"))
	if err != nil {
		t.Fatal(err)
	}
	target := project.NewProgramTarget(main)
	prep, err := target.Prepare(t.Context(), nil, runner.Go)
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []string{"stop", "unwritable"} {
		t.Run(test, func(t *testing.T) {
			folder := t.TempDir()
			path := filepath.Join(folder, "app")
			if err := os.WriteFile(path, []byte("previous"), 0700); err != nil {
				t.Fatal(err)
			}
			dest, err := project.BuildDestination(target, path, nil)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			build := runner.Export
			want := os.ErrPermission
			if test == "unwritable" {
				if os.Geteuid() == 0 {
					t.Skip("requires unprivileged user")
				}
				if err := os.Chmod(folder, 0500); err != nil {
					t.Fatal(err)
				}
				defer func() { _ = os.Chmod(folder, 0700) }()
			} else {
				want = context.Canceled
				// Deliver Stop after the compiler produced its complete result.
				build = func(ctx context.Context, dir string, env []string, folder *os.Root, publish func(string) error) error {
					return runner.Export(ctx, dir, env, folder, func(staged string) error {
						cancel()
						return publish(staged)
					})
				}
			}
			if err := dest.Export(ctx, target, prep, build); !errors.Is(err, want) {
				t.Fatalf("got %v, want %v", err, want)
			}
			files, err := os.ReadDir(folder)
			if err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
			if b, err := os.ReadFile(path); err != nil || string(b) != "previous" {
				t.Fatal(string(b), err)
			}
			if st, err := os.Stat(path); err != nil || st.Mode() != 0700 {
				t.Fatal(st, err)
			}
		})
	}
}

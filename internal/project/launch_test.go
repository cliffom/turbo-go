package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLaunchPatterns(t *testing.T) {
	for _, tc := range []struct {
		name, file, source, flags, want string
	}{
		{"library", "lib/lib.go", "package lib\n", "", "."},
		{"test", "lib/extra_test.go", "package main\n", "", "."},
		{"nested module", "child/cmd/program.go", "package main\n", "", "."},
		{"command", "lib/program.go", "/* header */ package main\n", "", "./..."},
		{"vendor package", "vendor/program.go", "package main\n", "", "./..."},
		{"truncated name", "lib/program.go", strings.Repeat(" ", launchHeaderBytes-len("package ma")) + "package main\n", "", "./..."},
		{"incomplete", "lib/program.go", "package", "", "./..."},
		{"overlay", "lib/program.go", "package lib\n", "-overlay=changes.json", "./..."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			file := filepath.Join(root, tc.file)
			if err := os.MkdirAll(filepath.Dir(file), 0755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, []byte(tc.source), 0644); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(tc.file, "child/") {
				if err := os.WriteFile(filepath.Join(root, "child/go.mod"), []byte("module child\n"), 0644); err != nil {
					t.Fatal(err)
				}
			}
			var pattern string
			run := func(_ context.Context, _ string, _ []string, args ...string) ([]byte, error) {
				if args[0] == "env" {
					return []byte(`{"GOMOD":"` + filepath.Join(root, "go.mod") + `","GOFLAGS":"` + tc.flags + `"}`), nil
				}
				pattern = args[len(args)-1]
				return nil, nil
			}
			scope, err := ResolveWorkspace(t.Context(), root, run)
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := scope.LaunchCommands(t.Context(), root, run); !errors.Is(err, ErrNoCommand) {
				t.Fatal(err)
			}
			if pattern != tc.want {
				t.Fatalf("got final pattern %q, want %q", pattern, tc.want)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, _, err := scope.LaunchCommands(ctx, root, run); !errors.Is(err, context.Canceled) {
				t.Fatalf("cancelled scan returned %v", err)
			}
		})
	}
}

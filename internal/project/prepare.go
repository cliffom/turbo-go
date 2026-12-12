package project

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Source is an immutable snapshot of an open document.
type Source struct {
	Path, Text, Saved string
}

// BuildSource excludes drafts that go build ignores by name.
func BuildSource(path string) bool {
	name := filepath.Base(path)
	return strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") &&
		!strings.HasPrefix(name, ".") && !strings.HasPrefix(name, "_")
}

// Prepare checks the selected package and saves open sources in its dependency
// graph. Report each successful write even if a later save fails or is canceled.
func (t Target) Prepare(ctx context.Context, sources []Source, run GoCommand) (saved []string, conflict string, err error) {
	dirs, listErr := t.dependencies(ctx, sources, run)
	// Check conflicts before writing any document. A broken overlay can
	// prevent Go from reporting a package, but its open sources still need
	// checking against disk before we diagnose the build.
	for _, src := range sources {
		dir := filepath.Dir(src.Path)
		if dir != t.Dir && !dirs[dir] {
			continue
		}
		if err := ctx.Err(); err != nil {
			return nil, "", err
		}
		if err := Save(src.Path, src.Saved, src.Saved); err != nil {
			return nil, src.Path, err
		}
	}
	if listErr != nil {
		return nil, "", listErr
	}
	for _, src := range sources {
		if !dirs[filepath.Dir(src.Path)] || src.Text == src.Saved {
			continue
		}
		if err := ctx.Err(); err != nil {
			return saved, "", err
		}
		if err := Save(src.Path, src.Text, src.Saved); err != nil {
			return saved, src.Path, err
		}
		saved = append(saved, src.Path)
	}
	return saved, "", ctx.Err()
}

func (t Target) dependencies(ctx context.Context, sources []Source, run GoCommand) (map[string]bool, error) {
	args := []string{"list", "-deps", "-e", "-json=Dir,Name,Module,DepOnly,Error"}
	if slices.ContainsFunc(sources, func(s Source) bool { return s.Text != s.Saved }) {
		temp, err := os.MkdirTemp("", "tgo-overlay-")
		if err != nil {
			return nil, err
		}
		defer func() { _ = os.RemoveAll(temp) }()
		overlay, err := writeOverlay(ctx, temp, sources)
		if err != nil {
			return nil, fmt.Errorf("preparing unsaved sources: %w", err)
		}
		args = append(args, "-overlay", overlay)
	}
	data, err := run(ctx, t.Dir, t.Env(), append(args, ".")...)
	if err != nil {
		return nil, fmt.Errorf("checking target %s: %w", t.Label(), err)
	}
	pkgs, err := decodeList[goPackage](ctx, data)
	if err != nil {
		return nil, err
	}
	dirs := make(map[string]bool)
	var main bool
	for _, p := range pkgs {
		if p.Dir != "" {
			dirs[p.Dir] = true
		}
		if p.DepOnly {
			continue
		}
		if p.Name != "main" || !SamePath(p.Dir, t.Dir) ||
			(t.Mod != "" && (p.Module == nil || !SamePath(p.Module.GoMod, t.Mod))) {
			reason := "expected a main package in the selected module"
			if p.Error != nil {
				reason = p.Error.Err
			}
			return nil, fmt.Errorf("invalid target %s: %s", t.Label(), reason)
		}
		main = true
	}
	if !main {
		return nil, fmt.Errorf("missing target %s", t.Label())
	}
	return dirs, nil
}

// Let Go see new imports before deciding which edits belong to the build.
func writeOverlay(ctx context.Context, temp string, sources []Source) (string, error) {
	replace := make(map[string]string)
	for i, src := range sources {
		if src.Text == src.Saved {
			continue
		}
		if err := ctx.Err(); err != nil {
			return "", err
		}
		file := filepath.Join(temp, strconv.Itoa(i)+".go")
		if err := os.WriteFile(file, []byte(src.Text), 0600); err != nil {
			return "", err
		}
		replace[src.Path] = file
	}
	data, err := json.Marshal(map[string]any{"Replace": replace})
	if err != nil {
		return "", err
	}
	file := filepath.Join(temp, "overlay.json")
	return file, os.WriteFile(file, data, 0600)
}

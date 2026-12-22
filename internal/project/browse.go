package project

import (
	"cmp"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Item is a path relative to a listing root, or absolute in recent history.
type Item struct {
	Path string
	Dir  bool
}

// ModuleRoot finds the closest enclosing Go module, if any.
func ModuleRoot(dir string) string {
	for {
		if info, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil && info.Mode().IsRegular() {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}

// List returns one folder or recursively indexes searchable project files.
// A failed root is an error. Unreadable subdirectories are counted and skipped.
func List(ctx context.Context, root string, recursive bool) ([]Item, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	info, err := os.Stat(root)
	if err != nil {
		return nil, 0, err
	}
	if !info.IsDir() {
		return nil, 0, errors.New("not a directory")
	}
	var items []Item
	skipped := 0
	dirs := []scanDir{{}}
	for len(dirs) > 0 {
		dir := dirs[len(dirs)-1]
		dirs[len(dirs)-1] = scanDir{}
		dirs = dirs[:len(dirs)-1]
		diskPath := filepath.Join(root, dir.path)
		var scope *scanDir
		if recursive {
			scope = &dir
		}
		err := readEntries(ctx, diskPath, scope, func(e os.DirEntry) {
			name := e.Name()
			// Both parts come from ReadDir and are already clean.
			path := name
			if dir.path != "" {
				path = dir.path + string(filepath.Separator) + name
			}
			if !recursive {
				folder := e.IsDir()
				if e.Type()&os.ModeSymlink != 0 {
					info, err := os.Stat(filepath.Join(root, path))
					folder = err == nil && info.IsDir()
				}
				items = append(items, Item{Path: path, Dir: folder})
				return
			}
			if dir.excludes(ctx, name, path, e.IsDir()) || e.Type()&os.ModeSymlink != 0 {
				return
			}
			if e.IsDir() {
				dirs = append(dirs, scanDir{path, dir.rules})
			} else if e.Type().IsRegular() {
				items = append(items, Item{Path: path})
			}
		})
		if err != nil {
			if dir.path == "" || ctx.Err() != nil {
				return nil, 0, err
			}
			skipped++
		}
	}
	if !recursive {
		slices.SortFunc(items, func(a, b Item) int {
			if a.Dir != b.Dir {
				if a.Dir {
					return -1
				}
				return 1
			}
			return cmp.Compare(a.Path, b.Path)
		})
	}
	return items, skipped, ctx.Err()
}

func readDir(ctx context.Context, path string, visit func(os.DirEntry)) error {
	return readEntries(ctx, path, nil, visit)
}

// Read in batches so even a single huge directory can be interrupted.
func readEntries(ctx context.Context, path string, scope *scanDir, visit func(os.DirEntry)) error {
	const batchSize = 128
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		entries, err := f.ReadDir(batchSize)
		if scope != nil {
			// For a small folder, confirm EOF and avoid opening a missing
			// ignore file. A larger listing may contain rules in any batch.
			if err == nil && len(entries) < batchSize {
				var extra []os.DirEntry
				extra, err = f.ReadDir(1)
				entries = append(entries, extra...)
			}
			if !errors.Is(err, io.EOF) || slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.EqualFold(e.Name(), ignoreFile) }) {
				scope.load(ctx, path)
			}
			scope = nil
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return err
			}
			visit(e)
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

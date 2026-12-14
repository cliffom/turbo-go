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
	Logical string `json:",omitempty"` // Optional source alias in recent history.
	Path    string
	Dir     bool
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
	dirs := []string{""}
	for len(dirs) > 0 {
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		err := readDir(ctx, filepath.Join(root, dir), func(e os.DirEntry) {
			name := e.Name()
			path := filepath.Join(dir, name)
			if !recursive {
				folder := e.IsDir()
				if e.Type()&os.ModeSymlink != 0 {
					info, err := os.Stat(filepath.Join(root, path))
					folder = err == nil && info.IsDir()
				}
				items = append(items, Item{Path: path, Dir: folder})
				return
			}
			if strings.HasPrefix(name, ".") || e.Type()&os.ModeSymlink != 0 {
				return
			}
			if e.IsDir() {
				if name != "vendor" && name != "node_modules" {
					dirs = append(dirs, path)
				}
			} else if e.Type().IsRegular() {
				items = append(items, Item{Path: path})
			}
		})
		if err != nil {
			if dir == "" || ctx.Err() != nil {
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

// Read in batches so even a single huge directory can be interrupted.
func readDir(ctx context.Context, path string, visit func(os.DirEntry)) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	for {
		entries, err := f.ReadDir(128)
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

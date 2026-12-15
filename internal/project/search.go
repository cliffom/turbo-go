package project

import (
	"context"
	"os"
	"path/filepath"
	"strings"
)

const (
	maxSearchFiles   = 10000
	maxSearchEntries = 50000
	maxSearchSize    = 2 << 20
)

// SearchArea describes the display root and physical directories to scan.
// A go.work may list modules outside the workspace directory.
type SearchArea struct {
	Root string
	dirs []string
}

// ResolveSearchArea follows the same workspace membership rules as discovery.
func ResolveSearchArea(ctx context.Context, path string, run GoCommand) (SearchArea, error) {
	base, patterns, err := scope(ctx, path, run)
	if err != nil {
		return SearchArea{}, err
	}
	area := SearchArea{Root: base.Root}
	if base.Work == "" {
		area.dirs = []string{base.Root}
	} else {
		for _, p := range patterns {
			area.dirs = append(area.dirs, filepath.Dir(p))
		}
	}
	return area, nil
}

// LocateSearchResult keeps the scan's symlink and size limits when opening a hit.
func LocateSearchResult(ctx context.Context, path string, open []string) (Source, error) {
	return locateSource(ctx, path, open, maxSearchSize)
}

// ScanStats distinguishes unreadable or unsupported files from an early stop.
type ScanStats struct {
	Skipped   int
	Truncated bool
}

func searchExcluded(name string, dir bool) bool {
	return strings.HasPrefix(name, ".") || dir && (name == "vendor" || name == "node_modules")
}

func includedPath(dir, path string) bool {
	rel, err := filepath.Rel(dir, path)
	if err != nil || !filepath.IsLocal(rel) {
		return false
	}
	for {
		part, rest, dir := strings.Cut(rel, string(filepath.Separator))
		if searchExcluded(part, dir) {
			return false
		}
		if !dir {
			return true
		}
		rel = rest
	}
}

// ScanText visits in-scope snapshots first, including files removed on disk.
// Returning false stops traversal, even in a single huge directory.
func (area SearchArea) ScanText(ctx context.Context, open []Source, visit func(path, relative, text string) bool) (ScanStats, error) {
	scan, stop := context.WithCancel(ctx)
	defer stop()
	var stats ScanStats
	seen := make(map[string]bool)
	files, entries := 0, 0
	truncate := func() { stats.Truncated = true; stop() }
	file := func(path string, src *Source) {
		if seen[path] || scan.Err() != nil {
			return
		}
		if files >= maxSearchFiles {
			truncate()
			return
		}
		files++
		seen[path] = true
		var text string
		if src != nil {
			text = src.Text
			if len(text) > maxSearchSize || !validSourceText(text) {
				stats.Skipped++
				return
			}
		} else {
			revision, err := readSourceLimit(scan, path, maxSearchSize)
			if err != nil {
				stats.Skipped++
				return
			}
			text = revision.Text
		}
		rel, err := filepath.Rel(area.Root, path)
		if err != nil {
			stats.Skipped++
			return
		}
		if !visit(path, rel, text) {
			truncate()
		}
	}
	for _, src := range open {
		if scan.Err() != nil {
			break
		}
		if src.Path == "" {
			continue
		}
		for _, dir := range area.dirs {
			if !under(dir, src.Path) {
				continue
			}
			path, err := overlayPath(scan, dir, src.Path)
			if err != nil {
				return stats, err
			}
			if includedPath(dir, path) {
				file(path, &src)
				break
			}
		}
	}
	dirs := append([]string(nil), area.dirs...)
	for len(dirs) > 0 && scan.Err() == nil {
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		if seen[dir] {
			continue
		}
		seen[dir] = true
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() {
			stats.Skipped++
			continue
		}
		err = readDir(scan, dir, func(e os.DirEntry) {
			entries++
			if entries > maxSearchEntries {
				truncate()
				return
			}
			if searchExcluded(e.Name(), e.IsDir()) || e.Type()&os.ModeSymlink != 0 {
				return
			}
			path := filepath.Join(dir, e.Name())
			if e.IsDir() {
				dirs = append(dirs, path)
			} else if e.Type().IsRegular() {
				file(path, nil)
			}
		})
		if err != nil && scan.Err() == nil {
			stats.Skipped++
		}
	}
	return stats, ctx.Err()
}

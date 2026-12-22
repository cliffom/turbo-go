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
	w, err := ResolveWorkspace(ctx, path, run)
	if err != nil {
		return SearchArea{}, err
	}
	area := SearchArea{Root: w.Root()}
	if w.base.Work == "" {
		area.dirs = []string{w.Root()}
	} else {
		for _, p := range w.patterns {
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

// Only cache ancestors of explicitly named members and buffers. The disk
// walk reuses these rules without retaining every directory it visits.
type scanAncestors map[string]*ignoreRules

// Follow a member or snapshot one component at a time so a pruned
// directory is never opened, even for an unsaved file inside it.
func (cache scanAncestors) descend(ctx context.Context, d scanDir, path string, directory bool) (scanDir, bool) {
	if SamePath(d.path, path) {
		return d, directory
	}
	// A snapshot may spell the root differently on a case-insensitive volume.
	if !directory {
		for parent := filepath.Dir(path); parent != filepath.Dir(parent); parent = filepath.Dir(parent) {
			if SamePath(parent, d.path) {
				path = d.path + strings.TrimPrefix(path, parent)
				break
			}
		}
	}
	rel, err := filepath.Rel(d.path, path)
	if err != nil || !filepath.IsLocal(rel) {
		return scanDir{}, false
	}
	for ctx.Err() == nil {
		name, rest, more := strings.Cut(rel, string(filepath.Separator))
		if rules, ok := cache[d.path]; ok {
			d.rules = rules
		} else {
			d.load(ctx, d.path)
			cache[d.path] = d.rules
		}
		next := filepath.Join(d.path, name)
		// Recover on-disk spelling on case-insensitive volumes, as for overlays.
		if !directory {
			err := readDir(ctx, d.path, func(e os.DirEntry) {
				if strings.EqualFold(e.Name(), name) && SamePath(next, filepath.Join(d.path, e.Name())) {
					name = e.Name()
					next = filepath.Join(d.path, name)
				}
			})
			if err != nil && ctx.Err() != nil {
				return scanDir{}, false
			}
		}
		if d.excludes(ctx, name, next, more || directory) {
			return scanDir{}, false
		}
		if info, err := os.Lstat(next); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return scanDir{}, false
		}
		d.path = next
		if !more {
			return d, true
		}
		rel = rest
	}
	return scanDir{}, false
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
	ancestors := make(scanAncestors)
	var dirs []scanDir
	for _, path := range area.dirs {
		if scan.Err() != nil {
			break
		}
		root := scanDir{path: area.Root}
		if rel, err := filepath.Rel(area.Root, path); err != nil || !filepath.IsLocal(rel) {
			// External go.work members have their own ignore tree.
			root.path = path
		}
		if dir, ok := ancestors.descend(scan, root, path, true); ok {
			dirs = append(dirs, dir)
		}
	}
	for _, src := range open {
		if scan.Err() != nil {
			break
		}
		if src.Path == "" {
			continue
		}
		for _, dir := range dirs {
			if entry, ok := ancestors.descend(scan, dir, src.Path, false); ok {
				file(entry.path, &src)
				break
			}
		}
	}
	for len(dirs) > 0 && scan.Err() == nil {
		current := dirs[len(dirs)-1]
		dir := current.path
		dirs[len(dirs)-1] = scanDir{}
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
		scope := &current
		if rules, ok := ancestors[dir]; ok {
			current.rules = rules
			scope = nil
		}
		err = readEntries(scan, dir, scope, func(e os.DirEntry) {
			entries++
			if entries > maxSearchEntries {
				truncate()
				return
			}
			path := filepath.Join(dir, e.Name())
			if current.excludes(scan, e.Name(), path, e.IsDir()) || e.Type()&os.ModeSymlink != 0 {
				return
			}
			if e.IsDir() {
				dirs = append(dirs, scanDir{path, current.rules})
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

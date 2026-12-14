package project

import (
	"cmp"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
)

const recentLimit = 24

// History holds recently opened files and module directories, newest first.
type History []Item

// Remember promotes a source and its module without duplicating entries.
func (h *History) Remember(path string) {
	h.RememberSource(path, "")
}

// RememberSource deduplicates by canonical path while retaining the Go
// package spelling to use if this particular link is still valid.
func (h *History) RememberSource(path, logical string) {
	if logical == path || !filepath.IsAbs(logical) {
		logical = ""
	}
	if root := ModuleRoot(filepath.Dir(cmp.Or(logical, path))); root != "" {
		h.add(Item{Path: root, Dir: true})
	}
	h.add(Item{Path: path, Logical: logical})
}

func (h *History) add(item Item) {
	rest := slices.DeleteFunc(*h, func(old Item) bool { return old.Path == item.Path })
	*h = append(History{item}, rest[:min(len(rest), recentLimit-1)]...)
}

func historyPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "turbo-go", "recent.json"), nil
}

// LoadHistory reads the local path list. Missing history is normal on first use.
func LoadHistory() (History, error) {
	path, err := historyPath()
	if err != nil {
		return nil, err
	}
	data, err := readMetadata(path)
	if err == nil && data == nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var h History
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, err
	}
	return h[:min(len(h), recentLimit)], nil
}

// merge replays this session's removals and promotions on the latest list.
// The unchanged tail is still in its original order, possibly with gaps.
func (h History) merge(previous, latest History) History {
	latest = slices.DeleteFunc(latest, func(item Item) bool {
		return slices.Contains(previous, item) && !slices.Contains(h, item)
	})
	prefix := len(h)
	for i := len(previous) - 1; i >= 0 && prefix > 0; i-- {
		if previous[i] == h[prefix-1] {
			prefix--
		}
	}
	for i := prefix - 1; i >= 0; i-- {
		latest.add(h[i])
	}
	return latest
}

// Save merges changes since launch and atomically replaces the private list.
func (h History) Save(previous History) error {
	return h.SaveContext(context.Background(), previous)
}

// SaveContext allows shutdown to abandon a busy history lock.
func (h History) SaveContext(ctx context.Context, previous History) error {
	path, err := historyPath()
	if err != nil {
		return err
	}
	return updateMetadata(ctx, path, nil, func() (any, error) {
		latest, err := LoadHistory()
		if err != nil {
			return nil, err
		}
		return h.merge(previous, latest), nil
	})
}

// WithChanges replays promotions and deletions on a separate path list.
func (h History) WithChanges(previous, current History) History {
	return current.merge(previous, slices.Clone(h))
}

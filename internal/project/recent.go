package project

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"syscall"
)

const recentLimit = 24

// History holds recently opened files and module directories, newest first.
type History []Item

// Remember promotes a source and its module without duplicating entries.
func (h *History) Remember(path string) {
	if root := ModuleRoot(filepath.Dir(path)); root != "" {
		h.add(Item{Path: root, Dir: true})
	}
	h.add(Item{Path: path})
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
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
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
	path, err := historyPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	// Lock a stable file, since rename replaces the history inode.
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	latest, err := LoadHistory()
	if err != nil {
		return err
	}
	h = h.merge(previous, latest)
	f, err := os.CreateTemp(dir, ".recent-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	err = json.NewEncoder(f).Encode(h)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

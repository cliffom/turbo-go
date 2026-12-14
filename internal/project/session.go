package project

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"path/filepath"
	"slices"
)

// Session contains only durable metadata. Windows are in opening order.
// Depth increases towards the foreground and survives skipped files.
type Session struct {
	Version          int
	Windows          []Window
	Tiled, Maximized bool
	Target           Target
	Recent           History
}

// Window uses zero-based rune positions and terminal-cell bounds.
// The zero rectangle delegates placement to the current layout.
type Window struct {
	Path, OpenedFrom           string
	Logical                    string `json:",omitempty"`
	Row, Col, Top, Left, Depth int
	Bounds                     image.Rectangle
}

// SessionFile remembers the revision seen at launch. The first concurrent
// writer wins, including when neither instance saw a file at startup.
type SessionFile struct {
	path     string
	revision [sha256.Size]byte
}

// SameWorkspace identifies the same backing store even if its revision changed.
func (file SessionFile) SameWorkspace(other SessionFile) bool {
	return file.path != "" && file.path == other.path
}

const (
	sessionVersion = 1
	maxMetadata    = 4 << 20
)

// LoadSession uses Go's scope even when the workspace has no commands.
// A canonical root distinguishes case-sensitive neighbors but unifies aliases.
func LoadSession(ctx context.Context, path string, run GoCommand, clean bool) (SessionFile, Session, error) {
	base, _, err := scope(ctx, path, run)
	if err != nil {
		return SessionFile{}, Session{}, err
	}
	root, err := overlayPath(ctx, string(filepath.Separator), physicalDir(base.Root))
	if err != nil {
		return SessionFile{}, Session{}, err
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return SessionFile{}, Session{}, err
	}
	name := fmt.Sprintf("%x.json", sha256.Sum256([]byte(root)))
	file := SessionFile{path: filepath.Join(dir, "turbo-go", "workspaces", name)}
	data, err := readMetadata(file.path)
	if err != nil {
		return SessionFile{}, Session{}, err
	}
	file.revision = sha256.Sum256(data)
	if data == nil {
		return file, Session{}, nil
	}
	var s Session
	err = json.Unmarshal(data, &s)
	if s.Version > sessionVersion {
		return SessionFile{}, Session{}, errors.New("newer workspace version")
	}
	if clean {
		return file, Session{}, nil
	}
	if err != nil || s.Version != sessionVersion {
		return SessionFile{}, Session{}, errors.New("invalid workspace state")
	}
	s.Recent = s.Recent[:min(len(s.Recent), recentLimit)]
	return file, s, nil
}

// Save atomically replaces the loaded revision. A disabled store is a no-op.
func (file SessionFile) Save(ctx context.Context, s Session) error {
	return file.SaveAndAdvance(ctx, s)
}

// SaveAndAdvance keeps the new revision for later writes if a workspace
// switch is canceled after the atomic rename.
func (file *SessionFile) SaveAndAdvance(ctx context.Context, s Session) error {
	if file.path == "" {
		return nil
	}
	return updateMetadata(ctx, file.path, &file.revision, func() (any, error) {
		data, err := readMetadata(file.path)
		if err != nil {
			return nil, err
		}
		if sha256.Sum256(data) != file.revision {
			return nil, errors.New("workspace changed in another instance")
		}
		s.Version = sessionVersion
		return s, nil
	})
}

// RestoredWindow pairs freshly read source with its metadata. Opened is
// true for an explicit file or a new entry, never for passive restoration.
type RestoredWindow struct {
	Window
	Revision
	Opened bool
}

// RestoreSources reads only regular files. A missing path must never turn
// into a directory entry or replace another document with an alias.
func (s Session) RestoreSources(ctx context.Context, path string) ([]RestoredWindow, error) {
	var windows []RestoredWindow
	var paths []string
	add := func(w Window, explicit bool) error {
		src, err := LocateSource(ctx, w.Path, paths)
		if err != nil {
			return err
		}
		if explicit && w.Path != src.Path {
			w.Logical = w.Path
		}
		if i := slices.Index(paths, src.Path); i >= 0 {
			if explicit {
				windows[i].Depth = len(s.Windows)
				windows[i].Opened = true
				windows[i].OpenedFrom = w.OpenedFrom
				windows[i].Logical = w.Logical
			}
			return nil
		}
		w.Path = src.Path
		windows = append(windows, RestoredWindow{Window: w, Revision: src.Saved, Opened: explicit})
		paths = append(paths, src.Path)
		return nil
	}
	for _, w := range s.Windows {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if filepath.IsAbs(w.Path) {
			if !filepath.IsAbs(w.Logical) {
				w.Logical = ""
			}
			linked := w.Logical != "" && sameSource(w.Logical, w.Path) && under(w.OpenedFrom, w.Logical)
			if !filepath.IsAbs(w.OpenedFrom) || (!under(w.OpenedFrom, w.Path) && !linked) {
				w.OpenedFrom = ""
			}
			w.Depth = max(0, min(w.Depth, len(s.Windows)-1))
			_ = add(w, false)
		}
	}
	path, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		if err := add(Window{Path: path, Depth: len(s.Windows)}, true); err != nil {
			return nil, err
		}
	} else if len(windows) == 0 {
		entry, err := SourceEntry(path)
		if err == nil {
			err = add(Window{Path: entry, OpenedFrom: path}, true)
		}
		if err != nil {
			if manifest := Manifest(path); manifest != "" {
				err = add(Window{Path: manifest, OpenedFrom: path}, true)
			}
			// A previously valid workspace may have lost every source.
			if err != nil && s.Version == 0 {
				return nil, err
			}
		}
	}
	return windows, ctx.Err()
}

func readMetadata(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxMetadata {
		return nil, errors.New("invalid metadata file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return io.ReadAll(io.LimitReader(f, maxMetadata+1))
}

// Lock a stable sibling since rename replaces the metadata inode.
func updateMetadata(ctx context.Context, path string, revision *[sha256.Size]byte, update func() (any, error)) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	lock, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	if err := lockExclusive(ctx, lock); err != nil {
		return err
	}
	value, err := update()
	if err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(data) > maxMetadata {
		return errors.New("workspace metadata too large")
	}
	f, err := os.CreateTemp(dir, ".state-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(f.Name()) }()
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	if revision != nil {
		*revision = sha256.Sum256(data)
	}
	return nil
}

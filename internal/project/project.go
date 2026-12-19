// Package project handles Go source files and module creation.
package project

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

//go:embed starter.txt
var starter string

const mainFile = "main.go"
const starterModule = "example.com/hello"
const starterManifest = "module " + starterModule + "\n\ngo 1.22\n"

// New creates a child directory exclusively. Existing projects are never overwritten.
func New(dir string) (string, error) { return Create(dir, starter) }

// Create saves a scratch program as a new module.
func Create(dir, src string) (string, error) {
	if err := os.Mkdir(dir, 0755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, mainFile)
	mod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(mod, []byte(starterManifest), 0644); err != nil {
		_ = os.Remove(dir)
		return "", err
	}
	if err := os.WriteFile(file, []byte(src), 0644); err != nil {
		_ = os.Remove(mod)
		_ = os.Remove(dir)
		return "", err
	}
	return file, nil
}

// ErrNoSource indicates that a directory has no conventional entry file.
var ErrNoSource = errors.New("no Go source found")

// Entry prefers main.go, including the usual cmd/name layout.
func Entry(dir string) (string, error) {
	main := filepath.Join(dir, mainFile)
	if _, err := os.Lstat(main); err == nil {
		return main, nil
	}
	// Keep the literal directory out of the patterns, even in parent components.
	root := os.DirFS(dir)
	for _, pattern := range []string{"cmd/*/main.go", "*.go"} {
		paths, err := fs.Glob(root, pattern)
		if err != nil {
			return "", err
		}
		if len(paths) > 0 {
			return filepath.Join(dir, paths[0]), nil
		}
	}
	return "", fmt.Errorf("%w in %s", ErrNoSource, dir)
}

// Manifest finds a workspace or module file for a directory without a Go entry.
func Manifest(dir string) string {
	root, err := Resolve(dir)
	if err != nil {
		return ""
	}
	for _, name := range []string{"go.work", "go.mod"} {
		path := filepath.Join(root, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
	}
	return ""
}

// Starter returns the editable example used for new programs.
func Starter() string { return starter }

// Resolve expands a leading home-directory shorthand and resolves a local path.
func Resolve(path string) (string, error) {
	if strings.HasPrefix(path, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		path = filepath.Join(home, path[2:])
	}
	return filepath.Abs(path)
}

// SourcePath resolves a file or directory to a canonical source path.
func SourcePath(path string) (string, error) {
	path, err := Resolve(path)
	if err != nil {
		return "", err
	}
	if st, e := os.Stat(path); e == nil && st.IsDir() {
		path, err = Entry(path)
		if err != nil {
			return "", err
		}
	}
	return filepath.EvalSymlinks(path)
}

// SamePath also recognizes casing variants on case-insensitive volumes.
// Never merge distinct files on case-sensitive volumes.
func SamePath(a, b string) bool {
	if a == b {
		return true
	}
	if !strings.EqualFold(a, b) {
		return false
	}
	one, err := os.Stat(a)
	if err != nil {
		return false
	}
	two, err := os.Stat(b)
	return err == nil && os.SameFile(one, two)
}

// LocationPath anchors a compiler or debugger path at the command directory.
func LocationPath(dir, path string) string {
	if path == "" || filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(dir, path)
}

// LocateSource resolves a specific file, never a directory's entry point.
// Prefer an open document's spelling over rereading its saved contents.
func LocateSource(ctx context.Context, path string, open []string) (Source, error) {
	return locateSource(ctx, path, open, 0)
}

func locateSource(ctx context.Context, path string, open []string, limit int) (Source, error) {
	if err := ctx.Err(); err != nil {
		return Source{}, err
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return Source{}, err
	}
	// Scans return physical paths. Reject links introduced since the scan,
	// including a directory that now points outside the search root.
	if limit > 0 && resolved != path {
		return Source{}, errors.New("search path changed")
	}
	for _, other := range open {
		if SamePath(resolved, other) {
			return Source{Path: other}, nil
		}
	}
	saved, err := readSourceLimit(ctx, resolved, limit)
	return Source{Path: resolved, Text: saved.Text, Saved: saved}, err
}

// ReadSource loads a regular UTF-8 file with normalized line endings.
func ReadSource(path string) (Revision, error) {
	return readSourceLimit(context.Background(), path, 0)
}

func readSourceLimit(ctx context.Context, path string, limit int) (Revision, error) {
	// Open resolves links first. Reject a link substituted later so that
	// Reload and Save agree about whether the file is still regular.
	info, err := os.Lstat(path)
	if err != nil {
		return Revision{}, err
	}
	if limit > 0 && info.Size() > int64(limit) {
		return Revision{}, errors.New("file exceeds search limit")
	}
	if !info.Mode().IsRegular() {
		return Revision{}, errors.New("expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return Revision{}, err
	}
	defer func() { _ = f.Close() }()
	var buf strings.Builder
	for {
		if err := ctx.Err(); err != nil {
			return Revision{}, err
		}
		_, err := io.CopyN(&buf, f, 64*1024)
		if limit > 0 && buf.Len() > limit {
			return Revision{}, errors.New("file exceeds search limit")
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Revision{}, err
		}
	}
	data := buf.String()
	if !validSourceText(data) {
		return Revision{}, errors.New("expected a UTF-8 text file")
	}
	return revision(data), nil
}

func validSourceText(data string) bool {
	return utf8.ValidString(data) && !strings.ContainsRune(data, 0)
}

// SaveNew creates a file without replacing an existing entry or claiming
// a path reserved by an open buffer, even if its file has been removed.
func SaveNew(path, src string, reserved ...string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	// Only after exclusive creation can the filesystem tell us whether
	// different spellings of a missing filename actually refer to it.
	for _, other := range reserved {
		if SamePath(path, other) {
			err = fmt.Errorf("%s is already open", filepath.Base(path))
			break
		}
	}
	if err == nil {
		_, err = f.WriteString(src)
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

// Package project handles Go source files and module creation.
package project

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

//go:embed starter.txt
var starter string

const starterModule = "example.com/hello"
const starterManifest = "module " + starterModule + "\n\ngo 1.22\n"

// New creates a child directory exclusively. Existing projects are never overwritten.
func New(dir string) (string, error) { return Create(dir, starter) }

// Create saves a scratch program as a new module.
func Create(dir, src string) (string, error) {
	if err := os.Mkdir(dir, 0755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, "main.go")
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
	for _, pattern := range []string{"main.go", "cmd/*/main.go", "*.go"} {
		paths, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return "", err
		}
		if len(paths) > 0 {
			return paths[0], nil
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

// Save uses a sibling temporary file and rejects unexpected on-disk changes.
func Save(path, src, saved string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("%s is no longer a regular file", path)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.ReplaceAll(string(old), "\r\n", "\n") != saved {
		return fmt.Errorf("file changed on disk: %s", path)
	}
	if src == saved {
		return nil
	}
	if strings.Contains(string(old), "\r\n") {
		src = strings.ReplaceAll(src, "\n", "\r\n")
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tgo-*")
	if err != nil {
		return err
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err = tmp.WriteString(src); err == nil {
		err = tmp.Chmod(st.Mode().Perm())
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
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
	if err := ctx.Err(); err != nil {
		return Source{}, err
	}
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return Source{}, err
	}
	for _, other := range open {
		if SamePath(path, other) {
			return Source{Path: other}, nil
		}
	}
	text, err := readSource(ctx, path)
	return Source{Path: path, Text: text, Saved: text}, err
}

// ReadSource loads a regular UTF-8 file with normalized line endings.
func ReadSource(path string) (string, error) {
	return readSource(context.Background(), path)
}

func readSource(ctx context.Context, path string) (string, error) {
	// Open resolves links first. Reject a link substituted later so that
	// Reload and Save agree about whether the file is still regular.
	info, err := os.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("expected a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	var buf strings.Builder
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		_, err := io.CopyN(&buf, f, 64*1024)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", err
		}
	}
	data := buf.String()
	if !utf8.ValidString(data) || strings.ContainsRune(data, 0) {
		return "", errors.New("expected a UTF-8 text file")
	}
	return strings.ReplaceAll(data, "\r\n", "\n"), nil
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

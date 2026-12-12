// Package project handles Go source files and module creation.
package project

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

//go:embed starter.txt
var starter string

// New creates a child directory exclusively. Existing projects are never overwritten.
func New(dir string) (string, error) { return Create(dir, starter) }

// Create saves a scratch program as a new module.
func Create(dir, src string) (string, error) {
	if err := os.Mkdir(dir, 0755); err != nil {
		return "", err
	}
	file := filepath.Join(dir, "main.go")
	mod := filepath.Join(dir, "go.mod")
	if err := os.WriteFile(mod, []byte("module example.com/hello\n\ngo 1.22\n"), 0644); err != nil {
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
	return "", fmt.Errorf("no Go source found in %s", dir)
}

// Save uses a sibling temporary file and rejects unexpected on-disk changes.
func Save(path, src, saved string) error {
	st, err := os.Stat(path)
	if err != nil {
		return err
	}
	old, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if strings.ReplaceAll(string(old), "\r\n", "\n") != saved {
		return fmt.Errorf("%s changed on disk, reopen before saving", path)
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

// Open resolves a file or directory and loads normalized UTF-8 source.
func Open(path string) (file, text string, err error) {
	path, err = Resolve(path)
	if err != nil {
		return "", "", err
	}
	if st, e := os.Stat(path); e == nil && st.IsDir() {
		path, err = Entry(path)
		if err != nil {
			return "", "", err
		}
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", "", err
	}
	if !info.Mode().IsRegular() {
		return "", "", errors.New("expected a regular file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", "", err
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return "", "", errors.New("expected a UTF-8 text file")
	}
	return path, strings.ReplaceAll(string(data), "\r\n", "\n"), nil
}

// SaveNew creates a file without replacing an existing entry.
func SaveNew(path, src string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(src)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		_ = os.Remove(path)
	}
	return err
}

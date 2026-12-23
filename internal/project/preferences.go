package project

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

const (
	preferencesVersion = 1
	// DefaultTabWidth is the initial spacing and the Tab Width reset value.
	DefaultTabWidth = 4
	// NarrowTabWidth is the smallest supported tab stop.
	NarrowTabWidth = 2
	// WideTabWidth is the largest supported tab stop.
	WideTabWidth = 8
)

// Preferences holds only editor options. A zero width or nil switch in an
// update leaves that field alone, including changes made by another instance.
type Preferences struct {
	TabWidth                                   int
	LineNumbers, SyntaxColors, AutoIdentifiers *bool
}

type preferencesFile struct {
	Version int
	Preferences
}

var errInvalidPreferences = errors.New("invalid editor preferences")

func preferencesPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "turbo-go", "preferences.json"), nil
}

// LoadPreferences returns complete defaults even if the file is unusable.
func LoadPreferences() (Preferences, error) {
	path, err := preferencesPath()
	if err != nil {
		return defaultPreferences(), err
	}
	return readPreferences(path)
}

func defaultPreferences() Preferences {
	return Preferences{DefaultTabWidth, new(true), new(true), new(true)}
}

func readPreferences(path string) (Preferences, error) {
	data, err := readMetadata(path)
	if err != nil || data == nil {
		return defaultPreferences(), err
	}
	var file preferencesFile
	err = json.Unmarshal(data, &file)
	if file.Version > preferencesVersion {
		return defaultPreferences(), errors.New("newer editor preferences")
	}
	if err != nil || file.Version != preferencesVersion || file.LineNumbers == nil ||
		file.SyntaxColors == nil || file.AutoIdentifiers == nil || !validTabWidth(file.TabWidth) {
		return defaultPreferences(), errInvalidPreferences
	}
	return file.Preferences, nil
}

func validTabWidth(width int) bool {
	return width == NarrowTabWidth || width == DefaultTabWidth || width == WideTabWidth
}

// Save merges only applied fields under the metadata lock. A damaged file
// may be repaired by applying an option, but never replace a newer schema.
func (p Preferences) Save(ctx context.Context) error {
	path, err := preferencesPath()
	if err != nil {
		return err
	}
	return updateMetadata(ctx, path, nil, func() (any, error) {
		current, err := readPreferences(path)
		if err != nil && !errors.Is(err, errInvalidPreferences) {
			return nil, err
		}
		// Rename alone would bypass a read-only preference file.
		if info, err := os.Lstat(path); err == nil {
			if err := checkReplacement(path, info); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		if p.TabWidth != 0 {
			if !validTabWidth(p.TabWidth) {
				return nil, errInvalidPreferences
			}
			current.TabWidth = p.TabWidth
		}
		if p.LineNumbers != nil {
			current.LineNumbers = p.LineNumbers
		}
		if p.SyntaxColors != nil {
			current.SyntaxColors = p.SyntaxColors
		}
		if p.AutoIdentifiers != nil {
			current.AutoIdentifiers = p.AutoIdentifiers
		}
		return preferencesFile{preferencesVersion, current}, nil
	})
}

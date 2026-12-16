package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Destination records the output name and identity shown before Build As.
type Destination struct {
	Path             string
	parent, previous os.FileInfo
}

// Exists tells the caller whether to require explicit replacement confirmation.
func (d *Destination) Exists() bool { return d.previous != nil }

// BuildDestination checks the name before confirmation. Relative paths start
// at the selected command, independent of which editor window has focus.
func BuildDestination(target Target, path string, openPaths []string) (*Destination, error) {
	if target.Dir == "" {
		return nil, ErrNoCommand
	}
	name := strings.ToLower(filepath.Base(path))
	if name == "." || name == ".." || strings.HasSuffix(path, "/") {
		return nil, errors.New("enter an executable filename")
	}
	if strings.HasSuffix(name, ".go") || name == "go.mod" || name == "go.sum" || name == "go.work" || name == "go.work.sum" {
		return nil, errors.New("choose a filename other than Go source or module files")
	}
	if !filepath.IsAbs(path) && !strings.HasPrefix(path, "~/") {
		path = filepath.Join(target.Dir, path)
	}
	path, err := Resolve(path)
	if err != nil {
		return nil, err
	}
	dir := filepath.Dir(path)
	parent, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	st, err := os.Lstat(path)
	if err == nil {
		if !st.Mode().IsRegular() {
			return nil, errors.New("cannot replace a directory, symlink or special file")
		}
		if err := checkReplacement(path, st); err != nil {
			return nil, err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	for _, other := range openPaths {
		if other == "" {
			continue
		}
		// Reserve even deleted open documents under alternate spellings.
		if st != nil {
			if file, err := os.Stat(other); err == nil && os.SameFile(st, file) {
				return nil, errors.New("destination is open in an editor")
			}
			continue
		}
		if !strings.EqualFold(filepath.Base(path), filepath.Base(other)) {
			continue
		}
		if p, err := os.Stat(filepath.Dir(other)); err == nil && os.SameFile(parent, p) {
			return nil, errors.New("destination is open in an editor")
		}
	}
	return &Destination{Path: path, parent: parent, previous: st}, nil
}

// Check identities rather than suffixes. For example main.go may be a
// symlink to an extensionless file, and an embedded asset can have any name.
func (d *Destination) checkInputs(ctx context.Context, target Target, packages []goPackage) error {
	if !d.Exists() {
		return nil
	}
	check := func(path string) error {
		if path == "" {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		st, err := os.Stat(path)
		if errors.Is(err, os.ErrNotExist) {
			// Missing inputs cannot alias the existing output. Leave diagnostics
			// for incomplete packages to go build.
			return nil
		}
		if err != nil {
			return fmt.Errorf("checking build input: %w", err)
		}
		if os.SameFile(d.previous, st) {
			return fmt.Errorf("cannot replace build input %s", path)
		}
		return nil
	}
	if err := check(target.Work); err != nil {
		return err
	}
	for _, p := range packages {
		if p.Module != nil {
			if err := check(p.Module.GoMod); err != nil {
				return err
			}
		}
		for _, group := range [][]string{p.GoFiles, p.CgoFiles, p.CFiles, p.CXXFiles, p.MFiles, p.HFiles,
			p.FFiles, p.SFiles, p.SwigFiles, p.SwigCXXFiles, p.SysoFiles, p.EmbedFiles} {
			for _, file := range group {
				if err := check(filepath.Join(p.Dir, file)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// Export delegates compilation to runner and commits a successful result
// under the same advisory directory lock used by source saves.
func (d *Destination) Export(ctx context.Context, target Target, prep Preparation,
	build func(context.Context, string, []string, *os.Root, func(string) error) error) error {
	if err := d.checkInputs(ctx, target, prep.packages); err != nil {
		return err
	}
	folder, err := os.OpenRoot(filepath.Dir(d.Path))
	if err != nil {
		return err
	}
	defer func() { _ = folder.Close() }()
	if st, err := folder.Stat("."); err != nil || !os.SameFile(d.parent, st) {
		return errors.New("destination folder changed")
	}
	return build(ctx, target.Dir, target.Env(), folder, func(staged string) error {
		return d.publish(ctx, folder, staged)
	})
}

func (d *Destination) publish(ctx context.Context, folder *os.Root, staged string) error {
	lock, err := folder.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	wait, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if err := lockExclusive(wait, lock); err != nil {
		return fmt.Errorf("locking destination folder: %w", err)
	}
	if st, err := os.Stat(folder.Name()); err != nil || !os.SameFile(d.parent, st) {
		return errors.New("destination folder changed")
	}
	name := filepath.Base(d.Path)
	if !d.Exists() {
		// Link makes the completed file visible exclusively. If another writer
		// created this name during the build, even a symlink, leave it intact.
		if err := ctx.Err(); err != nil {
			return err
		}
		err := folder.Link(staged, name)
		if errors.Is(err, os.ErrExist) {
			return fmt.Errorf("destination appeared during build: %s", d.Path)
		}
		return err
	}
	current, err := folder.Lstat(name)
	if err != nil {
		return err
	}
	old := d.previous
	if !os.SameFile(old, current) || old.Mode() != current.Mode() || old.Size() != current.Size() ||
		!old.ModTime().Equal(current.ModTime()) || statusChanged(old.Sys().(*syscall.Stat_t), current.Sys().(*syscall.Stat_t)) {
		return fmt.Errorf("destination changed on disk: %s", d.Path)
	}
	if err := checkReplacement(d.Path, current); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return folder.Rename(staged, name)
}

package project

import (
	"context"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// LaunchCommands avoids listing a whole module before the first edit when
// every nested package can be ruled out as a command. Go still decides which
// files belong to the root program, including platform and build constraints.
func (w WorkspaceScope) LaunchCommands(ctx context.Context, dir string, run GoCommand) ([]Target, string, error) {
	if w.base.Mod == "" || w.overlay || !SamePath(dir, w.Root()) {
		return w.commands(ctx, run, nil)
	}
	// Check the root package while inspecting subdirectories. Cancel and join
	// the speculative Go query before falling back to the whole module.
	query, cancel := context.WithCancel(ctx)
	defer cancel()
	onlyRoot := make(chan bool, 1)
	go func() {
		ok := onlyRootCandidate(ctx, dir)
		if !ok {
			cancel()
		}
		onlyRoot <- ok
	}()
	root := w
	root.patterns = []string{"."}
	targets, entry, err := root.commands(query, run, nil)
	ok := <-onlyRoot
	if ctx.Err() != nil {
		return nil, "", ctx.Err()
	}
	if ok {
		return targets, entry, err
	}
	return w.commands(ctx, run, nil)
}

// Fall back to ordinary discovery on any possible main package or uncertainty.
// In particular, don't infer the package from a directory or file name.
func onlyRootCandidate(ctx context.Context, root string) bool {
	const readers = 4
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	paths := make(chan string, readers)
	var workers sync.WaitGroup
	for range readers {
		workers.Go(func() {
			for path := range paths {
				if ctx.Err() != nil || !libraryHeader(path) {
					stop()
					return
				}
			}
		})
	}
	dirs := []string{root}
	for len(dirs) > 0 && ctx.Err() == nil {
		dir := dirs[len(dirs)-1]
		dirs = dirs[:len(dirs)-1]
		if dir != root {
			// Like Go's ./... pattern, stop at nested module boundaries.
			info, err := os.Stat(filepath.Join(dir, "go.mod"))
			if err == nil && !info.IsDir() {
				continue
			}
			if err != nil && !os.IsNotExist(err) {
				stop()
				break
			}
		}
		err := readDir(ctx, dir, func(e os.DirEntry) {
			name := e.Name()
			if strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") {
				return
			}
			if e.IsDir() {
				// ./... skips packages below vendor, but vendor itself
				// can contain a command. Let Go handle that layout.
				if name == "vendor" {
					stop()
				} else if name != "testdata" {
					dirs = append(dirs, filepath.Join(dir, name))
				}
				return
			}
			if dir == root || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				return
			}
			if !e.Type().IsRegular() {
				stop()
				return
			}
			select {
			case paths <- filepath.Join(dir, name):
			case <-ctx.Done():
			}
		})
		if err != nil {
			stop()
		}
	}
	close(paths)
	workers.Wait()
	return ctx.Err() == nil
}

const launchHeaderBytes = 1024

// Never count a truncated package name (e.g. "ma" at the end of the
// prefix) as proof. Long comments and read errors get the full Go scan.
func libraryHeader(path string) bool {
	var header [launchHeaderBytes]byte
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	n, err := f.Read(header[:])
	_ = f.Close()
	if err != nil {
		return false
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, path, header[:n], parser.PackageClauseOnly)
	return err == nil && file.Name.Name != "main" && fset.Position(file.Name.End()).Offset < n
}

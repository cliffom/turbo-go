package project

import (
	"context"
	"os"
	"path/filepath"
)

// ScratchModule creates only the manifest. The IDE keeps the source in memory.
func ScratchModule() (string, error) {
	dir, err := os.MkdirTemp("", "tgo-scratch-*")
	if err != nil {
		return "", err
	}
	if err = os.WriteFile(filepath.Join(dir, "go.mod"), []byte(starterManifest), 0600); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	return physicalDir(dir), nil
}

// LanguagePaths returns the workspace root and the on-disk spelling Go
// uses for overlays. Keep the original editor path for replies to the UI.
func LanguagePaths(ctx context.Context, path string) (root, source string, err error) {
	dir := filepath.Dir(path)
	root = ModuleRoot(dir)
	if root == "" {
		root = dir
	}
	source, err = overlayPath(ctx, root, path)
	return root, source, err
}

// LibrarySource identifies SDK and module-cache files for read-only previews.
func LibrarySource(path, sdk, cache string) bool {
	return (sdk != "" && under(physicalDir(filepath.Join(sdk, "src")), path)) || under(physicalDir(cache), path)
}

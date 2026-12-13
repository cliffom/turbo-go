package project

import (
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

// LanguageRoot keeps workspace inference local to each module, including
// modules outside their go.work directory. Loose files use their own directory.
func LanguageRoot(path string) string {
	dir := filepath.Dir(path)
	if root := ModuleRoot(dir); root != "" {
		return root
	}
	return dir
}

// LibrarySource identifies SDK and module-cache files for read-only previews.
func LibrarySource(path, sdk, cache string) bool {
	return (sdk != "" && under(physicalDir(filepath.Join(sdk, "src")), path)) || under(physicalDir(cache), path)
}

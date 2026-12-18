package project

import (
	"bufio"
	"debug/buildinfo"
	"go/version"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strings"
	"sync"
)

// Go stamps untagged checkouts with a pseudo-version based on the next
// patch number. Don't mistake that number for a published release.
var releaseVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)

var runningVersion = sync.OnceValue(func() string {
	info, _ := debug.ReadBuildInfo()
	return ideVersion(info)
})

// IDEVersion identifies this executable, independently of the open module.
func IDEVersion() string { return runningVersion() }

func ideVersion(info *debug.BuildInfo) string {
	if info == nil {
		return "dev"
	}
	if releaseVersion.MatchString(info.Main.Version) {
		return info.Main.Version
	}
	const shortRevision = 12
	revision, suffix := "", ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			if len(setting.Value) >= shortRevision {
				revision = " " + setting.Value[:shortRevision]
			}
		case "vcs.modified":
			if setting.Value == "true" {
				suffix = "*"
			}
		}
	}
	return "dev" + revision + suffix
}

// BundleVersions describes the distribution next to tgo. Missing or
// unreadable components have an empty version.
type BundleVersions struct {
	Go, Gopls, Delve, Graphics string
}

const goCommandPath = "cmd/go"

// ReadBundleVersions inspects the installed files without running any tools.
func ReadBundleVersions(dir string) BundleVersions {
	return BundleVersions{
		Go:       toolVersion(filepath.Join(dir, "go", "bin", "go"), goCommandPath),
		Gopls:    toolVersion(filepath.Join(dir, "gopls"), "golang.org/x/tools/gopls"),
		Delve:    toolVersion(filepath.Join(dir, "dlv"), "github.com/go-delve/delve/cmd/dlv"),
		Graphics: graphicsVersion(filepath.Join(dir, GraphicsBundle)),
	}
}

func toolVersion(path, command string) string {
	stat, err := os.Stat(path)
	if err != nil || !stat.Mode().IsRegular() {
		return ""
	}
	info, err := buildinfo.ReadFile(path)
	if err != nil || info.Path != command {
		return ""
	}
	if command == goCommandPath {
		if !version.IsValid(info.GoVersion) {
			return ""
		}
		return strings.TrimPrefix(info.GoVersion, "go")
	}
	if !releaseVersion.MatchString(info.Main.Version) {
		return ""
	}
	return info.Main.Version
}

func graphicsVersion(path string) string {
	archive, err := graphicsArchive(path)
	if err != nil {
		return ""
	}
	f, err := archive.Open(graphicsManifest)
	if err != nil {
		return ""
	}
	defer func() { _ = f.Close() }()
	const maxManifestBytes = 1 << 20
	scanner := bufio.NewScanner(io.LimitReader(f, maxManifestBytes))
	for scanner.Scan() {
		if version, ok := strings.CutPrefix(scanner.Text(), "# "+graphicsModule+" "); ok && releaseVersion.MatchString(version) {
			return version
		}
	}
	return ""
}

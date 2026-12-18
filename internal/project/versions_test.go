package project

import (
	"os"
	"path/filepath"
	"runtime/debug"
	"testing"
)

func TestIDEVersion(t *testing.T) {
	info := &debug.BuildInfo{Main: debug.Module{Version: "v1.2.3"}, Settings: []debug.BuildSetting{
		{Key: "vcs.revision", Value: "0123456789abcdef"},
		{Key: "vcs.modified", Value: "false"},
	}}
	if got := ideVersion(info); got != "v1.2.3" {
		t.Fatal(got)
	}
	info.Main.Version = "v1.2.4-0.20261120000000-0123456789ab"
	if got := ideVersion(info); got != "dev 0123456789ab" {
		t.Fatal(got)
	}
	info.Settings[1].Value = "true"
	info.Main.Version += "+dirty"
	if got := ideVersion(info); got != "dev 0123456789ab*" {
		t.Fatal(got)
	}
	for _, build := range []*debug.BuildInfo{nil, {}, {Main: debug.Module{Version: "(devel)"}}} {
		if got := ideVersion(build); got != "dev" {
			t.Fatal(got)
		}
	}
}

func TestMissingBundleVersions(t *testing.T) {
	path := testBundle(t, "")
	dir := filepath.Dir(path)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, filepath.Join(dir, "dlv")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "gopls"), []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := ReadBundleVersions(dir); got != (BundleVersions{}) {
		t.Fatal(got)
	}
}

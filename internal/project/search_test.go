package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSearchSnapshots(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "sub")
	if err := os.Mkdir(dir, 0755); err != nil {
		t.Fatal(err)
	}
	active := filepath.Join(dir, "file")
	binaryDraft := filepath.Join(dir, "draft")
	for name, data := range map[string]string{
		active:                        "old",
		binaryDraft:                   "disk",
		filepath.Join(root, "binary"): "\x00",
		filepath.Join(dir, "large"):   string(make([]byte, maxSearchSize+1)),
	} {
		if err := os.WriteFile(name, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	missing := filepath.Join(dir, "missing")
	unreadable := filepath.Join(root, "unreadable")
	if err := os.WriteFile(unreadable, []byte("secret"), 0000); err != nil {
		t.Fatal(err)
	}
	area := SearchArea{Root: root, dirs: []string{root, dir}}
	open := []Source{
		{Path: active, Text: "new"},
		{Path: binaryDraft, Text: "new\x00"},
		{Path: missing, Text: "draft"},
		{Path: filepath.Join(root, ".private"), Text: "hidden"},
	}
	var got []string
	stats, err := area.ScanText(t.Context(), open, func(_, _, text string) bool { got = append(got, text); return true })
	if err != nil || stats.Skipped != 4 || len(got) != 2 || got[0] != "new" || got[1] != "draft" {
		t.Fatal(stats, got, err)
	}
}

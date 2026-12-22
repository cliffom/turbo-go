package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

func putScanFile(t *testing.T, root, name, data string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0644); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkScans(t *testing.T, root string, open []Source, want ...string) {
	t.Helper()
	items, skipped, err := List(t.Context(), root, true)
	if err != nil || skipped != 0 {
		t.Fatal(skipped, err)
	}
	var quick, search []string
	for _, it := range items {
		quick = append(quick, it.Path)
	}
	area := SearchArea{root, []string{root}}
	stats, err := area.ScanText(t.Context(), open, func(_, rel, text string) bool {
		if text == "ignored" {
			t.Errorf("ignored buffer %s", rel)
		}
		if len(open) > 0 && rel == "main.go" && text != "unsaved" {
			t.Error("lost unsaved text")
		}
		search = append(search, rel)
		return true
	})
	if err != nil || stats != (ScanStats{}) {
		t.Fatal(stats, err)
	}
	slices.Sort(want)
	for _, got := range [][]string{quick, search} {
		slices.Sort(got)
		if !slices.Equal(got, want) {
			t.Errorf("got %v want %v", got, want)
		}
	}
}

func TestIgnoreScans(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	root := t.TempDir()
	for _, p := range []string{"main.go", "bin/main.go", "pkg/debug.log", "pkg/keep.log"} {
		putScanFile(t, root, p, "needle")
	}
	all := []string{"main.go", "bin/main.go", "pkg/debug.log", "pkg/keep.log"}
	checkScans(t, root, nil, all...)
	ignore := putScanFile(t, root, ".gitignore", "/bin/\n*.log\n!bin/main.go\n")
	putScanFile(t, root, "pkg/.gitignore", "!keep.log\n")
	open := []Source{
		{Path: filepath.Join(root, "main.go"), Text: "unsaved"},
		{Path: filepath.Join(root, "bin/main.go"), Text: "ignored"},
		{Path: filepath.Join(root, "pkg/debug.log"), Text: "ignored"},
	}
	checkScans(t, root, open, "main.go", "pkg/keep.log")
	// If either scan descends into bin it will report a skipped directory.
	bin := filepath.Join(root, "bin")
	if err := os.Chmod(bin, 0000); err != nil {
		t.Fatal(err)
	}
	checkScans(t, root, open, "main.go", "pkg/keep.log")
	if err := os.Chmod(bin, 0755); err != nil {
		t.Fatal(err)
	}
	items, _, err := List(t.Context(), filepath.Join(root, "bin"), false)
	if err != nil || !slices.Contains(items, Item{Path: "main.go"}) {
		t.Fatal(items, err)
	}
	if err := os.Chmod(ignore, 0000); err != nil {
		t.Fatal(err)
	}
	checkScans(t, root, nil, all...)
	if err := os.Chmod(ignore, 0600); err != nil {
		t.Fatal(err)
	}
	putScanFile(t, root, ".gitignore", "*.go\n")
	checkScans(t, root, nil, "pkg/debug.log", "pkg/keep.log")
}

func TestIgnorePatterns(t *testing.T) {
	root := t.TempDir()
	putScanFile(t, root, ".gitignore", "# comment\r\n/bin/\n*.tmp\n!ok.tmp\nok.tmp\n**/x/**/a?.[ch]\ncache/**\n!cache/keep\n!vendor/\n!node_modules/\n!.hidden\n!link\n")
	putScanFile(t, root, "sub/.gitignore", "/local\n!ok.tmp\n")
	for _, name := range []string{"x/a1.h", "sub/x/y/z/ab.c", "cache/file", "cache/keep", "bin/out", "sub/bin/out", "sub/local", "sub/more/local", "ok.tmp", "sub/ok.tmp", "vendor/a", "node_modules/a", ".hidden", "file/bin"} {
		putScanFile(t, root, name, "")
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink("cache/keep", link); err != nil {
		t.Fatal(err)
	}
	checkScans(t, root, []Source{{Path: link, Text: "ignored"}}, "sub/bin/out", "sub/more/local", "cache/keep", "sub/ok.tmp", "file/bin")
}

func TestIgnoreWorkspace(t *testing.T) {
	root := t.TempDir()
	external := t.TempDir()
	member := filepath.Join(root, "member")
	putScanFile(t, root, ".gitignore", "member/local\nexternal\n")
	putScanFile(t, member, "local", "ignored")
	putScanFile(t, external, ".gitignore", "local\n")
	putScanFile(t, external, "external", "disk")
	putScanFile(t, external, "local", "ignored")
	area := SearchArea{root, []string{member, external}}
	open := []Source{
		{Path: filepath.Join(external, "local"), Text: "ignored"},
		{Path: filepath.Join(member, "local"), Text: "ignored"},
	}
	var got []string
	_, err := area.ScanText(t.Context(), open, func(_, _, text string) bool { got = append(got, text); return true })
	if err != nil || !slices.Equal(got, []string{"disk"}) {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := List(ctx, root, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if _, err := area.ScanText(ctx, open, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestIgnoreLiteralBraces(t *testing.T) {
	root := t.TempDir()
	putScanFile(t, root, ignoreFile, "{a,b}\n\\{c,d}\n")
	for _, name := range []string{"a", "b", "c", "d", "{a,b}", "{c,d}"} {
		putScanFile(t, root, name, "")
	}
	checkScans(t, root, nil, "a", "b", "c", "d")
}

func TestIgnoreSharedAncestors(t *testing.T) {
	root := t.TempDir()
	putScanFile(t, root, ignoreFile, "*.log")
	cache := make(scanAncestors)
	a, ok := cache.descend(t.Context(), scanDir{path: root}, filepath.Join(root, "a"), true)
	b, second := cache.descend(t.Context(), scanDir{path: root}, filepath.Join(root, "b"), true)
	if !ok || !second || a.rules == nil || a.rules != b.rules || len(cache) != 1 {
		t.Fatal("members should share workspace rules")
	}
}

func TestIgnoreUnsupportedFiles(t *testing.T) {
	root := t.TempDir()
	putScanFile(t, root, "visible", "")
	putScanFile(t, root, ignoreFile, "visible\n"+string(make([]byte, maxIgnoreBytes)))
	rules := putScanFile(t, t.TempDir(), "rules", "*")
	putScanFile(t, root, "sub/visible", "")
	if err := os.Symlink(rules, filepath.Join(root, "sub", ignoreFile)); err != nil {
		t.Fatal(err)
	}
	checkScans(t, root, nil, "visible", "sub/visible")
}

func TestIgnoreAcrossBatches(t *testing.T) {
	root := t.TempDir()
	for i := range 300 {
		putScanFile(t, root, strconv.Itoa(i)+".tmp", "")
	}
	putScanFile(t, root, ignoreFile, "*.tmp\n!0.tmp\n!299.tmp\n")
	checkScans(t, root, nil, "0.tmp", "299.tmp")
}

func TestIgnoreFileCasing(t *testing.T) {
	root := t.TempDir()
	putScanFile(t, root, ".GITIGNORE", "*.log")
	putScanFile(t, root, "debug.log", "")
	putScanFile(t, root, "main.go", "")
	want := []string{"main.go"}
	if _, err := os.Stat(filepath.Join(root, ignoreFile)); os.IsNotExist(err) {
		want = append(want, "debug.log")
	}
	checkScans(t, root, nil, want...)
	checkScans(t, root, []Source{{Path: filepath.Join(root, "main.go"), Text: "unsaved"}}, want...)
}

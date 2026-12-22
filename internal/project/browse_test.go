package project

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestListAndMatch(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"a space", "βeta", "vendor", ".git", "node_modules"} {
		if _, err := New(filepath.Join(dir, sub)); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(dir, filepath.Join(dir, "cycle")); err != nil {
		t.Fatal(err)
	}
	rows, _, err := List(t.Context(), dir, false)
	if err != nil || len(rows) != 6 || !slices.Contains(rows, Item{Path: "cycle", Dir: true}) {
		t.Fatal(rows, err)
	}
	files, skipped, err := List(t.Context(), dir, true)
	if err != nil || skipped != 0 || len(files) != 4 {
		t.Fatal(files, skipped, err)
	}
	got, total := Match(t.Context(), files, "Βmgo", 100)
	if total != 1 || got[0].Path != "βeta/main.go" {
		t.Fatal(got)
	}
	got, total = Match(t.Context(), files, "MNg", 1)
	if total != 2 || len(got) != 1 || got[0].Path != "a space/main.go" {
		t.Fatal(got, total)
	}
	got, total = Match(t.Context(), []Item{{Path: "model/log.go"}, {Path: "sub/ml.go"}, {Path: "mall.go"}}, "ml", 3)
	if total != 3 || got[0].Path != "sub/ml.go" || got[2].Path != "model/log.go" {
		t.Fatal(got, total)
	}
}

func TestCancelDirectoryBatch(t *testing.T) {
	dir := t.TempDir()
	for i := range 260 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	count := 0
	err := readDir(ctx, dir, func(os.DirEntry) {
		count++
		if count == 135 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || count != 135 {
		t.Fatal(count, err)
	}
	if _, _, err := List(ctx, dir, true); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestHistoryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	file, err := New(filepath.Join(dir, "demo project"))
	if err != nil {
		t.Fatal(err)
	}
	h, err := LoadHistory()
	if err != nil || len(h) != 0 {
		t.Fatal(h, err)
	}
	for i := range recentLimit + 2 {
		h.Remember(filepath.Join(dir, fmt.Sprintf("%d.go", i)))
	}
	h.Remember(file)
	h.Remember(file)
	if len(h) != recentLimit || h[0].Path != file || !h[1].Dir || h[1].Path != filepath.Dir(file) {
		t.Fatal(h)
	}
	if err := h.Save(nil); err != nil {
		t.Fatal(err)
	}
	path, err := historyPath()
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal(info, err)
	}
	if got, err := LoadHistory(); err != nil || !slices.Equal(got, h) {
		t.Fatal(got, err)
	}
}

func TestHistoryAcrossSessions(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	a, b, c, d := Item{Path: "a"}, Item{Path: "b"}, Item{Path: "c"}, Item{Path: "d"}
	original := History{a, b}
	if err := original.Save(nil); err != nil {
		t.Fatal(err)
	}
	// One session removes a, the other promotes b. Both open a new file.
	if err := (History{c, b}).Save(original); err != nil {
		t.Fatal(err)
	}
	if err := (History{d, b, a}).Save(original); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadHistory(); err != nil || !slices.Equal(got, History{d, b, c}) {
		t.Fatal(got, err)
	}
}

func TestMatchOffsets(t *testing.T) {
	var offsets []int
	for _, tc := range []struct {
		path, query string
		want        []int
	}{
		{"cmd/gotris/main.go", "Main.GO", []int{11, 12, 13, 14, 15, 16, 17}},
		{"cmd/gotris/main_test.go", "main.go", []int{11, 12, 13, 14, 20, 21, 22}},
		{"cmd/gotris/rotation.go", "main.go", []int{1, 14, 16, 18, 19, 20, 21}},
		{"文/Éclair.go", "éG", []int{4, 12}},
		{"rotation.go", "main.go", nil},
		{"main.go", "", nil},
	} {
		offsets = MatchOffsets(tc.path, tc.query, offsets)
		if !slices.Equal(offsets, tc.want) {
			t.Errorf("%q in %q: got %v, want %v", tc.query, tc.path, offsets, tc.want)
		}
	}
}

func TestMatchCutoff(t *testing.T) {
	files := []Item{{Path: "cmd/rotation.go"}, {Path: "z/main.go"}, {Path: "a/main.go"}, {Path: "b/main.go"}, {Path: "main_test.go"}}
	for limit := range 3 {
		rows, total := Match(t.Context(), files, "main.go", limit)
		want := []Item{{Path: "a/main.go"}, {Path: "b/main.go"}}
		if total != len(files) || !slices.Equal(rows, want[:limit]) {
			t.Fatalf("limit %d: got %v of %d", limit, rows, total)
		}
	}
}

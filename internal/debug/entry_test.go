package debug

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeclarationOnly(t *testing.T) {
	dir := t.TempDir()
	const name = "app.go"
	for _, tc := range []struct {
		source string
		want   bool
	}{
		{"func main() { // comment\n println(1)\n}", true},
		{"func main() { /* comment */ println(1) }", false},
		{"func main() {\n}", false},
		{"func main() { /* " + strings.Repeat("x", entryLookahead) + " */\n println(1) }", false},
		{"println(1)", false},
		{"func main() {\n println(1) }", true},
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("package main\n"+tc.source), 0600); err != nil {
			t.Fatal(err)
		}
		if declarationOnly(t.Context(), dir, name, 2) != tc.want {
			t.Fatalf("unexpected entry for %.40s", tc.source)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if declarationOnly(ctx, dir, name, 2) {
		t.Fatal("advanced after Stop")
	}
}

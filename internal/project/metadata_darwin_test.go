package project

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestProtectMetadata(t *testing.T) {
	for _, tc := range []struct{ kind, reason string }{
		{"read-only", "read-only"}, {"hard link", "hard-linked"},
		{"ACL", "access control list"}, {"xattr", "extended attributes"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "source")
			if err := os.WriteFile(path, []byte("old"), 0644); err != nil {
				t.Fatal(err)
			}
			var err error
			switch tc.kind {
			case "read-only":
				err = os.Chmod(path, 0444)
			case "hard link":
				err = os.Link(path, filepath.Join(dir, "alias"))
			case "ACL":
				err = exec.Command("/bin/chmod", "+a", "everyone allow read", path).Run()
			case "xattr":
				err = exec.Command("/usr/bin/xattr", "-w", "org.turbogo.test", "sentinel", path).Run()
			}
			if err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := Save(path, "new", revision("old"), LF); err == nil || !strings.Contains(err.Error(), tc.reason) {
				t.Errorf("expected %s protection, got %v", tc.kind, err)
			}
			after, err := os.Stat(path)
			if err != nil || !os.SameFile(before, after) || after.Mode() != before.Mode() {
				t.Fatal("changed original", err)
			}
			if data, err := os.ReadFile(path); err != nil || string(data) != "old" {
				t.Fatal(string(data), err)
			}
		})
	}
}

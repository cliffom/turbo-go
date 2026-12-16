//go:build menufixture

package ide

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// TestSubmenuTerminal runs the real event loop on a PTY or physical
// terminal. Only the tagged test executable contains this entry point.
func TestSubmenuTerminal(t *testing.T) {
	isolateState(t)
	t.Chdir(t.TempDir())
	submenuFixture(t, "Edit")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	screen, err := tcell.NewScreen()
	if err != nil {
		t.Fatal(err)
	}
	if err := Run(t.Context(), screen, "", true, false, filepath.Join(filepath.Dir(exe), "gopls")); err != nil {
		t.Fatal(err)
	}
}

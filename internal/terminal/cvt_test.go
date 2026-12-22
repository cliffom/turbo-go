// Package terminal tests the embedded terminal emulator.
package terminal

import (
	"testing"

	"charm.land/cvt"
)

func TestCVT(t *testing.T) {
	em := cvt.NewEmulator(80, 25)
	t.Cleanup(func() {
		if err := em.Close(); err != nil {
			t.Error(err)
		}
	})
	if _, err := em.WriteString("Go"); err != nil {
		t.Fatal(err)
	}
	if cell := em.CellAt(1, 0); cell == nil || cell.Content != "o" {
		t.Fatalf("second cell = %v, want o", cell)
	}
}

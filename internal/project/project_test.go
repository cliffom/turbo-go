package project

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSafeSave(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "existing")
	file, err := New(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = New(dir); err == nil {
		t.Fatal("accepted existing directory")
	}
	if err = os.WriteFile(file, []byte("external\r\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err = Save(file, "overwrite", revision(Starter()), LF); err == nil {
		t.Fatal("overwrote external edit")
	}
	if err = Save(file, "edited\n", revision("external\r\n"), CRLF); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "edited\r\n" {
		t.Fatalf("line endings changed: %q, %v", data, err)
	}
}

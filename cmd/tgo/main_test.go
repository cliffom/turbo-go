package main

import (
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestVersionFlags(t *testing.T) {
	t.Setenv("TERM", "dumb")
	t.Setenv("PATH", "")
	for _, flag := range []string{"--version", "-v"} {
		var out strings.Builder
		if err := run([]string{flag}, &out); err != nil {
			t.Fatal(flag, err)
		}
		if got, want := out.String(), "Turbo Go "+project.IDEVersion()+"\n"; got != want {
			t.Errorf("%s printed %q, want %q", flag, got, want)
		}
	}
}

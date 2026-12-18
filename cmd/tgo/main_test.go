package main

import (
	"os"
	"os/exec"
	"testing"

	"github.com/cliffom/turbo-go/internal/project"
)

func TestVersionFlags(t *testing.T) {
	const childFlag = "TGO_TEST_VERSION_FLAG"
	if arg := os.Getenv(childFlag); arg != "" {
		os.Args = []string{"tgo", arg}
		main()
		os.Exit(0)
	}
	for _, arg := range []string{"--version", "-v"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestVersionFlags$")
		cmd.Env = []string{childFlag + "=" + arg, "PATH=", "TERM=dumb", "HOME=" + t.TempDir()}
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(arg, err)
		}
		if got, want := string(out), "Turbo Go "+project.IDEVersion()+"\n"; got != want {
			t.Errorf("%s printed %q, want %q", arg, got, want)
		}
	}
}

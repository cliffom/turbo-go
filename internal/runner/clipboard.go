package runner

import (
	"context"
	"os"
	"os/exec"
	"strings"
)

// Clipboard reads plain text from macOS or writes the supplied selection.
// Only the child process receives the UTF-8 locale.
func Clipboard(ctx context.Context, selection *string) (string, error) {
	path := "/usr/bin/pbpaste"
	if selection != nil {
		path = "/usr/bin/pbcopy"
	}
	cmd := exec.CommandContext(ctx, path)
	cmd.Env = append(os.Environ(), "LC_ALL=en_US.UTF-8")
	if selection != nil {
		cmd.Stdin = strings.NewReader(*selection)
		return "", cmd.Run()
	}
	data, err := cmd.Output()
	return string(data), err
}

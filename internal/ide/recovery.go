package ide

import (
	"errors"
	"strings"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/project"
)

// Keep the complete diagnostic on its own row so Enter still recognizes
// source positions and Explain can show the original text at 40 columns.
func setupMessage(err error, fallback string) string {
	raw := err.Error()
	var launch debug.LaunchError
	var next string
	switch {
	case errors.As(err, &launch):
		next = commandByID(cmdRun).shortcut() + " Run without debugging"
		if advice := debugAdvice(string(launch)); advice != "" {
			next = advice + "\n" + next
		}
	case errors.Is(err, project.ErrNoCommand):
		next = "Open a project with package main\n" + setupRoute(cmdOpenWorkspace)
	case strings.Contains(raw, "requires go >=") && strings.Contains(raw, "(running go "):
		next = "This project needs newer Go.\nThe bundled SDK cannot upgrade.\nBuild with a compatible SDK\noutside Turbo Go."
	case strings.Contains(raw, "module lookup disabled by GOPROXY=off"):
		next = "Go module lookup is off.\nUse a populated module cache\nor vendor the dependencies."
	case strings.Contains(raw, "go: downloading ") && strings.Contains(raw, `Get "`):
		next = "Check the module proxy connection.\nUse a populated module cache\nor vendor the dependencies."
	case strings.Contains(raw, "no required module provides package") || strings.Contains(raw, "missing go.sum entry for module"):
		next = "Check the import and go.mod.\nPrepare dependencies outside\nTurbo Go before rebuilding."
	case errors.Is(err, errMissing):
		next = setupRoute(cmdTarget)
	case fallback != "":
		next = fallback
	default:
		return raw
	}
	return next + "\n" + raw
}

func scanAdvice() string {
	return "Scan failed. Read the error,\nfix it and retry Select Target.\n" + setupRoute(cmdTarget)
}

func debugAdvice(message string) string {
	reason := strings.ToLower(message)
	switch {
	case strings.Contains(reason, "debugserver or lldb-server not found"), strings.Contains(reason, "/debugserver: no such file or directory"):
		return "Apple debugserver missing.\nCheck Xcode or install Apple's\nCommand Line Tools."
	case strings.Contains(reason, "/debugserver: permission denied"):
		return "Check file permissions for\nApple's debugserver."
	case strings.Contains(reason, "not allowed to attach"), strings.Contains(reason, "developer tools access denied"), strings.Contains(reason, "not authorized to debug"):
		return "Debugging access denied.\nCheck Developer Tools access\nfor your terminal in macOS."
	}
	return ""
}

func setupRoute(id commandID) string {
	c := commandByID(id)
	return c.menuKeys() + " " + c.label
}

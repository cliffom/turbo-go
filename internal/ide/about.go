package ide

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/cliffom/turbo-go/internal/project"
)

func (a *app) openAbout() {
	a.dialogState = dialogState{prompt: promptAbout, navigationOwner: a.inputOwner()}
	// The bundle belongs to the process. Reopening About while the first
	// read is pending shares the same request, even across workspace changes.
	if a.bundleVersions != nil || a.versionResult != nil || a.graphicsBundle == "" {
		return
	}
	dir, quit := filepath.Dir(a.graphicsBundle), a.quit
	result := make(chan project.BundleVersions)
	a.versionResult = result
	a.scans.Go(func() {
		versions := project.ReadBundleVersions(dir)
		select {
		case result <- versions:
		case <-quit:
		}
	})
}

func (a *app) aboutForm() form {
	const width = 42
	inner := a.formInner(width)
	center := func(text string) string {
		return strings.Repeat(" ", max(0, (inner-widthOf(text))/2)) + text
	}
	versions := a.bundleVersions
	if versions == nil {
		versions = &project.BundleVersions{}
	}
	row := func(label, version string) string {
		if version == "" {
			version = "unavailable"
			if a.versionResult != nil {
				version = "…"
			}
		}
		return fmt.Sprintf("%-16s%s", label, version)
	}
	f := form{
		formState: &a.formState, title: commandByID(cmdAbout).label, width: width,
		lines: []string{
			center("Turbo Go"),
			center("Michael Clifford (@cliffom)"),
			center("A Suite Potato Spud"),
			"",
			row("IDE", project.IDEVersion()),
			row("Bundled Go SDK", versions.Go),
			row("gopls", versions.Gopls),
			row("Delve", versions.Delve),
			row("Turbo Graphics", versions.Graphics),
		},
		buttons: []formButton{{markedLabel("&OK"), a.cancelDialog}, a.helpButton()},
	}
	if _, h := a.screen.Size(); len(f.lines) > formBodyRows(h) {
		f.title += " Turbo Go"
		f.lines = append(f.lines[1:3], f.lines[4:]...)
	}
	return f
}

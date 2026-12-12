package ide

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/cliffom/turbo-go/internal/project"
)

var diagnostic = regexp.MustCompile(`^(?i)(.+?\.go):(\d+)(?::(-?\d+))?:\s*(.*)$`)

func (a *app) messages(msg string) {
	a.failedPath = ""
	a.view = "Messages"
	a.messageDir = filepath.Dir(a.current().path)
	a.items = strings.Split(strings.TrimSpace(msg), "\n")
	a.selected, a.messageOffset = 0, 0
	// A typo can make a previously used import or variable appear unused.
	// Prefer the actionable error, leaving secondary diagnostics selectable.
	found := false
	for i, s := range a.items {
		if !diagnostic.MatchString(s) {
			continue
		}
		if !found {
			a.selected = i
			found = true
		}
		if !strings.Contains(s, "not used") {
			a.selected = i
			break
		}
	}
}

func (a *app) gotoMessage() {
	if a.job != nil || a.selected < 0 || a.selected >= len(a.items) {
		return
	}
	m := diagnostic.FindStringSubmatch(a.items[a.selected])
	if m == nil {
		a.status = "Select a source location or press Esc"
		return
	}
	line, err := strconv.Atoi(m[2])
	col := 1
	if err == nil && m[3] != "" {
		col, err = strconv.Atoi(m[3])
	}
	if err != nil || line < 1 || col < 1 {
		a.status = "Invalid source position"
		return
	}
	a.navigate(location{path: project.LocationPath(a.messageDir, m[1]), line: line, byteCol: col, status: m[4]})
}

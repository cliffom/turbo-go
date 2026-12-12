package ide

import (
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var diagnostic = regexp.MustCompile(`^(.+?\.go):(\d+)(?::(\d+))?:\s*(.*)$`)

func (a *app) messages(msg string) {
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
	m := diagnostic.FindStringSubmatch(a.items[a.selected])
	if m == nil {
		a.view = ""
		return
	}
	path := m[1]
	if !filepath.IsAbs(path) {
		path = filepath.Join(a.messageDir, path)
	}
	if path != a.current().path {
		if err := a.open(path); err != nil {
			a.status = err.Error()
			return
		}
	}
	line, _ := strconv.Atoi(m[2])
	col, _ := strconv.Atoi(m[3])
	a.current().Jump(line, col)
	a.view = ""
	a.status = m[4]
}

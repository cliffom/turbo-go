package ide

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/cliffom/turbo-go/internal/project"
)

var diagnostic = regexp.MustCompile(`^(?i)(.+?\.go):(\d+)(?::(-?\d+))?:\s*(.*)$`)

func (a *app) messages(msg string) {
	a.stopPreview()
	a.interruptNavigation()
	a.useProblems = false
	a.failedPath = ""
	a.view = viewMessages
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
	loc, reason := a.messageLocation(a.selected)
	if reason != "" {
		a.status = reason
		return
	}
	a.navigate(loc)
}

func (a *app) messageLocation(index int) (location, string) {
	m := diagnostic.FindStringSubmatch(a.items[index])
	if m == nil {
		return location{}, "Select a source location or press Esc"
	}
	line, err := strconv.Atoi(m[2])
	col := 1
	if err == nil && m[3] != "" {
		col, err = strconv.Atoi(m[3])
	}
	if err != nil || line < 1 || col < 1 {
		return location{}, "Invalid source position"
	}
	return location{path: project.LocationPath(a.messageDir, m[1]), line: line, byteCol: col, status: m[4]}, ""
}

// A single pass may span multiple file reads. Commit the list selection
// only after landing on a usable position.
type diagnosticWalk struct {
	index, step, remaining int
	wrapped                bool
}

func (w *diagnosticWalk) advance(n int) bool {
	if w.remaining <= 0 {
		return false
	}
	w.remaining--
	w.index += w.step
	if w.index < 0 || w.index >= n {
		w.wrapped = true
		w.index = (w.index + n) % n
	}
	return true
}

func (w diagnosticWalk) status(name string, n int, msg string) string {
	prefix := fmt.Sprintf("%s %d/%d", name, w.index+1, n)
	if w.wrapped {
		prefix += " wrapped"
	}
	return prefix + " • " + strings.SplitN(msg, "\n", 2)[0]
}

// Refit on every resize so a narrow tile keeps the index and wrap notice.
func fitProblemStatus(status string, width int) string {
	const name = "Live Problems "
	rest, ok := strings.CutPrefix(status, name)
	if !ok {
		return status
	}
	prefix, _, ok := strings.Cut(rest, " • ")
	if !ok || len(name)+len(prefix) <= width {
		return status
	}
	if len("Live ")+len(prefix) <= width {
		return "Live " + rest
	}
	if len(prefix) > width && strings.HasSuffix(prefix, " wrapped") {
		return "wrapped " + strings.TrimSuffix(prefix, " wrapped")
	}
	return rest
}

func (a *app) stepDiagnostic(step int) {
	a.interruptNavigation()
	if !a.useProblems {
		a.stepMessage(diagnosticWalk{index: a.selected, step: step, remaining: len(a.items)})
		return
	}
	rows := a.problems()
	index, found := a.lang.problemIndex(rows)
	if !found && step > 0 {
		// Advancing from the gap should visit the row that replaced it.
		index--
	}
	w := diagnosticWalk{index: index, step: step, remaining: len(rows)}
	for w.advance(len(rows)) {
		entry := rows[w.index]
		if a.landProblem(entry) {
			a.lang.selectProblem(rows, w.index)
			a.lang.offset = 0
			a.status = w.status(viewProblems, len(rows), entry.diagnostic.Message)
			return
		}
	}
	a.status = "Live Problems • No usable location"
}

func (a *app) stepMessage(w diagnosticWalk) {
	for w.advance(len(a.items)) {
		loc, reason := a.messageLocation(w.index)
		if reason != "" {
			continue
		}
		loc.status = w.status(viewMessages, len(a.items), loc.status)
		loc.walk = &w
		if d := a.exactPath(loc.path); d != nil {
			if !d.Jump(loc.line, loc.byteCol) {
				continue
			}
			a.finishLocation(navigation{location: loc}, d, true)
			return
		}
		a.navigate(loc)
		return
	}
	a.status = "Messages • No usable location"
}

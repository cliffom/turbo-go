package ide

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rivo/uniseg"
)

func (w *workspace) cycle(delta int) {
	index := slices.Index(w.windows, w.current())
	w.raise(w.windows[(index+delta+len(w.windows))%len(w.windows)])
}

// Show the shortest unique path suffix when basenames collide.
func (w *workspace) windowName(d *document) string {
	name := d.name()
	if d.path != "" {
		for _, other := range w.windows {
			if other == d || other.path == "" {
				continue
			}
			for strings.HasSuffix(other.path, "/"+name) && name != d.path {
				parent := strings.TrimSuffix(d.path, "/"+name)
				if parent == "" {
					break
				}
				name = filepath.Join(filepath.Base(parent), name)
			}
		}
	}
	if d.dirty() {
		name += " *"
	}
	return name
}

func (a *app) menuSize() int {
	m := menus[a.menu]
	n := len(m.commands)
	if m.name == "Window" {
		n += len(a.windows)
	}
	return n
}

func (a *app) chooseWindow(index int) {
	if a.job != nil || index < 0 || index >= len(a.windows) {
		return
	}
	a.lang.preview = nil
	a.raise(a.windows[index])
	a.menu = -1
	a.view, a.status = "", ""
}

// The window list follows the static commands. Scroll it independently so the
// command keys remain visible even when there are more files than rows.
func (a *app) windowList(start, y, width, rows int) {
	selection := a.item - len(menus[a.menu].commands)
	first := max(0, min(selection-rows+1, len(a.windows)-rows))
	divider := strings.Repeat("─", width-2)
	a.put(start, y, width, "├"+divider+"┤", a.palette[menuText])
	count := fmt.Sprintf(" %d open ", len(a.windows))
	if len(a.windows) > rows {
		count = fmt.Sprintf(" %d–%d / %d ", first+1, first+rows, len(a.windows))
	}
	a.put(start+2, y, width-4, count, a.palette[menuText])
	for i, d := range a.windows[first : first+rows] {
		row := y + 1 + i
		a.menuRow(start+1, row, width-2, len(menus[a.menu].commands)+first+i)
		st := a.palette[menuText]
		if d == a.current() {
			st = st.Bold(true)
		}
		if a.job != nil {
			st = a.palette[unavailable]
		}
		if first+i == selection {
			st = a.palette[selection]
		}
		a.fill(start+1, row, width-2, st)
		if first+i == selection {
			a.put(start+1, row, 1, "›", st)
		}
		if d == a.current() {
			a.put(start+2, row, 1, "✓", st)
		}
		number := fmt.Sprintf("%2d", first+i+1)
		a.put(start+4, row, 3, number, st)
		a.put(start+8, row, width-10, shortName(a.windowName(d), width-10), st)
	}
}

// Trim directories before the filename, preserving complete display cells.
func shortName(name string, limit int) string {
	// put renders zero-width clusters (including tabs) as one space.
	g := uniseg.NewGraphemes(name)
	width := 0
	for g.Next() {
		width += max(1, g.Width())
	}
	if width <= limit {
		return name
	}
	g.Reset()
	for width >= limit && g.Next() {
		width -= max(1, g.Width())
		name = name[len(g.Str()):]
	}
	return "…" + name
}

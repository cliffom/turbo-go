package ide

import (
	"fmt"
	"image"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/rivo/uniseg"
)

func (w *workspace) cycle(delta int) {
	index := slices.Index(w.windows, w.current())
	w.raise(w.windows[(index+delta+len(w.windows))%len(w.windows)])
}

// Show the shortest unique path suffix when basenames collide.
func (w *workspace) windowPath(d *document) string {
	name := d.name()
	if d.path != "" {
		for _, other := range w.windows {
			if other == d {
				continue
			}
			path := other.path
			if path == "" {
				// Drafts keep their bare names. Qualify a saved namesake.
				path = "/" + other.name()
			}
			for strings.HasSuffix(path, "/"+name) && name != d.path {
				parent := strings.TrimSuffix(d.path, "/"+name)
				if parent == "" {
					return d.path
				}
				name = filepath.Join(filepath.Base(parent), name)
			}
		}
	}
	return name
}

func (w *workspace) windowName(d *document) string {
	name := w.windowPath(d)
	if d.dirty() {
		name += " *"
	}
	return name
}

func (a *app) menuSize() int {
	m := a.activeMenu()
	n := len(m.commands)
	if a.menuParent == nil {
		n += a.windowCount(*m)
	}
	return n
}

func (a *app) windowCount(m menu) int {
	if m.name == "Window" {
		return len(a.windows)
	}
	return 0
}

func (a *app) chooseWindow(index int) {
	if a.job != nil || index < 0 || index >= len(a.windows) {
		return
	}
	a.stopPreview()
	a.lang.preview = nil
	a.raise(a.windows[index])
	a.closeMenus()
	a.view, a.status = "", ""
}

func (a *app) windowTitle(d *document, r image.Rectangle, st tcell.Style) {
	right := r.Max.X - 2
	if n := slices.Index(a.windows, d); n >= 0 && len(a.windows) > 1 {
		count := fmt.Sprintf(" %d/%d ", n+1, len(a.windows))
		right -= len(count)
		a.put(right, r.Min.Y, len(count), count, st)
		right--
	}
	suffix := ""
	if d.dirty() {
		suffix = " *"
	}
	if a.sourceReadOnly() {
		suffix += " [read only]"
	}
	limit := right - r.Min.X - 2
	room := limit - 2 - len(suffix)
	prefix := ""
	if d == a.active() && a.workspaceName != "" {
		const separator = " • "
		// Reserve at least half of a narrow title for the source name.
		if available := (room - widthOf(separator)) / 2; available > 0 {
			prefix = middleName(a.workspaceName, available) + separator
		}
	}
	title := " " + prefix + a.windowLabel(d, room-widthOf(prefix)) + suffix + " "
	width := uniseg.StringWidth(title)
	a.put(min(r.Min.X+(r.Dx()-width)/2, right-width), r.Min.Y, limit, title, st)
}

func prefixCells(s string, n int) string {
	end, _ := leadingCells(s, n)
	return s[:end]
}

func middleName(s string, n int) string {
	if uniseg.StringWidth(s) <= n {
		return s
	}
	head := prefixCells(s, n/2)
	return head + shortName(s, n-uniseg.StringWidth(head))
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

// Keep the distinguishing part of a long directory even when both ends match.
func (a *app) windowLabel(d *document, limit int) string {
	name := a.windowPath(d)
	if widthOf(name) <= limit {
		return name
	}
	at := 0
	for _, other := range a.windows {
		if other != d && other.name() == d.name() {
			at = max(at, commonStart(name, a.windowPath(other)))
		}
	}
	if at > 0 {
		return excerpt(name, at, limit, true)
	}
	return middleName(name, limit)
}

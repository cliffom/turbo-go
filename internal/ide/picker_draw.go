package ide

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/rivo/uniseg"
)

func pickerRows(h int) int { return max(1, min(15, h-10)) }

func (a *app) drawPicker(w, h int) {
	p := a.picker
	rows := pickerRows(h)
	width := min(w-6, 74)
	if a.prompt == "target" {
		rows = min(rows, max(1, len(p.rows)))
	}
	x, y := (w-width)/2, (h-rows-6)/2
	base := a.palette[dialogText]
	a.box(x, y, width, rows+6, " "+commandByID(a.prompt).label+" ", base, raisedFrame)
	label, heading := "Path", "Folders and files"
	if a.prompt == "quick" {
		label, heading = "Find", "Project files"
	}
	switch a.prompt {
	case "target":
		a.screen.HideCursor()
		a.put(x+2, y+1, width-4, shortName(p.root, width-4), base)
		a.put(x+2, y+2, width-4, "Use this target in all windows", base)
		heading = "Go commands"
	case "recent":
		a.screen.HideCursor()
		a.put(x+2, y+1, width-4, "Recent files and projects", base.Bold(true))
		a.put(x+2, y+2, width-4, "Del removes a history entry", base)
		heading = "Last opened"
	default:
		a.put(x+2, y+1, width-4, shortName(p.root, width-4), base)
		a.put(x+2, y+2, 4, label, base.Bold(true))
		a.inputField(x+7, y+2, width-9)
	}
	count := fmt.Sprintf("%d", p.total)
	if len(p.rows) > 0 {
		count = fmt.Sprintf("%d / %d", p.index+1, p.total)
	}
	if a.results != nil {
		count = "Scanning…"
		if a.prompt == "quick" && p.files != nil {
			count = "Matching…"
		}
	}
	a.put(x+1, y+3, width-2, strings.Repeat("─", width-2), base)
	a.put(x+2, y+3, width-16, " "+heading+" ", base)
	cells := uniseg.StringWidth(count)
	a.put(x+width-cells-4, y+3, cells+2, " "+count+" ", base)
	first := max(0, p.index-rows+1)
	for i, item := range p.rows[first:min(len(p.rows), first+rows)] {
		row := y + 4 + i
		st := base
		if first+i == p.index && (a.prompt != "open" || len(a.input) == 0 || p.useRow) {
			st = a.palette[selection]
			a.fill(x+1, row, width-2, st)
			a.put(x+1, row, 1, "›", st)
		}
		name := item.Path
		if item.Dir {
			name += string(filepath.Separator)
		}
		start := x + 3
		if a.prompt == "target" {
			start += 2
			if p.targets[first+i] == a.target {
				a.put(x+3, row, 1, "✓", st)
			}
		}
		if a.prompt == "recent" {
			kind := "File"
			if item.Dir {
				kind = "Project"
			}
			a.put(start, row, 7, kind, st.Bold(item.Dir))
			start += 8
		}
		size := x + width - 2 - start
		a.put(start, row, size, shortName(name, size), st.Bold(item.Dir))
	}
	if len(p.rows) == 0 && a.results == nil && a.problem == "" {
		message := "Empty folder"
		switch a.prompt {
		case "quick":
			message = "No matches"
		case "recent":
			message = "No recent files or projects"
		}
		a.put(x+3, y+4, width-6, message, base)
	}
	note := "Type or paste a path, or select a row"
	switch a.prompt {
	case "target":
		note = "Enter selects • Esc cancels"
		if a.results != nil {
			note = "Esc cancels discovery"
		}
		if a.pending != "" {
			note = "Enter selects and starts " + commandByID(a.pending).label
		}
	case "quick":
		note = "Type letters in order to match a path"
		if p.total > len(p.rows) {
			note = "Top 100 shown • type more to narrow"
		}
		if p.skipped > 0 {
			note = fmt.Sprintf("%d unreadable folders skipped", p.skipped)
		}
	case "recent":
		note = "Enter reopens the selected file or project"
	}
	if a.problem != "" {
		note = "! " + a.problem
		base = a.palette[diagnosticText].Bold(true)
	}
	a.put(x+2, y+rows+4, width-4, note, base)
}

package ide

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/rivo/uniseg"
)

// Return the byte offset of the first difference. Round to whole display
// cells when clipping, even when the difference is inside a grapheme.
func commonStart(a, b string) int {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return i
}

func leadingCells(s string, width int) (end, cells int) {
	g := uniseg.NewGraphemes(s)
	for g.Next() && cells+max(1, g.Width()) <= width {
		cells += max(1, g.Width())
		_, end = g.Positions()
	}
	return end, cells
}

// A near neighbour may differ late in the name while another group
// differs at the start. Keep both clues when clipping around the change.
func nameExcerpt(s string, at, width int) string {
	end, cells := leadingCells(s, min(12, width/3))
	if at <= end {
		return excerpt(s, at, width, true)
	}
	return s[:end] + excerpt(s[end:], at-end, width-cells, true)
}

const minExcerptWidth = 5

// Keep a few cells of context before the difference, then show as much
// of the change as fits. Paths also reserve space for the filename suffix.
func excerpt(s string, at, width int, path bool) string {
	if widthOf(s) <= width {
		return s
	}
	if width < minExcerptWidth {
		return shortName(s, width)
	}
	g := uniseg.NewGraphemes(s)
	start := 0
	for g.Next() {
		_, end := g.Positions()
		if end > at {
			break
		}
		start = end
	}
	rest := s[start:]
	left := shortName(s[:start], max(width/3, width-widthOf(rest)))
	room := width - widthOf(left)
	if widthOf(rest) <= room {
		return left + rest
	}
	if path {
		label, _ := clipPath(rest, room)
		return left + label
	}
	end, _ := leadingCells(rest, room-1)
	return left + rest[:end] + "…"
}

// Shorten paths together. Suppress runs of common directories, keeping
// each differing component (for example, client/…/prod/…/settings.json).
// Cache one layout for each bounded list and rebuild it on resize.
type pathLabels struct {
	width int
	rows  []string
	edits map[int][]pathEdit
}

func (l *pathLabels) label(index, count, width int, item func(int) (prefix, path, location string)) string {
	if l.width == width && len(l.rows) == count {
		return l.rows[index]
	}
	l.width, l.rows = width, make([]string, count)
	clear(l.edits)
	type entry struct {
		prefix, name, suffix, base string
	}
	entries := make([]entry, count)
	groups := make(map[string][]string)
	for i := range count {
		prefix, name, suffix := item(i)
		dir, base := filepath.Split(name)
		entries[i] = entry{prefix, name, suffix, base}
		parts := strings.Split(dir, "/")
		common, ok := groups[base]
		if !ok {
			groups[base] = parts
			continue
		}
		common = common[:min(len(common), len(parts))]
		for j := range common {
			if common[j] != parts[j] {
				common[j] = ""
			}
		}
		groups[base] = common
	}
	owners := make(map[string]string)
	for i, e := range entries {
		label := e.name
		if widthOf(label)+len(e.suffix) > width {
			compact, edits := compactPath(e.name, groups[e.base], width-len(e.suffix)-len(e.prefix), l.edits != nil)
			label = e.prefix + compact
			if l.edits != nil {
				l.edits[i] = edits
			}
		}
		l.rows[i] = label
		if prev, ok := owners[label]; ok && prev != e.name {
			owners[label] = ""
		} else {
			owners[label] = e.name
		}
	}
	// Even the distinguishing components can exceed a compact column.
	// Number only ambiguous rows, leaving the location suffix intact.
	for i, label := range l.rows {
		e := entries[i]
		if owners[label] == "" {
			id := "#" + strconv.Itoa(i+1) + " "
			tail := shortName(e.name, width-len(id)-len(e.suffix))
			label = id + tail
			if l.edits != nil {
				l.edits[i] = []pathEdit{prefixEdit(e.name, tail, len(id))}
			}
		}
		l.rows[i] = label + e.suffix
	}
	return l.rows[index]
}

// Each edit replaces [start,end) in the preceding layout with added bytes.
// Record clipping as it happens so repeated names and literal ellipses
// cannot be mistaken for the characters hidden by the layout.
type pathEdit struct {
	start, end, added int
}

func prefixEdit(name, tail string, prefix int) pathEdit {
	if tail == name {
		return pathEdit{added: prefix}
	}
	return pathEdit{0, len(name) - len(tail) + len("…"), prefix + len("…")}
}

func (l *pathLabels) visibleOffsets(index int, offsets []int) []int {
	for _, edit := range l.edits[index] {
		kept := offsets[:0]
		for _, pos := range offsets {
			switch {
			case pos < edit.start:
				kept = append(kept, pos)
			case pos >= edit.end:
				kept = append(kept, pos-edit.end+edit.start+edit.added)
			}
		}
		offsets = kept
	}
	return offsets
}

func compactPath(name string, common []string, room int, track bool) (string, []pathEdit) {
	if widthOf(name) <= room {
		return name, nil
	}
	parts := strings.Split(name, "/")
	var compact []string
	var edits []pathEdit
	pos := 0
	for j, part := range parts {
		if part != "" && j < len(common) && part == common[j] {
			if len(compact) == 0 || compact[len(compact)-1] != "…" {
				compact = append(compact, "…")
				if track {
					edits = append(edits, pathEdit{pos, pos + len(part), len("…")})
				}
				pos += len("…") + 1
			} else if track {
				edits = append(edits, pathEdit{pos - 1, pos + len(part), 0})
			}
			continue
		}
		compact = append(compact, part)
		pos += len(part) + 1
	}
	if len(compact) == 2 && compact[0] == "…" {
		edits = nil
	} else {
		name = strings.Join(compact, "/")
	}
	if widthOf(name) <= room {
		return name, edits
	}
	if room < minExcerptWidth {
		tail := shortName(name, room)
		if track {
			edits = append(edits, prefixEdit(name, tail, 0))
		}
		return tail, edits
	}
	label, edit := clipPath(name, room)
	if track {
		edits = append(edits, edit)
	}
	return label, edits
}

func clipPath(name string, room int) (string, pathEdit) {
	head, cells := leadingCells(name, max(2, room/2))
	tail := shortName(name[head:], room-cells)
	edit := prefixEdit(name[head:], tail, 0)
	edit.start += head
	edit.end += head
	return name[:head] + tail, edit
}

func replacementHistory(items []string) func(int, int) string {
	// Compare the displayed literals once per dropdown, including escapes.
	values := make([]string, len(items))
	diff := make([]int, len(items))
	for i, text := range items {
		q := strconv.Quote(text)
		values[i] = q[1 : len(q)-1]
		for j := range i {
			n := commonStart(values[i], values[j])
			diff[i], diff[j] = max(diff[i], n), max(diff[j], n)
		}
	}
	return func(i, width int) string {
		if values[i] == "" {
			return "Delete"
		}
		return `"` + excerpt(values[i], diff[i], width-2, false) + `"`
	}
}

func queryLine(query string, width int) string {
	q := strconv.Quote(query)
	return `Find: "` + excerpt(q[1:len(q)-1], 0, width-8, false) + `"`
}

// Reserve the closing bracket even when the match alone fills the row.
func matchExcerpt(before, match, after string, width int) string {
	left := shortName(before, width/4)
	value := excerpt(match, 0, width-widthOf(left)-2, false)
	line := left + "[" + value + "]"
	end, _ := leadingCells(after, width-widthOf(line))
	return line + after[:end]
}

func replacementSummary(from, to string, width int) string {
	literal := func(value string) string {
		q := strconv.Quote(value)
		return q[1 : len(q)-1]
	}
	old := literal(from)
	if to == "" {
		return `Delete "` + excerpt(old, 0, width-9, false) + `"`
	}
	next := literal(to)
	at := commonStart(old, next)
	available := width - 7 // four quotes and the spaced arrow
	left := min(widthOf(old), max(available/2, available-widthOf(next)))
	return `"` + excerpt(old, at, left, false) + `" → "` + excerpt(next, at, available-left, false) + `"`
}

package editor

import "strings"

// ToggleComment removes one // prefix if every nonblank line has one.
// Otherwise it adds a layer to the whole block, including existing comments.
func (b *Buffer) ToggleComment() {
	first, last := b.touchedLines()
	remove := true
	for _, line := range b.lines[first : last+1] {
		text := strings.TrimLeft(line, " \t")
		if text != "" && !strings.HasPrefix(text, "//") {
			remove = false
			break
		}
	}

	selected := b.Selected()
	reverse := comparePosition(b.Anchor(), Position{b.row, b.col}) > 0
	changed := false
	col := b.col
	for i := first; i <= last; i++ {
		line := b.lines[i]
		text := strings.TrimLeft(line, " \t")
		if text == "" {
			continue
		}
		if !changed {
			b.record()
			changed = true
		}
		indent := len(line) - len(text)
		if remove {
			text = strings.TrimPrefix(text[2:], " ")
		} else {
			text = "// " + text
		}
		b.lines[i] = line[:indent] + text
		// Only ASCII markers change. Leave a cursor in the indentation alone.
		if i == b.row && col >= indent {
			col = max(indent, col+len(b.lines[i])-len(line))
		}
	}
	if !changed {
		return
	}
	if selected {
		b.selectLines(first, last, reverse)
	} else {
		b.Move(b.row, col)
	}
}

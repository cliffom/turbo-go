package ide

import (
	"image"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// All intervals are half-open rune columns. Only the first row owns Problem
// Details and the fallback marker, even when the underline spans several rows.
type diagnosticLine []diagnosticSpan

type diagnosticSpan struct {
	lo, hi    int
	needsFlag bool
	severity  int
	kind      tcell.UnderlineStyle
	color     tcell.Color
}

func (a *app) diagnosticLines(d *document, first, rows int) map[int]diagnosticLine {
	if len(d.problems) == 0 {
		return nil
	}
	lines := make(map[int]diagnosticLine)
	limit := min(first+rows, d.Len())
	for _, p := range d.problems {
		row := p.Range.Start.Line
		if row < 0 || row >= limit || max(row, p.Range.End.Line) < first {
			continue
		}
		start, validStart := bufferPosition(d, p.Range.Start)
		end, validEnd := bufferPosition(d, p.Range.End)
		if a.underlineStyle == tcell.UnderlineStyleNone || !validStart || !validEnd ||
			start.Row > end.Row || start.Row == end.Row && start.Col >= end.Col {
			if row >= first {
				lines[row] = append(lines[row], diagnosticSpan{needsFlag: true})
			}
			continue
		}
		s := a.diagnosticSpan(p.Severity)
		for i := max(row, first); i <= end.Row && i < limit; i++ {
			s.needsFlag = i == row
			s.lo = 0
			if i == row {
				s.lo = start.Col
			}
			s.hi = end.Col
			if i != end.Row {
				s.hi = utf8.RuneCountInString(d.Line(i))
			}
			if i == row || s.hi > s.lo {
				lines[i] = append(lines[i], s)
			}
		}
	}
	return lines
}

func (a *app) diagnosticSpan(severity int) diagnosticSpan {
	r, kind := diagnosticError, a.underlineStyle
	switch severity {
	case 2:
		r = diagnosticWarning
	case 3:
		r = diagnosticInfo
	case 4:
		r = diagnosticHint
		if kind == tcell.UnderlineStyleCurly {
			kind = tcell.UnderlineStyleDotted
		}
	default:
		severity = 1
	}
	return diagnosticSpan{severity: severity, kind: kind, color: a.palette[r].GetUnderlineColor()}
}

// A grapheme gets one underline. Lower LSP severity numbers take priority,
// independent of the order in which the server reports overlapping problems.
func (l diagnosticLine) style(st tcell.Style, lo, hi int) (tcell.Style, bool) {
	var best diagnosticSpan
	for _, s := range l {
		if s.lo < hi && lo < s.hi && (best.severity == 0 || s.severity < best.severity) {
			best = s
		}
	}
	if best.severity == 0 {
		return st, false
	}
	// A paused frame can use the diagnostic color as its background.
	// Reset just the underline color to follow the contrasting foreground.
	if st.Background(best.color) == st {
		best.color = tcell.ColorReset
	}
	return st.Underline(best.kind, best.color), true
}

// Only visible underlines suppress a flag. Cascaded windows can leave
// the gutter exposed while covering part or all of the source.
func (l diagnosticLine) reveal(lo, hi int) {
	for i, s := range l {
		if s.lo < hi && lo < s.hi {
			l[i].needsFlag = false
		}
	}
}

func (l diagnosticLine) fallback() bool {
	for _, s := range l {
		if s.needsFlag {
			return true
		}
	}
	return false
}

// Wide glyphs need their whole cell span. A tab is painted as individual
// spaces so even one uncovered cell carries the underline.
func underlineVisible(above []image.Rectangle, y, from, to int, tab bool) bool {
	for x := from; x < to; x++ {
		covered := false
		for _, r := range above {
			if image.Pt(x, y).In(r) {
				covered = true
				break
			}
		}
		if tab && !covered {
			return true
		}
		if !tab && covered {
			return false
		}
	}
	return !tab
}

package editor

import (
	"iter"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match identifies the original text in a half-open, single-line rune range.
type Match struct {
	Start, End Position
	Text       string
}

// Matcher is an immutable literal query. The prefix table lets navigation
// find overlapping matches without retrying long prefixes on each rune.
type Matcher struct {
	pattern     []rune
	prefix      []int
	fold, whole bool
}

// Literal compiles a query using Unicode simple case folding when requested.
func Literal(query string, fold, whole bool) Matcher {
	m := Matcher{pattern: []rune(query), fold: fold, whole: whole}
	m.prefix = make([]int, len(m.pattern))
	for i, r := range m.pattern {
		m.pattern[i] = m.key(r)
		if i > 0 {
			m.prefix[i] = m.advance(m.prefix[i-1], m.pattern[i])
		}
	}
	return m
}

func (m Matcher) key(r rune) rune {
	if m.fold {
		// SimpleFold cycles in ascending order, wrapping to the smallest rune.
		for next := unicode.SimpleFold(r); next > r; next = unicode.SimpleFold(r) {
			r = next
		}
	}
	return r
}

func (m Matcher) advance(n int, r rune) int {
	for n > 0 && m.pattern[n] != r {
		n = m.prefix[n-1]
	}
	if m.pattern[n] == r {
		n++
	}
	return n
}

// Matches yields candidates in source order, testing word boundaries against
// the full original line even when a caller limits the search to a selection.
func (m Matcher) Matches(row int, line string) iter.Seq[Match] {
	return func(yield func(Match) bool) {
		if len(m.pattern) == 0 || !utf8.ValidString(line) {
			return
		}
		runes := []rune(line)
		// Move a byte window alongside the rune positions. Slicing the
		// source avoids copying the entire query for every overlapping hit.
		n, left, right := 0, 0, 0
		for i, r := range runes {
			right += utf8.RuneLen(r)
			if i >= len(m.pattern) {
				left += utf8.RuneLen(runes[i-len(m.pattern)])
			}
			n = m.advance(n, m.key(r))
			if n != len(m.pattern) {
				continue
			}
			lo, hi := i+1-n, i+1
			n = m.prefix[n-1]
			if m.whole && (lo > 0 && WordRune(runes[lo-1]) || hi < len(runes) && WordRune(runes[hi])) {
				continue
			}
			if !yield(Match{Position{row, lo}, Position{row, hi}, line[left:right]}) {
				return
			}
		}
	}
}

// ShowMatch reveals a result without making it a destructive selection.
func (b *Buffer) ShowMatch(m Match) {
	b.Move(m.Start.Row, m.Start.Col)
	b.match = m.End.Col - m.Start.Col
}

// ClearMatch removes a search highlight without disturbing a restored selection.
func (b *Buffer) ClearMatch() { b.match = 0 }

// PreviewMatch temporarily reveals a proposal. The returned function restores
// the complete selection or previous highlight if the text is still current.
func (b *Buffer) PreviewMatch(m Match) func() {
	row, col, anchor, match, version := b.row, b.col, b.anchor, b.match, b.version
	b.ShowMatch(m)
	return func() {
		if b.version == version {
			b.row, b.col, b.anchor, b.match = row, col, anchor, match
		}
	}
}

// ReplaceMatches applies sorted, non-overlapping ranges as one undo entry.
// Build each changed line once, validating the entire plan before recording.
func (b *Buffer) ReplaceMatches(matches []Match, replacement string) bool {
	if strings.ContainsRune(replacement, '\n') {
		return false
	}
	changed := map[int]string{}
	for len(matches) > 0 {
		row := matches[0].Start.Row
		if row < 0 || row >= b.Len() {
			return false
		}
		line := []rune(b.lines[row])
		var out strings.Builder
		col := 0
		for len(matches) > 0 && matches[0].Start.Row == row {
			m := matches[0]
			lo, hi := m.Start.Col, m.End.Col
			if m.End.Row != row || lo < col || hi <= lo || hi > len(line) || string(line[lo:hi]) != m.Text {
				return false
			}
			out.WriteString(string(line[col:lo]))
			out.WriteString(replacement)
			col = hi
			matches = matches[1:]
		}
		if len(matches) > 0 && matches[0].Start.Row < row {
			return false
		}
		out.WriteString(string(line[col:]))
		if out.String() != b.lines[row] {
			changed[row] = out.String()
		}
	}
	if len(changed) > 0 {
		b.record()
		for row, line := range changed {
			b.lines[row] = line
		}
		b.Move(b.row, b.col)
	}
	return true
}

// ReplaceAll replaces single-line literals in a single history entry.
func (b *Buffer) ReplaceAll(q, replacement string) {
	m := Literal(q, false, false)
	var matches []Match
	for row, line := range b.lines {
		end := 0
		for hit := range m.Matches(row, line) {
			if hit.Start.Col >= end {
				matches = append(matches, hit)
				end = hit.End.Col
			}
		}
	}
	b.ReplaceMatches(matches, replacement)
}

package editor

import (
	"go/format"
	"go/scanner"
	"go/token"
	"strings"
)

// Format applies gofmt as a single undoable edit.
func (b *Buffer) Format() error {
	before := b.Text()
	data, err := format.Source([]byte(before))
	after := string(data)
	if err != nil || after == before {
		return err
	}
	// Keep both directions for assignments made after Format or Undo.
	mapping := matchFormatLines(before, after)
	marks, points := b.bookmarks, b.points
	b.ReplaceText(after)
	b.shifts[0].format = mapping
	for line := range points {
		if dest := mapping.forward[line]; dest != 0 {
			b.mark(dest, true)
		}
	}
	for id, line := range marks {
		if dest := mapping.forward[line]; dest != 0 {
			b.setBookmark(id, dest)
		}
	}
	return nil
}

type formatLines struct {
	forward, backward []int
}

func (m *formatLines) translate(line int, back bool) int {
	if back {
		return m.backward[line]
	}
	return m.forward[line]
}

type tokenLine struct {
	lineContext
	ordinal int
}

type lineContext struct {
	prev, text, next string
}

// Match unique token lines first, so moving an import needs no context.
// Repeated lines must be unique in context on both sides of the edit.
func matchFormatLines(before, after string) *formatLines {
	old, newLines := tokenLines(before), tokenLines(after)
	from, to := indexLines(old), indexLines(newLines)
	m := &formatLines{make([]int, len(old)+1), make([]int, len(newLines)+1)}
	for i, line := range old {
		key := line.lineContext
		plain := lineContext{text: key.text}
		if from[plain] != 0 || to[plain] != 0 {
			key = plain
		}
		if dest := to[key]; dest != 0 && from[key] == i+1 && line.ordinal == newLines[dest-1].ordinal {
			m.forward[i+1] = dest
			m.backward[dest] = i + 1
		}
	}
	// A single blank survives only between the same two matched lines.
	// Never choose among several blanks that gofmt collapsed into one.
	for i := 1; i+1 < len(old); i++ {
		prev, next := m.forward[i], m.forward[i+2]
		if old[i].text == "" && prev > 0 && next == prev+2 && newLines[prev].text == "" {
			m.forward[i+1] = prev + 1
			m.backward[prev+1] = i + 1
		}
	}
	return m
}

// Zero denotes a missing or ambiguous match.
func indexLines(lines []tokenLine) map[lineContext]int {
	index := make(map[lineContext]int)
	add := func(key lineContext, line int) {
		if _, exists := index[key]; exists {
			index[key] = 0
		} else {
			index[key] = line
		}
	}
	for i, line := range lines {
		if line.text != "" {
			add(lineContext{text: line.text}, i+1)
			if line.prev != "" || line.next != "" {
				add(line.lineContext, i+1)
			}
		}
	}
	return index
}

func tokenLines(src string) []tokenLine {
	file := token.NewFileSet().AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, []byte(src), nil, scanner.ScanComments)
	lines := make([]tokenLine, strings.Count(src, "\n")+1)
	var buf strings.Builder
	last, separator := -1, -1
	ordinal, imports := 0, false
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		// Physical lines are independent of //line directives.
		row := file.PositionFor(pos, false).Line - 1
		// gofmt drops explicit statement terminators, including those
		// before a trailing comment. Keep separators between statements.
		if tok == token.SEMICOLON && row == last {
			separator = row
			continue
		}
		if separator == row && tok != token.COMMENT {
			buf.WriteString(";\x00")
			separator = -1
		}
		// A merged call (go followed by a() on the next line) can
		// leave its text unique on a different, newly split statement.
		// Check position in the ordered stream of literals (including
		// identifiers), keywords and braces. Ignore imports, which gofmt
		// can reorder or deduplicate before the next declaration.
		if tok.IsKeyword() {
			imports = tok == token.IMPORT
		}
		if !imports && (tok.IsLiteral() || tok.IsKeyword() || tok == token.LBRACE || tok == token.RBRACE) {
			ordinal++
		}
		if lit == "" {
			lit = tok.String()
		}
		// NUL cannot occur in valid Go source. Separate tokens and mark
		// continuations so raw strings and comments cannot match code.
		continuation := false
		for part := range strings.SplitSeq(lit, "\n") {
			if row != last {
				buf.Reset()
				if last >= 0 {
					lines[row].prev = lines[last].text
				}
				last = row
			}
			if continuation {
				buf.WriteByte(0)
				buf.WriteString(tok.String())
				buf.WriteByte(0)
			}
			buf.WriteString(part)
			buf.WriteByte(0)
			lines[row].text = buf.String()
			lines[row].ordinal = ordinal
			row++
			continuation = true
		}
	}
	next := ""
	for i := len(lines) - 1; i >= 0; i-- {
		if lines[i].text != "" {
			lines[i].next = next
			next = lines[i].text
		}
	}
	return lines
}

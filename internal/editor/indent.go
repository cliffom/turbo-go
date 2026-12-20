package editor

import (
	"go/scanner"
	"go/token"
	"iter"
	"strings"
	"unicode/utf8"
)

// codeTokens yields physical byte offsets, ignoring comments, //line
// directives and implicit semicolons. Incomplete Go need not parse.
func codeTokens(src string) iter.Seq2[int, token.Token] {
	return func(yield func(int, token.Token) bool) {
		file := token.NewFileSet().AddFile("", -1, len(src))
		var s scanner.Scanner
		s.Init(file, []byte(src), nil, 0)
		for {
			pos, tok, lit := s.Scan()
			if tok == token.EOF {
				return
			}
			if tok == token.SEMICOLON && lit == "\n" {
				continue
			}
			if !yield(file.Offset(pos), tok) {
				return
			}
		}
	}
}

func (b *Buffer) lineStart(row int) int {
	offset := 0
	for _, line := range b.lines[:row] {
		offset += len(line) + 1
	}
	return offset
}

func (b *Buffer) opensBlock(row int, prefix string) bool {
	start := b.lineStart(row)
	last := token.ILLEGAL
	for offset, tok := range codeTokens(b.Text()[:start+len(prefix)]) {
		if offset >= start {
			last = tok
		}
	}
	return last == token.LBRACE
}

// TypeBrace aligns a typed closing brace with the opener on a blank
// line. Paste and other bulk insertions always use Insert verbatim.
func (b *Buffer) TypeBrace() {
	b.typeBrace(!b.Selected() && strings.HasPrefix(b.LineSuffix(Position{b.row, b.col}), "}"))
}

func (b *Buffer) typeBrace(existing bool) {
	line := b.lines[b.row]
	alone := existing && strings.TrimLeft(line, " \t") == "}"
	if !b.Selected() && (alone || strings.Trim(line, " \t") == "") {
		prefix := b.Text()[:b.lineStart(b.row)]
		open := pairOffset(prefix+"}", len(prefix))
		if open >= 0 {
			line := prefix[strings.LastIndexByte(prefix[:open], '\n')+1 : open]
			indent := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
			// Typing the closer on the empty body line consumes the
			// aligned brace directly below it.
			if !existing && b.row+1 < b.Len() && strings.HasPrefix(b.lines[b.row+1], indent+"}") {
				b.DeleteLines()
			} else if b.lines[b.row] != indent+"}" {
				b.recordLine()
				b.lines[b.row] = indent + "}"
			}
			b.Move(b.row, len(indent)+1)
			return
		}
	}
	if existing {
		b.Horizontal(1)
		return
	}
	b.Insert("}")
}

func unindent(line string) string {
	if strings.HasPrefix(line, "\t") {
		return line[1:]
	}
	return line[min(4, len(line)-len(strings.TrimLeft(line, " "))):]
}

// Indent shifts selected lines in or out, preserving selection direction.
// Without a selection, Tab inserts at the cursor. Shift+Tab reverses a
// tab there or removes one level of indentation from the current line.
func (b *Buffer) Indent(out bool) {
	selected := b.Selected()
	if !selected {
		if !out {
			b.Insert("\t")
			return
		}
		if b.col > 0 && []rune(b.lines[b.row])[b.col-1] == '\t' {
			b.Erase(true)
			return
		}
	}
	first, last := b.touchedLines()
	if selected && b.anchor.includeEmptyLast {
		last = b.Len() - 1
	}
	reverse := comparePosition(b.Anchor(), Position{b.row, b.col}) > 0
	col := b.col
	changed := false
	for i := first; i <= last; i++ {
		old := b.lines[i]
		var next string
		if out {
			next = unindent(old)
		} else {
			next = "\t" + old
		}
		if next == old {
			continue
		}
		if !changed {
			b.record()
			changed = true
		}
		b.lines[i] = next
		if i == b.row {
			col += len(next) - len(old)
		}
	}
	if !changed {
		return
	}
	if !selected {
		b.Move(b.row, col)
		return
	}
	b.selectLines(first, last, reverse)
}

func (b *Buffer) selectLines(first, last int, reverse bool) {
	a, z := Position{first, 0}, Position{last + 1, 0}
	if z.Row == b.Len() {
		z = Position{last, utf8.RuneCountInString(b.lines[last])}
	}
	if reverse {
		a, z = z, a
	}
	b.Move(z.Row, z.Col)
	b.SelectFrom(a)
	b.anchor.includeEmptyLast = last == b.Len()-1 && b.lines[last] == ""
}

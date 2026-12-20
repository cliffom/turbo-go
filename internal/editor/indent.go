package editor

import (
	"go/scanner"
	"go/token"
	"iter"
	"slices"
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

// splitBlock tracks one-based lines like breakpoints. Only reuse a
// closing brace when Enter split it from this particular opener.
type splitBlock struct {
	open, close int
	depth       int // Distinguish nested openers on one line, even after a rename.
}

// Count only unmatched openers preceding the brace on its line. Skip
// tokenization for the common case of one opening brace.
func lineBraceDepth(beforeBrace string) int {
	if !strings.Contains(beforeBrace, "{") {
		return 0
	}
	depth := 0
	for _, tok := range codeTokens(beforeBrace) {
		switch tok {
		case token.LBRACE:
			depth++
		case token.RBRACE:
			depth = max(0, depth-1)
		}
	}
	return depth
}

// Line markers stay on the first half of a wrapped line. Openers in
// the suffix instead follow the text and its new nesting depth.
func (b *Buffer) wrapOpeners(line, added int, oldPrefix, newPrefix string) {
	depth := lineBraceDepth(oldPrefix)
	delta := lineBraceDepth(newPrefix) - depth
	for i := range b.splits {
		pair := &b.splits[i]
		if pair.open == line && pair.depth >= depth {
			pair.open += added
			pair.depth += delta
		}
	}
}

func (b *Buffer) splitCloser(prefix, beforeBrace string) bool {
	next := b.row + 1
	if len(b.splits) == 0 || next >= b.Len() || !strings.HasPrefix(strings.TrimLeft(b.lines[next], " \t"), "}") {
		return false
	}
	pair := splitBlock{
		open:  strings.Count(prefix, "\n") + 1,
		close: next + 1,
		depth: lineBraceDepth(beforeBrace),
	}
	return slices.Contains(b.splits, pair)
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
			if !existing && b.splitCloser(prefix[:open], line) {
				b.DeleteLines()
				// DeleteLines recorded the full edit, including the old
				// indentation. Keep any text following the closer.
				b.lines[b.row] = indent + strings.TrimLeft(b.lines[b.row], " \t")
				b.splits = slices.DeleteFunc(b.splits, func(pair splitBlock) bool { return pair.close == b.row+1 })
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

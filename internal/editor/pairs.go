package editor

import (
	"strings"
	"unicode/utf8"
)

// Only block comments and raw strings carry over to the next line.
type pairContext struct {
	row  int
	mode byte
}

func (p *pairContext) invalidate(change *snapshot) {
	if change.lines != nil || change.editedRow < p.row {
		*p = pairContext{}
	}
}

const (
	codeMode    byte = 0
	blockMode   byte = '*'
	commentMode byte = '/'
)

// scanPrefix examines incomplete Go up to the insertion point. An escape
// at the cursor makes the next quote literal even beside a closing quote.
func scanPrefix(s string, mode byte) (byte, bool) {
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch mode {
		case codeMode:
			switch c {
			case '/':
				if i+1 < len(s) {
					switch s[i+1] {
					case '/':
						return commentMode, false
					case '*':
						mode = blockMode
						i++
					}
				}
			case '"', '\'', '`':
				mode = c
			}
		case blockMode:
			if c == '*' && i+1 < len(s) && s[i+1] == '/' {
				mode = codeMode
				i++
			}
		default:
			if c == mode {
				mode = codeMode
			} else if c == '\\' && mode != '`' {
				i++
				if i == len(s) {
					return mode, true
				}
			}
		}
	}
	return mode, false
}

// Cache the state entering one line, independent of highlighting and gopls.
func (b *Buffer) pairMode(row int, prefix string) (byte, bool) {
	p := &b.context
	if p.row > row {
		*p = pairContext{}
	}
	for p.row < row {
		mode, _ := scanPrefix(b.lines[p.row], p.mode)
		if mode != blockMode && mode != '`' {
			mode = codeMode
		}
		p.mode = mode
		p.row++
	}
	return scanPrefix(prefix, p.mode)
}

func pairFor(r rune) string {
	switch r {
	case '(':
		return "()"
	case '[':
		return "[]"
	case '{':
		return "{}"
	case '"':
		return `""`
	case '\'':
		return "''"
	case '`':
		return "``"
	}
	return ""
}

// TypeRune handles individual Go keystrokes. Bulk input uses Insert.
func (b *Buffer) TypeRune(r rune) {
	if b.Selected() || !strings.ContainsRune("()[]{}\"'`", r) {
		b.Insert(string(r))
		return
	}
	line := b.lines[b.row]
	suffix := b.LineSuffix(Position{b.row, b.col})
	next, _ := utf8.DecodeRuneInString(suffix)
	mode, escaped := b.pairMode(b.row, line[:len(line)-len(suffix)])
	switch {
	case mode != codeMode:
		if !escaped && r == next && mode == byte(r) && strings.ContainsRune("\"'`", r) {
			b.Horizontal(1)
		} else {
			b.Insert(string(r))
		}
	case r == '}':
		b.typeBrace(next == r)
	case r == next && (r == ')' || r == ']'):
		b.Horizontal(1)
	default:
		// Avoid inserting a closer in front of an existing identifier.
		if pair := pairFor(r); pair != "" && (suffix == "" || strings.ContainsRune(" \t,;:)]}", next)) {
			b.Insert(pair)
			b.Horizontal(-1)
		} else {
			b.Insert(string(r))
		}
	}
}

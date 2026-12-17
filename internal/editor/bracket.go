package editor

import (
	"go/token"
	"strings"
	"unicode/utf8"
)

// BracketStack pairs Go delimiter tokens in source order, even in incomplete code.
type BracketStack struct {
	stack []delimiter
}

type delimiter struct {
	offset int
	tok    token.Token
}

// Add returns the opening byte offset for a matched closer, or -1 otherwise.
func (s *BracketStack) Add(offset int, tok token.Token) int {
	switch tok {
	case token.LPAREN, token.LBRACK, token.LBRACE:
		s.stack = append(s.stack, delimiter{offset, tok})
	case token.RPAREN, token.RBRACK, token.RBRACE:
		if n := len(s.stack); n > 0 {
			open := s.stack[n-1]
			s.stack = s.stack[:n-1]
			if open.tok == token.LPAREN && tok == token.RPAREN ||
				open.tok == token.LBRACK && tok == token.RBRACK ||
				open.tok == token.LBRACE && tok == token.RBRACE {
				return open.offset
			}
			// Never match across a mismatched delimiter.
			s.stack = s.stack[:0]
		}
	}
	return -1
}

func pairOffset(src string, target int) int {
	var stack BracketStack
	for offset, tok := range codeTokens(src) {
		if open := stack.Add(offset, tok); open >= 0 {
			if open == target {
				return offset
			}
			if offset == target {
				return open
			}
		}
	}
	return -1
}

// MatchBracket moves to the Go delimiter paired with the one at the
// cursor, falling back to the preceding rune only when not on a delimiter.
func (b *Buffer) MatchBracket() bool {
	line := []rune(b.lines[b.row])
	col := b.col
	if col == len(line) || !strings.ContainsRune("()[]{}", line[col]) {
		col--
		if col < 0 || !strings.ContainsRune("()[]{}", line[col]) {
			return false
		}
	}
	src := b.Text()
	match := pairOffset(src, b.lineStart(b.row)+len(string(line[:col])))
	if match < 0 {
		return false
	}
	start := strings.LastIndexByte(src[:match], '\n') + 1
	b.Move(strings.Count(src[:start], "\n"), utf8.RuneCountInString(src[start:match]))
	return true
}

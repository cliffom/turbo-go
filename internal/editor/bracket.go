package editor

import (
	"go/token"
	"strings"
	"unicode/utf8"
)

// Drop incomplete outer pairs at a mismatch. Never jump across it.
func pairOffset(src string, target int) int {
	var stack []int
	for offset, tok := range codeTokens(src) {
		switch tok {
		case token.LPAREN, token.LBRACK, token.LBRACE:
			stack = append(stack, offset)
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if len(stack) == 0 {
				continue
			}
			open := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			switch string([]byte{src[open], src[offset]}) {
			case "()", "[]", "{}":
				if open == target {
					return offset
				}
				if offset == target {
					return open
				}
			default:
				stack = stack[:0]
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

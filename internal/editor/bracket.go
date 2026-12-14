package editor

import "go/token"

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

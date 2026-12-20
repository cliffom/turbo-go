package editor

import (
	"go/token"
	"strings"
	"unicode/utf8"
)

// ApplyCompletion keeps the name, any new parentheses and import edits in
// one undo step. A function-kind suggestion can also be a declaration or
// a documentation reference, where the server's text should stand alone.
func (b *Buffer) ApplyCompletion(primary Edit, extra []Edit, callable bool) bool {
	if primary.Start.Row < 0 || primary.End.Row < primary.Start.Row || primary.End.Row >= b.Len() {
		return false
	}
	if !callable || !b.callSite(primary) {
		return b.Apply(primary, extra)
	}
	primary.Text = strings.TrimSuffix(primary.Text, "()")
	args, hasParen, ok := b.callSuffix(primary.End)
	if !ok {
		return b.Apply(primary, extra)
	}
	// Track the cursor relative to the completed name so import edits
	// above the call may move it to another line.
	if !hasParen && args == "" {
		primary.Text += "()"
		if !b.Apply(primary, extra) {
			return false
		}
		b.Horizontal(-1)
		return true
	}
	if !hasParen {
		pos := advancePosition(primary.End, args)
		extra = append(extra, Edit{Start: pos, End: pos, Text: "()"})
	}
	if !b.Apply(primary, extra) {
		return false
	}
	pos := advancePosition(Position{b.row, b.col}, args)
	b.Move(pos.Row, pos.Col+1)
	return true
}

// A block comment without a newline acts like a space in Go. Stop at
// line breaks, which may terminate the statement, and incomplete comments.
func skipCallSpace(s string) string {
	for {
		s = strings.TrimLeft(s, " \t")
		rest, ok := strings.CutPrefix(s, "/*")
		if !ok {
			return s
		}
		comment, tail, closed := strings.Cut(rest, "*/")
		if !closed || strings.Contains(comment, "\n") {
			return s
		}
		s = tail
	}
}

// WantsFunctionValue recognizes references where adding a call would change
// the meaning of a field or variable completion.
func (b *Buffer) WantsFunctionValue(e Edit, field bool, signature string) bool {
	// Only a bare field can be a struct key. A colon alone also occurs
	// after a switch predicate, so it does not identify a key.
	if field && !strings.Contains(e.Text, ".") && !b.afterSelector(e.Start) {
		return true
	}
	after := skipCallSpace(b.LineSuffix(e.End))
	switch {
	case strings.HasPrefix(after, "("):
		return false // Keep the existing arguments and move inside the call.
	case strings.HasPrefix(after, "=="), strings.HasPrefix(after, "!="):
		// The comparison operator allows a line break before its operand.
		operand := skipCallSpace(after[2:])
		for row := e.End.Row + 1; row < b.Len() && (operand == "" || strings.HasPrefix(operand, "//")); row++ {
			operand = skipCallSpace(b.Line(row))
		}
		return startsWithNil(operand)
	case strings.HasPrefix(after, "="), strings.HasPrefix(after, ":="):
		return true
	case strings.HasPrefix(after, ",") && b.assignmentAhead(e.End.Row, after):
		return true
	}

	line := b.Line(e.Start.Row)
	prefix := line[:len(line)-len(b.LineSuffix(e.Start))]
	if !strings.Contains(prefix, "=") && e.Start.Row > 0 {
		// Include a continued assignment or comparison without accepting
		// an operator from a completed statement on the preceding line.
		prev := strings.TrimRight(b.Line(e.Start.Row-1), " \t")
		if strings.Contains(prev, "=") && continuesFunctionReference(prev) {
			prefix = prev + "\n" + prefix
		}
	}
	return strings.Contains(prefix, "=") && functionReference(prefix, signature)
}

func continuesFunctionReference(line string) bool {
	if !strings.Contains(line, "/") {
		return strings.HasSuffix(line, "=") || strings.HasSuffix(line, ".") || strings.HasSuffix(line, ",")
	}
	last := token.ILLEGAL
	for _, tok := range codeTokens(line) {
		last = tok
	}
	switch last {
	case token.ASSIGN, token.DEFINE, token.EQL, token.NEQ, token.PERIOD, token.COMMA:
		return true
	}
	return false
}

func startsWithNil(s string) bool {
	rest, ok := strings.CutPrefix(s, "nil")
	next, _ := utf8.DecodeRuneInString(rest)
	return ok && !WordRune(next)
}

// A comma can start another assigned value. Comparisons apply only
// to the current operand, including selectors and their index expressions.
func functionReference(prefix, signature string) bool {
	var assigned, nilOperand, nilComparison bool
	for i, tok := range codeTokens(prefix) {
		switch tok {
		case token.ASSIGN, token.DEFINE:
			assigned = true
			nilComparison = false
		case token.SEMICOLON, token.LBRACE, token.RBRACE, token.COLON:
			assigned, nilComparison = false, false
		case token.EQL, token.NEQ:
			nilComparison = nilOperand
		case token.LAND, token.LOR, token.COMMA:
			nilComparison = false
		}
		nilOperand = tok == token.IDENT && startsWithNil(prefix[i:])
	}
	if nilComparison {
		return true
	}
	if !assigned {
		return false
	}
	// A call with no results cannot be the right side of an assignment.
	closeAt := pairOffset(signature, len("func"))
	return closeAt >= 0 && closeAt == len(signature)-1
}

// Follow a comma-separated list across lines. An assignment must be at
// the original nesting level, outside index expressions and calls.
func (b *Buffer) assignmentAhead(row int, suffix string) bool {
	depth := 0
	for {
		last := token.ILLEGAL
		for _, tok := range codeTokens(suffix) {
			last = tok
			switch tok {
			case token.LPAREN, token.LBRACK:
				depth++
			case token.RPAREN, token.RBRACK:
				if depth == 0 {
					return false
				}
				depth--
			case token.ASSIGN, token.DEFINE:
				return depth == 0
			case token.SEMICOLON, token.RBRACE, token.LBRACE:
				return false
			}
		}
		row++
		if row >= b.Len() || (depth == 0 && last != token.COMMA && last != token.ILLEGAL) {
			return false
		}
		suffix = b.Line(row)
	}
}

func (b *Buffer) afterSelector(start Position) bool {
	line := b.Line(start.Row)
	prefix := line[:len(line)-len(b.LineSuffix(start))]
	if strings.HasSuffix(prefix, ".") {
		return true
	}
	// Go permits comments and line breaks after the dot.
	for row := start.Row; ; row-- {
		last := token.ILLEGAL
		for _, tok := range codeTokens(prefix) {
			last = tok
		}
		if last != token.ILLEGAL || row == 0 {
			return last == token.PERIOD
		}
		prefix = b.Line(row - 1)
	}
}

// callSuffix returns the text between the name and the opening
// parenthesis. Leave an unfinished type argument list alone.
func (b *Buffer) callSuffix(end Position) (args string, hasParen, ok bool) {
	suffix := b.LineSuffix(end)
	after := skipCallSpace(suffix)
	if strings.HasPrefix(after, "[") {
		// Match Go tokens so nested types and quoted brackets in struct tags
		// do not end the type argument list early.
		closeAt := pairOffset(after, 0)
		if closeAt < 0 && end.Row+1 < b.Len() {
			offset := b.lineStart(end.Row) + len(b.Line(end.Row)) - len(suffix)
			suffix = b.Text()[offset:]
			after = skipCallSpace(suffix)
			closeAt = pairOffset(after, 0)
		}
		if closeAt < 0 {
			return "", false, false
		}
		args = suffix[:len(suffix)-len(after)+closeAt+1]
		after = skipCallSpace(after[closeAt+1:])
	}
	if strings.HasPrefix(after, "(") {
		return suffix[:len(suffix)-len(after)], true, true
	}
	return args, false, true
}

func advancePosition(p Position, s string) Position {
	if last := strings.LastIndexByte(s, '\n'); last >= 0 {
		p.Row += strings.Count(s, "\n")
		p.Col = 0
		s = s[last+1:]
	}
	p.Col += utf8.RuneCountInString(s)
	return p
}

func (b *Buffer) callSite(e Edit) bool {
	if strings.Contains(strings.TrimSuffix(e.Text, "()"), "(") {
		return false
	}
	line := b.Line(e.Start.Row)
	prefix := line[:len(line)-len(b.LineSuffix(e.Start))]
	mode, _ := b.pairMode(e.Start.Row, prefix)
	if mode != codeMode {
		return false
	}
	// A name following func or a method receiver declares a function.
	if strings.HasPrefix(strings.TrimLeft(prefix, " \t"), "func") {
		last := token.ILLEGAL
		for _, tok := range codeTokens(prefix) {
			last = tok
		}
		if last == token.FUNC || last == token.RPAREN {
			return false
		}
	}
	return true
}

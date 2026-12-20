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

// WantsFunctionValue recognizes assignment targets, keyed fields and nil
// checks where inserting a call would replace a reference to the function.
func (b *Buffer) WantsFunctionValue(e Edit, field bool) bool {
	// A bare field suggestion in a struct literal is a key, even before
	// the colon is typed. A selector may be part of a deep completion.
	if field && !strings.Contains(e.Text, ".") && !b.afterSelector(e.Start) {
		return true
	}
	after := skipCallSpace(b.LineSuffix(e.End))
	switch {
	case strings.HasPrefix(after, "=="), strings.HasPrefix(after, "!="):
		rest, ok := strings.CutPrefix(skipCallSpace(after[2:]), "nil")
		next, _ := utf8.DecodeRuneInString(rest)
		return ok && !WordRune(next)
	case strings.HasPrefix(after, ","):
		// A later target may carry the assignment operator. Stop at
		// the end of this expression list or statement.
		for _, tok := range codeTokens(after) {
			switch tok {
			case token.ASSIGN, token.DEFINE:
				return true
			case token.SEMICOLON, token.RPAREN, token.RBRACE, token.LBRACE:
				return false
			}
		}
	case strings.HasPrefix(after, "="), strings.HasPrefix(after, ":"):
		return true
	}
	return false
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

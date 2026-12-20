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

	prefix := b.expressionPrefix(e.Start)
	ctx := expressionContext(prefix)
	// A bare field names a struct key. A deep completion can supply
	// the selector as part of the edit instead of the existing source.
	if field && !ctx.selector && !strings.Contains(e.Text, ".") {
		return true
	}
	if ctx.nilComparison {
		return true
	}
	// A call with no results cannot supply a value. For functions with
	// results, default to inserting a call as in an ordinary expression.
	return ctx.value && pairOffset(signature, len("func")) == len(signature)-1
}

// Follow the current expression across continuation lines, stopping at a
// statement boundary. A comma may be arbitrarily far from the assignment
// or opening parenthesis that started its list.
func (b *Buffer) expressionPrefix(start Position) string {
	line := b.Line(start.Row)
	end := len(line) - len(b.LineSuffix(start))
	first := start.Row
	for first > 0 && continuesExpression(b.Line(first-1)) {
		first--
	}
	if first == start.Row {
		return line[:end]
	}
	return strings.Join(b.lines[first:start.Row], "\n") + "\n" + line[:end]
}

func continuesExpression(line string) bool {
	line = strings.TrimSpace(line)
	if line == "" {
		return true
	}
	// Avoid tokenizing an ordinary preceding statement.
	r, _ := utf8.DecodeLastRuneInString(line)
	if (WordRune(r) || strings.ContainsRune(")]};", r)) && !strings.Contains(line, "/") {
		return false
	}
	last := token.ILLEGAL
	for _, tok := range codeTokens(line) {
		last = tok
	}
	switch last {
	case token.ILLEGAL, token.ASSIGN, token.DEFINE, token.ARROW, token.EQL, token.NEQ, token.PERIOD, token.COMMA, token.LPAREN, token.LBRACK, token.LBRACE, token.COLON:
		return true
	}
	return false
}

func startsWithNil(s string) bool {
	rest, ok := strings.CutPrefix(s, "nil")
	next, _ := utf8.DecodeRuneInString(rest)
	return ok && !WordRune(next)
}

// Each delimiter starts an independent expression. Closing it restores
// the surrounding list and comparison, even while the source is incomplete.
type functionContext struct {
	value, nilComparison, selector bool
	inCase, blockHeader            bool
}

func expressionContext(prefix string) functionContext {
	// The common standalone selector needs no scanner.
	if !strings.ContainsAny(prefix, "=([{:<\n/;") && !strings.Contains(prefix, "return") {
		return functionContext{selector: strings.HasSuffix(strings.TrimSpace(prefix), ".")}
	}
	var ctx functionContext
	var outer []functionContext
	var nilOperand bool
	previous := token.ILLEGAL
	for i, tok := range codeTokens(prefix) {
		switch tok {
		case token.IF, token.FOR, token.SWITCH:
			ctx.blockHeader = true
		case token.FUNC:
			// In []func(){...} the brace opens a collection.
			ctx.blockHeader = ctx.blockHeader || previous != token.RBRACK
		case token.LPAREN, token.LBRACK, token.LBRACE:
			// A composite literal may omit its type inside another literal.
			// A statement block starts fresh even inside a value expression.
			literal := tok == token.LBRACE && !ctx.blockHeader &&
				(previous == token.IDENT || previous == token.RPAREN || previous == token.RBRACK || previous == token.RBRACE || ctx.value)
			groupedNil := tok == token.LPAREN && ctx.nilComparison &&
				(previous == token.EQL || previous == token.NEQ || previous == token.LPAREN)
			if tok == token.LBRACE {
				ctx.blockHeader = false
			}
			outer = append(outer, ctx)
			ctx = functionContext{value: tok == token.LPAREN || literal, nilComparison: groupedNil}
		case token.RPAREN, token.RBRACK, token.RBRACE:
			if n := len(outer); n > 0 {
				ctx, outer = outer[n-1], outer[:n-1]
			} else {
				ctx = functionContext{}
			}
		case token.SEMICOLON:
			ctx = functionContext{blockHeader: ctx.blockHeader}
		case token.CASE, token.DEFAULT:
			ctx = functionContext{inCase: true}
		case token.COLON:
			// Keep literal values distinct from labels and case bodies.
			ctx = functionContext{value: ctx.value && !ctx.inCase}
		case token.ASSIGN, token.DEFINE, token.RETURN, token.ARROW:
			ctx.value = true
			ctx.nilComparison = false
		case token.EQL, token.NEQ:
			ctx.nilComparison = nilOperand
		case token.LAND, token.LOR, token.COMMA:
			ctx.nilComparison = false
		}
		previous = tok
		nilOperand = tok == token.IDENT && startsWithNil(prefix[i:])
	}
	ctx.selector = previous == token.PERIOD
	return ctx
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

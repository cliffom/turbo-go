package editor

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
	"unicode/utf8"
)

// IdentifierPrefix returns the Go name ending at the cursor. Leave edits
// inside an existing name to explicit completion to avoid duplicating tails.
func (b *Buffer) IdentifierPrefix() string {
	line := b.Line(b.row)
	suffix := b.LineSuffix(Position{b.row, b.col})
	if r, _ := utf8.DecodeRuneInString(suffix); WordRune(r) {
		return ""
	}
	end := len(line) - len(suffix)
	start := end
	for start > 0 {
		r, n := utf8.DecodeLastRuneInString(line[:start])
		if !WordRune(r) {
			break
		}
		start -= n
	}
	name := line[start:end]
	before := strings.TrimSpace(line[:start])
	if !token.IsIdentifier(name) || strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...") {
		return ""
	}
	return name
}

// IdentifierOffset checks lexical context even in malformed source. The
// returned byte offset belongs to the current Text snapshot only.
func (b *Buffer) IdentifierOffset(name string) (int, bool) {
	line := b.Line(b.row)
	end := len(line) - len(b.LineSuffix(Position{b.row, b.col}))
	mode, _ := b.pairMode(b.row, line[:end])
	if mode != codeMode {
		return 0, false
	}
	return b.lineStart(b.row) + end - len(name), true
}

// DeclarationName checks known bindings in a partial syntax tree. In
// particular, an unfinished expression statement is still a completion site.
func DeclarationName(ctx context.Context, src string, offset int) bool {
	// A missing or malformed package clause can prevent parser recovery.
	// Check the immediately preceding token even in a scratch fragment.
	last := token.ILLEGAL
	for _, tok := range codeTokens(src[strings.LastIndexByte(src[:offset], '\n')+1 : offset]) {
		last = tok
	}
	switch last {
	case token.PACKAGE, token.IMPORT, token.FUNC, token.TYPE, token.CONST, token.VAR:
		return true
	}
	if ctx.Err() != nil {
		return false
	}
	files := token.NewFileSet()
	tree, _ := parser.ParseFile(files, "", src, parser.SkipObjectResolution|parser.AllErrors)
	if tree == nil || !tree.Package.IsValid() {
		return false
	}
	pos := files.File(tree.Package).Pos(offset)
	matches := func(names []*ast.Ident) bool {
		for _, name := range names {
			if name.Pos() == pos {
				return true
			}
		}
		return false
	}
	for n := range ast.Preorder(tree) {
		if ctx.Err() != nil || n.Pos() > pos {
			break
		}
		switch v := n.(type) {
		case *ast.File:
			if v.Name.Pos() == pos {
				return true
			}
		case *ast.FuncDecl:
			if v.Name.Pos() == pos {
				return true
			}
		case *ast.TypeSpec:
			if v.Name.Pos() == pos {
				return true
			}
		case *ast.ImportSpec:
			if v.Name != nil && v.Name.Pos() == pos {
				return true
			}
		case *ast.ValueSpec:
			if matches(v.Names) {
				return true
			}
		case *ast.Field:
			if matches(v.Names) {
				return true
			}
		case *ast.LabeledStmt:
			if v.Label.Pos() == pos {
				return true
			}
		case *ast.AssignStmt:
			if v.Tok == token.DEFINE {
				for _, lhs := range v.Lhs {
					if lhs.Pos() == pos {
						return true
					}
				}
			}
		case *ast.RangeStmt:
			if v.Tok == token.DEFINE && (v.Key != nil && v.Key.Pos() == pos || v.Value != nil && v.Value.Pos() == pos) {
				return true
			}
		}
	}
	return false
}

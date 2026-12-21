package debug

import (
	"bufio"
	"context"
	"errors"
	"go/scanner"
	"go/token"
	"io"
	"os"
	"path/filepath"
)

// Inspect only the start of main, even in a large generated source file.
// If we can't verify the declaration, keep Delve's original pause.
const entryLookahead = 32 << 10

func declarationOnly(ctx context.Context, dir, path string, line int) bool {
	if path == "" || line < 1 {
		return false
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	r := bufio.NewReader(f)
	for line > 1 {
		if ctx.Err() != nil {
			return false
		}
		_, err = r.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			return false
		}
		line--
	}
	if ctx.Err() != nil {
		return false
	}
	src, err := io.ReadAll(io.LimitReader(r, entryLookahead))
	if err != nil {
		return false
	}
	return startsOnNextLine(src)
}

// Scan through comments, but never step past the first statement of a
// single-line function or out of an empty main.
func startsOnNextLine(src []byte) bool {
	file := token.NewFileSet().AddFile("", -1, len(src))
	var s scanner.Scanner
	s.Init(file, src, func(token.Position, string) {}, 0)
	for _, want := range []token.Token{token.FUNC, token.IDENT, token.LPAREN, token.RPAREN, token.LBRACE} {
		_, tok, name := s.Scan()
		if tok != want || tok == token.IDENT && name != "main" {
			return false
		}
	}
	pos, tok, _ := s.Scan()
	return s.ErrorCount == 0 && tok != token.EOF && tok != token.RBRACE && file.Line(pos) > 1
}

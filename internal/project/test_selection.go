package project

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// TestAt resolves a top-level Go test from a one-based editor line. Dynamic
// subtests are selected by their exact runtime names in Test Results.
func TestAt(path, text string, line int) (string, error) {
	if !strings.HasSuffix(strings.ToLower(filepath.Base(path)), "_test.go") {
		return "", errors.New("place the cursor in a Test function in a _test.go file")
	}
	fs := token.NewFileSet()
	file, err := parser.ParseFile(fs, path, text, parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	var selected string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil || fn.Type.Results.NumFields() != 0 || fn.Type.Params.NumFields() != 1 {
			continue
		}
		if fs.PositionFor(fn.Pos(), false).Line > line || fs.PositionFor(fn.End(), false).Line < line {
			continue
		}
		suffix, ok := strings.CutPrefix(fn.Name.Name, "Test")
		first, _ := utf8.DecodeRuneInString(suffix)
		if !ok || unicode.IsLower(first) {
			continue
		}
		star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
		if !ok {
			continue
		}
		typ := star.X
		if sel, ok := typ.(*ast.SelectorExpr); ok {
			typ = sel.Sel
		}
		if name, ok := typ.(*ast.Ident); ok && name.Name == "T" {
			if selected != "" {
				return "", errors.New("multiple tests on this line, select a result instead")
			}
			selected = fn.Name.Name
		}
	}
	if selected != "" {
		return selected, nil
	}
	return "", errors.New("place the cursor inside func TestName(t *testing.T)")
}

// CheckTestName rejects filters that would run two distinct declarations.
// Go combines the package and its external tests into one name space.
func (p Preparation) CheckTestName(ctx context.Context, name string) error {
	top, _, _ := strings.Cut(name, "/")
	found := false
	for _, path := range p.TestFiles {
		if err := ctx.Err(); err != nil {
			return err
		}
		src, err := filepath.EvalSymlinks(path)
		if err != nil {
			return err
		}
		rev, err := readSource(ctx, src)
		if err != nil {
			return err
		}
		// Leave syntax errors to go test for navigable build diagnostics.
		file, _ := parser.ParseFile(token.NewFileSet(), path, rev.Text, parser.SkipObjectResolution)
		if file == nil {
			continue
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != top {
				continue
			}
			if found {
				return fmt.Errorf("ambiguous test %s in multiple declarations", top)
			}
			found = true
		}
	}
	return nil
}

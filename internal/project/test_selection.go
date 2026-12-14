package project

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"os"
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
		if testParameter(fn, "T") {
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

func testParameter(fn *ast.FuncDecl, name string) bool {
	if fn.Type.Params.NumFields() != 1 {
		return false
	}
	star, ok := fn.Type.Params.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	typ := star.X
	if sel, ok := typ.(*ast.SelectorExpr); ok {
		typ = sel.Sel
	}
	id, ok := typ.(*ast.Ident)
	return ok && id.Name == name
}

func sameSource(origin, path string) bool {
	src, err := filepath.EvalSymlinks(origin)
	return err == nil && SamePath(src, path)
}

// TestSource keeps the logical package of a linked source. A launch
// directory is never itself a filename, even if it ends in .go.
func TestSource(path, origin string) (string, error) {
	if origin == "" || origin == path {
		return path, nil
	}
	logical, err := Resolve(origin)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(logical)
	if err != nil {
		return "", errors.New("test source changed, reopen it")
	}
	if info.IsDir() {
		entry, err := Entry(logical)
		if err != nil || !sameSource(entry, path) {
			return path, nil
		}
		logical = entry
	}
	if !sameSource(logical, path) {
		return "", errors.New("test source changed, reopen it")
	}
	return logical, nil
}

func declaresTest(file *ast.File, top string) bool {
	if strings.HasPrefix(top, "Example") {
		for _, ex := range doc.Examples(file) {
			if "Example"+ex.Name == top && (ex.Output != "" || ex.EmptyOutput) {
				return true
			}
		}
		return false
	}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == top {
			// TestMain(*testing.M) wraps the entire suite.
			return top != "TestMain" || testParameter(fn, "T")
		}
	}
	return false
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
		file, _ := parser.ParseFile(token.NewFileSet(), path, rev.Text, parser.SkipObjectResolution|parser.ParseComments)
		if file != nil && declaresTest(file, top) {
			if found {
				return fmt.Errorf("ambiguous test %s in multiple declarations", top)
			}
			found = true
		}
	}
	return nil
}

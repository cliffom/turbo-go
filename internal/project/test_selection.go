package project

import (
	"context"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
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

// VerifySourcePath revalidates a previously opened logical filename. A
// redirected link must never silently switch the package under test.
func VerifySourcePath(path, logical string) (string, error) {
	if logical == "" {
		logical = path
	}
	if !sameSource(logical, path) {
		return "", errors.New("source path changed, reopen it")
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
	top, pathName, _ := strings.Cut(name, "/")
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
			if strings.Contains(pathName, "/") && !uniqueTestPath(file, top, pathName) {
				return errors.New("ambiguous subtest path, run the parent from source")
			}
		}
	}
	return nil
}

// A concurrent sibling named "a/b" can emit exactly the same events as
// a child of "a". Require one identifiable route through each ambiguous
// prefix before launching Go, which runs partial matches as well.
func uniqueTestPath(file *ast.File, top, path string) bool {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if ok && fn.Recv == nil && fn.Name.Name == top && fn.Body != nil {
			return uniqueRun(fn.Type, fn.Body, path)
		}
	}
	return false
}

// At each ambiguous level accept only direct, literal t.Run statements.
// Don't try to trace aliases, helpers or control flow. A single remaining
// component is already isolated by Go's anchored run and skip filters.
func uniqueRun(fn *ast.FuncType, body *ast.BlockStmt, path string) bool {
	if fn.Params.NumFields() != 1 || len(fn.Params.List[0].Names) != 1 {
		return false
	}
	receiver := fn.Params.List[0].Names[0].Name
	matched := false
	for _, stmt := range body.List {
		call := directRun(stmt, receiver)
		if call == nil {
			for node := range ast.Preorder(stmt) {
				if id, ok := node.(*ast.Ident); ok && id.Name == receiver {
					return false
				}
			}
			continue
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		name, err := strconv.Unquote(lit.Value)
		if err != nil {
			return false
		}
		name = strings.Map(func(r rune) rune {
			if unicode.IsSpace(r) {
				return '_'
			}
			return r
		}, name)
		rest, prefix := strings.CutPrefix(path, name+"/")
		if name != path && !prefix {
			continue
		}
		if matched {
			return false
		}
		matched = true
		if prefix && strings.Contains(rest, "/") {
			cb, ok := call.Args[1].(*ast.FuncLit)
			if !ok || !uniqueRun(cb.Type, cb.Body, rest) {
				return false
			}
		}
	}
	return matched
}

func directRun(stmt ast.Stmt, receiver string) *ast.CallExpr {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, ok := expr.X.(*ast.CallExpr)
	if !ok || len(call.Args) != 2 {
		return nil
	}
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Run" {
		return nil
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != receiver {
		return nil
	}
	return call
}

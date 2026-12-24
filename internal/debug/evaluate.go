package debug

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"strings"
)

// MaxWatches leaves one extra evaluation slot for a one-off expression.
const MaxWatches = 12

// MaxExpressionBytes bounds parser work and the transmitted expression.
const MaxExpressionBytes = 256

const (
	evaluateRequest = "evaluate"
	// Delve retains handles for composite results until execution resumes.
	maxEvaluations = 512
)

// ValidateExpression accepts only read-only Go syntax. Delve dispatches
// call and dlv before parsing Go, even for valid Go like "call + 1".
func ValidateExpression(text string) error {
	if len(text) > MaxExpressionBytes {
		return fmt.Errorf("limit is %d bytes", MaxExpressionBytes)
	}
	invalid := errors.New("use a name, field, index or simple arithmetic")
	if strings.ContainsAny(text, "\r\n\v\f\x00") || containsComment(text) {
		return invalid
	}
	if fields := strings.Fields(text); len(fields) > 1 && (fields[0] == "call" || fields[0] == "dlv") {
		return invalid
	}
	x, err := parser.ParseExpr(text)
	if err != nil || !readOnly(x) {
		return invalid
	}
	return nil
}

func containsComment(text string) bool {
	if !strings.Contains(text, "//") && !strings.Contains(text, "/*") {
		return false
	}
	var scan scanner.Scanner
	file := token.NewFileSet().AddFile("", -1, len(text))
	scan.Init(file, []byte(text), func(token.Position, string) {}, scanner.ScanComments)
	for {
		switch _, tok, _ := scan.Scan(); tok {
		case token.COMMENT:
			return true
		case token.EOF:
			return false
		}
	}
}

func readOnly(x ast.Expr) bool {
	switch n := x.(type) {
	case *ast.Ident:
		return n.Name != "_"
	case *ast.BasicLit:
		return n.Kind == token.INT || n.Kind == token.STRING
	case *ast.ParenExpr:
		return readOnly(n.X)
	case *ast.SelectorExpr:
		return readOnly(n.X)
	case *ast.IndexExpr:
		return readOnly(n.X) && readOnly(n.Index)
	case *ast.StarExpr:
		return readOnly(n.X)
	case *ast.UnaryExpr:
		return (n.Op == token.ADD || n.Op == token.SUB || n.Op == token.NOT) && readOnly(n.X)
	case *ast.BinaryExpr:
		switch n.Op {
		case token.ADD, token.SUB, token.MUL, token.QUO, token.REM, token.EQL, token.NEQ, token.LSS, token.GTR, token.LEQ, token.GEQ, token.LAND, token.LOR:
			return readOnly(n.X) && readOnly(n.Y)
		}
	}
	return false
}

type expressionKey struct {
	frame FrameID
	text  string
}

type evaluations struct {
	cache   map[expressionKey]string
	pending []string
}

func (e *evaluations) complete(s *Stop, result string) {
	key := expressionKey{s.Selected, e.pending[0]}
	if result == "" {
		result = "(unavailable)"
	}
	e.cache[key] = display(result)
}

// next handles cached values and local validation failures without a
// round trip. At most one evaluate request is active at any time.
func (e *evaluations) next(s *Stop) (args, bool) {
	for len(e.pending) > 0 {
		key := expressionKey{s.Selected, e.pending[0]}
		result, ok := e.cache[key]
		if !ok {
			switch err := ValidateExpression(key.text); {
			case err != nil:
				result = err.Error()
			case len(e.cache) >= maxEvaluations:
				result = "Evaluation limit reached for this pause"
			default:
				if e.cache == nil {
					e.cache = make(map[expressionKey]string)
				}
				return args{"frameId": s.Selected, "expression": key.text, "context": "watch"}, true
			}
		}
		s.Results = append(s.Results, Value{display(key.text), result})
		e.pending = e.pending[1:]
	}
	e.pending = nil
	return nil, false
}

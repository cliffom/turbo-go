package ide

import (
	"context"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/cliffom/turbo-go/internal/editor"
)

type syntaxCache struct {
	source       string
	peakBytes    int
	spans, names map[int]span
	lines        []int
	pairs        map[int]int
	edit         *lineScan
}

type lineColors struct {
	spans, names map[int]span
	partner      int
	edit         *lineScan
}

func (a *app) sourceColors(d *document, focused bool) lineColors {
	colors := lineColors{partner: noPartner}
	if !a.highlight {
		return colors
	}
	if src := d.Text(); src != d.syntax.source {
		if a.parsing.doc == d {
			a.parsing.cancel()
		}
		if !d.syntax.rescan(d, src) {
			d.syntax.scan(src, d.Len())
		}
		if len(src) < backgroundParseSize {
			highlightNames(context.Background(), src, d.syntax.spans)
		}
	}
	if len(d.syntax.source) >= backgroundParseSize && d.syntax.names == nil {
		a.parsing.request(d)
	}
	colors.spans, colors.names, colors.edit = d.syntax.spans, d.syntax.names, d.syntax.edit
	if focused && (len(d.syntax.pairs) != 0 || colors.edit != nil) {
		// Convert the cursor's rune column to a physical byte offset. An
		// empty trailing line has no entry in the scanner's line table.
		col := d.Col()
		for i := range d.Line(d.Row()) {
			if col == 0 {
				colors.partner = d.syntax.partner(d.Row(), i)
				break
			}
			col--
		}
	}
	return colors
}

type span struct {
	end  int
	role role
}

const (
	noPartner = -1
	// Rebuild the maps when the source shrinks to half its peak size.
	syntaxShrinkFactor = 2
	// Bound the second set of tokens even on generated, single-line files.
	maxRescanLineBytes = 4096
)

// Keep one independent line in local coordinates. The full scan stays
// indexed by its original byte offsets. Later lines move together by delta.
type lineScan struct {
	start, delta int
	tokens       syntaxCache
}

func (c *syntaxCache) rescan(d *document, src string) bool {
	if len(c.source) < backgroundParseSize || len(src) < backgroundParseSize || d.Row() >= len(c.lines) {
		return false
	}
	start := c.lines[d.Row()]
	edit := c.edit
	if edit != nil && edit.start != start {
		return false
	}
	// The cursor is only a hint. Prove that the entire prefix and suffix
	// (including the line breaks) survived paste, undo or formatting.
	line := d.Line(d.Row())
	end := start + len(line)
	delta := len(src) - len(c.source)
	oldEnd := end - delta
	if len(line) > maxRescanLineBytes || oldEnd < start || oldEnd-start > maxRescanLineBytes ||
		end > len(src) || src[:start] != c.source[:start] || src[end:] != c.source[oldEnd:] {
		return false
	}
	if edit != nil {
		// A join can keep both ends identical but consume additional rows.
		if oldEnd-start != len(edit.tokens.source) {
			return false
		}
	} else {
		// A span at column zero may continue from a preceding line. The
		// scanner strips CRs in multiline tokens, invalidating that test.
		first := c.spans[start].role
		old := c.source[start:oldEnd]
		if first == comment || first == literal || strings.Contains(c.source, "\r") ||
			!c.independent(old, start) {
			return false
		}
		edit = &lineScan{start: start}
	}
	edit.tokens.scan(line, 1)
	if !edit.tokens.independent(line, 0) {
		return false
	}
	edit.delta += delta
	c.edit, c.source, c.names = edit, src, nil
	return true
}

// Reject potential multiline openers and any delimiter we cannot prove
// pairs inside this line. Even a mismatched closer can reset the outer stack.
func (c *syntaxCache) independent(line string, start int) bool {
	if strings.ContainsAny(line, "`\r\n") || strings.Contains(line, "/*") {
		return false
	}
	for i, r := range line {
		switch r {
		case '(', ')', '[', ']', '{', '}':
			if other, ok := c.pairs[start+i]; !ok || other < start || other >= start+len(line) {
				return false
			}
		}
	}
	return true
}

func (c *syntaxCache) partner(row, col int) int {
	start := c.lines[row]
	if e := c.edit; e != nil && start == e.start {
		if other, ok := e.tokens.pairs[col]; ok {
			return start + other
		}
		return noPartner
	}
	other, ok := c.pairs[start+col]
	if !ok {
		return noPartner
	}
	if e := c.edit; e != nil && other > e.start {
		other += e.delta
	}
	return other
}

// Only lexical spans use the old offsets. Name colors, diagnostic positions
// and the matching bracket always refer to the current document.
func (c lineColors) lexical(offset int) (map[int]span, int) {
	if e := c.edit; e != nil {
		if offset == e.start {
			return e.tokens.spans, offset
		}
		if offset > e.start {
			return c.spans, e.delta
		}
	}
	return c.spans, 0
}

// Scan the complete source so multiline strings and comments survive scrolling.
func (c *syntaxCache) scan(src string, lineCount int) {
	// Only the UI owns these maps. The background parser builds a separate
	// names map, which must be discarded whenever the source changes.
	if c.spans == nil || len(src) <= c.peakBytes/syntaxShrinkFactor {
		c.spans = make(map[int]span)
		c.pairs = make(map[int]int)
		c.peakBytes = len(src)
	} else {
		clear(c.spans)
		clear(c.pairs)
		c.peakBytes = max(c.peakBytes, len(src))
	}
	c.source, c.names, c.edit = src, nil, nil
	var stack editor.BracketStack
	f := token.NewFileSet().AddFile("", -1, len(src))
	// Let the scanner append physical offsets without growing the table.
	if lineCount > 1 {
		f.SetLines(make([]int, 1, lineCount))
	}
	var scan scanner.Scanner
	scan.Init(f, []byte(src), func(token.Position, string) {}, scanner.ScanComments)
	for {
		p, tok, lit := scan.Scan()
		if tok == token.EOF {
			break
		}
		start := f.Offset(p)
		if open := stack.Add(start, tok); open >= 0 {
			c.pairs[open], c.pairs[start] = start, open
		}
		var kind role
		switch {
		case tok.IsKeyword():
			kind = keyword
		case tok == token.COMMENT:
			kind = comment
		case tok == token.STRING || tok == token.CHAR:
			kind = literal
		case tok == token.INT || tok == token.FLOAT:
			kind = numeric
		default:
			continue
		}
		color := span{start + len(lit), kind}
		c.spans[start] = color
		// Mark continuation lines so the renderer can start at any scroll offset.
		for i, r := range lit {
			if r == '\n' {
				c.spans[start+i+1] = color
			}
		}
	}
	c.lines = f.Lines()
}

// Use the partial tree while typing. The scanner owns literals and comments,
// and is sufficient on its own when there is no usable package clause.
func highlightNames(ctx context.Context, src string, spans map[int]span) {
	if ctx.Err() != nil {
		return
	}
	files := token.NewFileSet()
	tree, _ := parser.ParseFile(files, "", src, parser.SkipObjectResolution)
	if ctx.Err() != nil || tree == nil || !tree.Package.IsValid() {
		return
	}
	h := nameHighlighter{src: src, file: files.File(tree.Package), spans: spans, types: make(map[string]bool)}
	h.packages = make(map[string]bool)
	for _, imp := range tree.Imports {
		if imp.Name != nil {
			h.packages[imp.Name.Name] = true
		} else if name, err := strconv.Unquote(imp.Path.Value); err == nil {
			h.packages[path.Base(name)] = true
		}
	}
	for _, decl := range tree.Decls {
		if group, ok := decl.(*ast.GenDecl); ok && group.Tok == token.TYPE {
			for _, spec := range group.Specs {
				if typ, ok := spec.(*ast.TypeSpec); ok {
					h.types[typ.Name.Name] = true
				}
			}
		}
	}
	for _, decl := range tree.Decls {
		if ctx.Err() != nil {
			return
		}
		h.declaration(ctx, decl)
	}
}

// The value receiver keeps type parameters local to their declaration.
func (h nameHighlighter) declaration(ctx context.Context, decl ast.Decl) {
	if fn, ok := decl.(*ast.FuncDecl); ok {
		h.parameters = typeParameters(fn)
	}
	for node := range ast.Preorder(decl) {
		if ctx.Err() != nil {
			return
		}
		switch n := node.(type) {
		case *ast.TypeSpec:
			h.mark(n.Name, typeName)
			h.params(n.TypeParams)
			h.typ(n.Type)
		case *ast.FuncDecl:
			h.mark(n.Name, callName)
		case *ast.FuncType:
			h.params(n.TypeParams)
		case *ast.InterfaceType:
			for _, m := range n.Methods.List {
				for _, name := range m.Names {
					h.mark(name, callName)
				}
			}
		case *ast.Field:
			h.typ(n.Type)
		case *ast.ValueSpec:
			h.typ(n.Type)
		case *ast.CompositeLit:
			h.typ(n.Type)
		case *ast.TypeAssertExpr:
			h.typ(n.Type)
		case *ast.TypeSwitchStmt:
			for _, clause := range n.Body.List {
				if c, ok := clause.(*ast.CaseClause); ok {
					for _, t := range c.List {
						h.typ(t)
					}
				}
			}
		case *ast.ArrayType:
			h.typ(n.Elt)
		case *ast.MapType:
			h.typ(n.Key)
			h.typ(n.Value)
		case *ast.ChanType:
			h.typ(n.Value)
		case *ast.CallExpr:
			h.call(n)
		}
	}
}

type nameHighlighter struct {
	src             string
	file            *token.File
	spans           map[int]span
	types, packages map[string]bool
	parameters      []string
}

// Methods declare their own type parameter names in the receiver, which
// can differ from those on the original type declaration.
func typeParameters(fn *ast.FuncDecl) []string {
	var names []string
	if list := fn.Type.TypeParams; list != nil {
		for _, field := range list.List {
			for _, id := range field.Names {
				names = append(names, id.Name)
			}
		}
	}
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return names
	}
	recv := ast.Unparen(fn.Recv.List[0].Type)
	if ptr, ok := recv.(*ast.StarExpr); ok {
		recv = ast.Unparen(ptr.X)
	}
	var args []ast.Expr
	switch t := recv.(type) {
	case *ast.IndexExpr:
		args = []ast.Expr{t.Index}
	case *ast.IndexListExpr:
		args = t.Indices
	}
	for _, arg := range args {
		if id, ok := arg.(*ast.Ident); ok && id.Name != "_" {
			names = append(names, id.Name)
		}
	}
	return names
}

func (h nameHighlighter) mark(id *ast.Ident, kind role) {
	if id == nil || !id.Pos().IsValid() || id.Name == "_" {
		return
	}
	start := h.file.Offset(id.Pos())
	end := start + len(id.Name)
	if end <= len(h.src) && h.src[start:end] == id.Name {
		h.spans[start] = span{end, kind}
	}
}

func (h nameHighlighter) params(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		for _, name := range field.Names {
			h.mark(name, typeName)
		}
	}
}

// Follow only type positions. For instance, in [size]pkg.Item the array
// length and package qualifier are ordinary identifiers.
func (h nameHighlighter) typ(expr ast.Expr) {
	switch t := ast.Unparen(expr).(type) {
	case *ast.Ident:
		if t.Name != "nil" {
			h.mark(t, typeName)
		}
	case *ast.SelectorExpr:
		h.mark(t.Sel, typeName)
	case *ast.StarExpr:
		h.typ(t.X)
	case *ast.Ellipsis:
		h.typ(t.Elt)
	case *ast.IndexExpr:
		h.typ(t.X)
		h.typ(t.Index)
	case *ast.IndexListExpr:
		h.typ(t.X)
		for _, arg := range t.Indices {
			h.typ(arg)
		}
	case *ast.UnaryExpr:
		if t.Op == token.TILDE {
			h.typ(t.X)
		}
	case *ast.BinaryExpr:
		if t.Op == token.OR {
			h.typ(t.X)
			h.typ(t.Y)
		}
	}
}

// A conversion and a call share the same syntax. Recognize predeclared
// and file-level types, treating ambiguous names as calls without gopls.
func (h nameHighlighter) call(call *ast.CallExpr) {
	fun := ast.Unparen(call.Fun)
	switch x := fun.(type) {
	case *ast.IndexExpr:
		// An index into a slice of functions also looks like instantiation.
		if !h.isType(x.Index) {
			return
		}
		h.typ(x.Index)
		fun = ast.Unparen(x.X)
	case *ast.IndexListExpr:
		for _, arg := range x.Indices {
			h.typ(arg)
		}
		fun = ast.Unparen(x.X)
	case *ast.StarExpr:
		if h.isType(x.X) {
			h.typ(x.X)
		}
		return
	}
	switch x := fun.(type) {
	case *ast.Ident:
		if len(call.Args) > 0 {
			arg := call.Args[0]
			switch x.Name {
			case "make":
				h.typ(arg)
			case "new":
				// new also accepts values. Leave an ambiguous variable alone.
				if h.isType(arg) {
					h.typ(arg)
				}
			}
		}
		if h.knownType(x.Name) {
			h.mark(x, typeName)
			return
		}
		h.mark(x, callName)
	case *ast.SelectorExpr:
		h.mark(x.Sel, callName)
	}
}

// In an ambiguous expression prefer leaving a value neutral to guessing
// from capitalization. Explicit type positions don't need this check.
func (h nameHighlighter) isType(expr ast.Expr) bool {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return h.knownType(x.Name)
	case *ast.SelectorExpr:
		pkg, ok := x.X.(*ast.Ident)
		return ok && h.packages[pkg.Name]
	case *ast.StarExpr:
		return h.isType(x.X)
	case *ast.IndexExpr:
		return h.isType(x.X)
	case *ast.IndexListExpr, *ast.ArrayType, *ast.ChanType, *ast.FuncType, *ast.MapType, *ast.StructType, *ast.InterfaceType:
		return true
	}
	return false
}

func (h nameHighlighter) knownType(name string) bool {
	switch name {
	case "any", "bool", "byte", "comparable", "complex64", "complex128", "error",
		"float32", "float64", "int", "int8", "int16", "int32", "int64", "rune",
		"string", "uint", "uint8", "uint16", "uint32", "uint64", "uintptr":
		return true
	}
	return h.types[name] || slices.Contains(h.parameters, name)
}

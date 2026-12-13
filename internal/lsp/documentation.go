package lsp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/cliffom/turbo-go/internal/project"
)

// DocLink identifies a related symbol in a gopls documentation comment.
type DocLink struct {
	Label, Path string
	Owner       string // Completion declaration to look up before following Label.
	ImportPath  string // Package scope for an imported declaration.
	Position    Position
}

// gopls appends local link definitions in arbitrary order. Their fragments
// use one-based lines and UTF-16 columns, unlike textDocument/hover.
func docLocation(raw string) (DocLink, bool) {
	uri, fragment, _ := strings.Cut(raw, "#")
	path, err := filePath(uri)
	line, col, _ := strings.Cut(fragment, ",")
	row, errRow := strconv.Atoi(line)
	column, errCol := strconv.Atoi(col)
	if err != nil || filepath.Ext(path) != ".go" || errRow != nil || errCol != nil || row < 1 || column < 1 {
		return DocLink{}, false
	}
	return DocLink{Path: path, Position: Position{Line: row - 1, Character: column - 1}}, true
}

var docReference = regexp.MustCompile(`\[([^\[\]\n]+)\]`)

func docBoundary(r rune) bool {
	return r == utf8.RuneError || unicode.IsSpace(r) || unicode.IsPunct(r)
}

// Documentation separates plain text from local references in reading order.
// Preserve arbitrary brackets in declarations, code examples and prose.
func Documentation(text string, completion bool) (string, []DocLink) {
	lines := strings.Split(text, "\n")
	keep := lines[:0]
	defs := make(map[string]DocLink)
	for _, line := range lines {
		name, raw, ok := strings.Cut(line, "]:")
		raw = strings.TrimSpace(raw)
		if ok && strings.HasPrefix(name, "[") && strings.HasPrefix(raw, "file:") {
			if link, valid := docLocation(raw); valid {
				defs[name[1:]] = link
			}
			continue
		}
		keep = append(keep, line)
	}
	var links []DocLink
	if !completion && len(defs) == 0 {
		return strings.TrimSpace(strings.Join(keep, "\n")), nil
	}
	for i, line := range keep {
		if i == 0 || strings.HasPrefix(line, "\t") || strings.HasPrefix(line, "    ") {
			continue
		}
		var out strings.Builder
		last := 0
		for _, m := range docReference.FindAllStringIndex(line, -1) {
			label := line[m[0]+1 : m[1]-1]
			link, ok := defs[label]
			before, _ := utf8.DecodeLastRuneInString(line[:m[0]])
			after, _ := utf8.DecodeRuneInString(line[m[1]:])
			if !docBoundary(before) || !docBoundary(after) {
				continue
			}
			if !ok && (!completion || !symbolReference(label) || strings.HasPrefix(line[m[1]:], "(http") || after == ':') {
				continue
			}
			out.WriteString(line[last:m[0]])
			out.WriteString(label)
			last = m[1]
			if link.Label == "" {
				link.Label = label
				defs[label] = link
				links = append(links, link)
			}
		}
		if last > 0 {
			keep[i] = out.String() + line[last:]
		}
	}
	return strings.TrimSpace(strings.Join(keep, "\n")), links
}

// A plain completion comment has no definition table. Only offer exported
// Go names (including qualified names and methods) for symbol lookup.
func symbolReference(label string) bool {
	parts := strings.Split(strings.TrimPrefix(label, "*"), ".")
	if len(parts) > 3 || !token.IsExported(parts[len(parts)-1]) {
		return false
	}
	for _, part := range parts {
		if !token.IsIdentifier(part) {
			return false
		}
	}
	return true
}

// Parse through the cursor, adding a placeholder for a bare dot. The selector
// may span lines or include comments, and the rest of the file may be incomplete.
func completionSelector(f File, pos Position) (*ast.SelectorExpr, *token.FileSet) {
	src := sourcePrefix(f.Text, pos) + "_"
	fs := token.NewFileSet()
	file, _ := parser.ParseFile(fs, "", src, parser.SkipObjectResolution|parser.AllErrors)
	if file != nil {
		for n := range ast.Preorder(file) {
			if sel, ok := n.(*ast.SelectorExpr); ok && fs.PositionFor(sel.Sel.End(), false).Offset == len(src) {
				return sel, fs
			}
		}
	}
	return nil, fs
}

// Ask gopls where the qualifier is defined. A package's declared name
// need not match any part of its import path.
func completionQualifier(f File, pos Position) (Position, bool) {
	sel, fs := completionSelector(f, pos)
	if sel == nil {
		return Position{}, false
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok {
		return Position{}, false
	}
	return sourcePosition(f.Text, fs.PositionFor(pkg.Pos(), false)), true
}

// The definition starts at the alias, or at the quoted path for an
// unaliased import. Match that position against the same unsaved snapshot.
func importPathAt(f File, pos Position) string {
	fs := token.NewFileSet()
	file, _ := parser.ParseFile(fs, "", f.Text, parser.ImportsOnly)
	if file == nil {
		return ""
	}
	offset := len(sourcePrefix(f.Text, pos))
	for _, imp := range file.Imports {
		if fs.PositionFor(imp.Pos(), false).Offset == offset {
			importPath, _ := strconv.Unquote(imp.Path.Value)
			return importPath
		}
	}
	return ""
}

// Query the end of the whole receiver. On ')' or ']' gopls may instead
// report the type of the last argument or index.
func receiverPosition(f File, pos Position) Position {
	sel, fs := completionSelector(f, pos)
	if sel == nil {
		return pos
	}
	return sourcePosition(f.Text, fs.PositionFor(sel.X.End(), false))
}

func sourcePosition(text string, p token.Position) Position {
	line := text[p.Offset-p.Column+1 : p.Offset]
	return At(p.Line-1, utf8.RuneCountInString(line), line)
}

// gopls returns the name's range in the type declaration. Prefer an open
// overlay, since the type might not exist on disk yet.
func (s *session) receiverName(loc location, path string) (string, error) {
	f, ok := s.files[loc.URI]
	if !ok {
		src, err := project.LocateSource(s.ctx, path, nil)
		if err != nil {
			return "", err
		}
		f.Text = src.Text
	}
	start, end := len(sourcePrefix(f.Text, loc.Range.Start)), len(sourcePrefix(f.Text, loc.Range.End))
	if start >= end || !token.IsIdentifier(f.Text[start:end]) {
		return "", nil
	}
	return f.Text[start:end], nil
}

// sourcePrefix returns the part of the snapshot up to a UTF-16 cursor.
func sourcePrefix(text string, pos Position) string {
	rest := text
	for range pos.Line {
		var ok bool
		_, rest, ok = strings.Cut(rest, "\n")
		if !ok {
			return ""
		}
	}
	line, _, _ := strings.Cut(rest, "\n")
	offset := len(text) - len(rest)
	for i, r := range line {
		if pos.Character == 0 {
			return text[:offset+i]
		}
		pos.Character -= utf16.RuneLen(r)
	}
	if pos.Character == 0 {
		return text[:offset+len(line)]
	}
	return ""
}

// At the start of a call gopls may describe just "()" or an empty
// expression. Use the parsed call even if its closing parenthesis is
// missing. Never move the editor cursor or retarget a linked hover.
func hoverPosition(f File, pos Position) Position {
	prefix := sourcePrefix(f.Text, pos)
	before := strings.TrimRight(prefix, " \t\r\n")
	if !strings.HasSuffix(before, "(") {
		return pos
	}
	// Keep ordinary symbol help on an argument under the cursor.
	if r, _ := utf8.DecodeRuneInString(f.Text[len(prefix):]); unicode.IsLetter(r) || r == '_' {
		return pos
	}
	fs := token.NewFileSet()
	file, _ := parser.ParseFile(fs, "", f.Text, parser.SkipObjectResolution|parser.AllErrors)
	if file == nil {
		return pos
	}
	for n := range ast.Preorder(file) {
		call, ok := n.(*ast.CallExpr)
		if !ok || fs.PositionFor(call.Lparen, false).Offset != len(before)-1 {
			continue
		}
		fun := ast.Unparen(call.Fun)
		switch x := fun.(type) {
		case *ast.IndexExpr:
			fun = ast.Unparen(x.X)
		case *ast.IndexListExpr:
			fun = ast.Unparen(x.X)
		}
		if sel, ok := fun.(*ast.SelectorExpr); ok {
			fun = sel.Sel
		}
		if id, ok := fun.(*ast.Ident); ok {
			return sourcePosition(f.Text, fs.PositionFor(id.Pos(), false))
		}
		break
	}
	return pos
}

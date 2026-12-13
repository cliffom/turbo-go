package lsp

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"
)

// DocLink identifies a related symbol in a gopls documentation comment.
type DocLink struct {
	Label, Path string
	Symbol      string // Completion comments have names but no source coordinates.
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
			if !ok {
				if !completion || !symbolReference(label) || strings.HasPrefix(line[m[1]:], "(http") || after == ':' {
					continue
				}
				link.Symbol = strings.TrimPrefix(label, "*")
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

var completionSelector = regexp.MustCompile(`([\pL_][\pL\pN_]*)\.[\pL\pN_]*$`)

// A completion like log.Fat may refer to [Print] in package log. Use the
// source snapshot, including any unsaved import alias, without inserting it.
func completionSymbol(f File, pos Position, symbol string) string {
	if strings.Contains(symbol, ".") {
		return symbol
	}
	match := completionSelector.FindStringSubmatch(sourcePrefix(f.Text, pos))
	if match == nil {
		return symbol
	}
	pkg := match[1]
	file, _ := parser.ParseFile(token.NewFileSet(), "", f.Text, parser.ImportsOnly)
	if file != nil {
		for _, imp := range file.Imports {
			importPath, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			name := path.Base(importPath)
			if imp.Name != nil {
				name = imp.Name.Name
			}
			if name == pkg {
				return importPath + "." + symbol
			}
		}
	}
	return pkg + "." + symbol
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
			start := fs.PositionFor(id.Pos(), false)
			line := f.Text[start.Offset-start.Column+1 : start.Offset]
			return At(start.Line-1, utf8.RuneCountInString(line), line)
		}
		break
	}
	return pos
}

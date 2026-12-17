package lsp

import (
	"cmp"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/cliffom/turbo-go/internal/project"
)

const (
	symbolLimit    = 100 // gopls also caps workspace/symbol at 100.
	referenceLimit = 500
)

// Go declarations use a subset of the LSP SymbolKind values.
func symbolKind(kind int) string {
	switch kind {
	case 5:
		return "type"
	case 6:
		return "method"
	case 8:
		return "field"
	case 11:
		return "interface"
	case 12:
		return "func"
	case 13:
		return "var"
	case 14:
		return "const"
	case 23:
		return "struct"
	}
	return "symbol"
}

func (s *session) browseLocation(loc location) (BrowseItem, error) {
	item := BrowseItem{Position: loc.Range.Start}
	if item.Position.Line < 0 || item.Position.Character < 0 {
		return BrowseItem{}, errors.New("invalid gopls position")
	}
	if f, ok := s.files[loc.URI]; ok {
		item.Path, item.Library = f.Path, f.Preview
		return item, nil
	}
	path, err := filePath(loc.URI)
	if err != nil {
		return BrowseItem{}, err
	}
	item.Path, item.Library = path, s.library(path)
	return item, nil
}

// gopls.package_symbols groups methods under their receiver even when
// they're defined in other files. Each child has its own file index.
type packageSymbol struct {
	Name           string
	File, Kind     int
	SelectionRange Range
	Children       []packageSymbol
}

func (s *session) packageSymbols(e *Event, data json.RawMessage) error {
	var pkg struct {
		PackageName string
		Files       []string
		Symbols     []packageSymbol
	}
	if err := json.Unmarshal(data, &pkg); err != nil {
		return err
	}
	filter := strings.ToLower(strings.TrimSpace(s.pending.Filter))
	var visit func(string, []packageSymbol) error
	visit = func(prefix string, symbols []packageSymbol) error {
		for _, sym := range symbols {
			name := prefix + sym.Name
			if strings.Contains(strings.ToLower(name), filter) {
				if len(e.Browse) == symbolLimit {
					e.Truncated = true
					return nil
				}
				if sym.File < 0 || sym.File >= len(pkg.Files) {
					return errors.New("invalid gopls package file")
				}
				item, err := s.browseLocation(location{URI: pkg.Files[sym.File], Range: sym.SelectionRange})
				if err != nil {
					return err
				}
				item.Name, item.Kind, item.Package = name, symbolKind(sym.Kind), pkg.PackageName
				e.Browse = append(e.Browse, item)
			}
			if err := visit(name+".", sym.Children); err != nil || e.Truncated {
				return err
			}
		}
		return nil
	}
	return visit("", pkg.Symbols)
}

func (s *session) workspaceSymbols(e *Event, data json.RawMessage) error {
	var symbols []struct {
		Name, ContainerName string
		Kind                int
		Location            location
	}
	if err := json.Unmarshal(data, &symbols); err != nil {
		return err
	}
	e.Truncated = len(symbols) >= symbolLimit
	for _, sym := range symbols[:min(symbolLimit, len(symbols))] {
		item, err := s.browseLocation(sym.Location)
		if err != nil {
			return err
		}
		// symbolStyle=Package gives the declared package name even when
		// it differs from the import path's last component.
		var qualified bool
		item.Package, item.Name, qualified = strings.Cut(sym.Name, ".")
		if !qualified {
			item.Package, item.Name = sym.ContainerName, sym.Name
		}
		item.Kind = symbolKind(sym.Kind)
		e.Browse = append(e.Browse, item)
	}
	return nil
}

func (s *session) sendReferences() error {
	q := s.pending
	return s.send(object{"id": s.wireID(), "method": "textDocument/references", "params": object{
		"textDocument": object{"uri": s.fileURI(q.Path)},
		"position":     object{"line": q.Position.Line, "character": q.Position.Character},
		"context":      object{"includeDeclaration": s.references == nil},
	}})
}

func (s *session) referenceItems(e *Event, data json.RawMessage) error {
	var uses []location
	if err := json.Unmarshal(data, &uses); err != nil {
		return err
	}
	// gopls sends declarations first, so retain them when truncating.
	e.Truncated = len(s.references) > referenceLimit
	refs := s.references[:min(referenceLimit, len(s.references))]
	declarations := make(map[location]bool, len(refs))
	for _, loc := range refs {
		declarations[loc] = true
	}
	for _, loc := range uses {
		delete(declarations, loc)
	}
	for _, loc := range refs {
		item, err := s.browseLocation(loc)
		if err != nil {
			return err
		}
		item.Declaration = declarations[loc]
		e.Browse = append(e.Browse, item)
	}
	slices.SortFunc(e.Browse, func(a, b BrowseItem) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Position.Line, b.Position.Line), cmp.Compare(a.Position.Character, b.Position.Character))
	})
	s.excerpts(e.Browse)
	return nil
}

// Read a closed file at most once. Keep locations if source disappears
// between the query and the reply, leaving the jump to report the error.
func (s *session) excerpts(items []BrowseItem) {
	var lines []string
	for i := range items {
		item := &items[i]
		if i == 0 || items[i-1].Path != item.Path {
			f, ok := s.files[s.fileURI(item.Path)]
			if !ok {
				src, err := project.LocateSearchResult(s.ctx, item.Path, nil)
				if err != nil {
					lines = nil
					continue
				}
				f.Text = src.Text
			}
			lines = strings.Split(f.Text, "\n")
		}
		pos := item.Position
		if pos.Line < len(lines) {
			item.Excerpt, item.MatchByte = pos.referenceExcerpt(lines[pos.Line])
		}
	}
}

// MatchesLine checks whether a reference still has the same surrounding
// text when a previously closed file is opened. Symbols have no excerpt.
func (i BrowseItem) MatchesLine(line string) bool {
	if i.Excerpt == "" {
		return true
	}
	raw, offset := i.Position.referenceExcerpt(line)
	return raw == i.Excerpt && offset == i.MatchByte
}

func (p Position) referenceExcerpt(line string) (string, int) {
	col, ok := p.Column(line)
	if !ok {
		return "", 0
	}
	// Avoid retaining the source file or copying a whole generated line
	// into a rune slice for each reference on that line.
	start, at, end, n := 0, len(line), len(line), 0
	for i := range line {
		if n == col-40 {
			start = i
		}
		if n == col {
			at = i
		}
		if n == col+80 {
			end = i
			break
		}
		n++
	}
	return strings.Clone(line[start:end]), at - start
}

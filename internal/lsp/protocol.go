// Package lsp exchanges versioned Go source snapshots and language queries
// with a private gopls process. It never accesses live editor state.
package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
)

// File is an immutable snapshot. Named files have absolute paths.
// Drafts use the empty string or a unique display name as their key.
type File struct {
	Path, Text     string
	Version        int
	Saved, Preview bool
}

// Position uses zero-based lines and UTF-16 code units.
type Position struct{ Line, Character int }

// At converts an editor cursor to an LSP position.
func At(row, col int, text string) Position {
	p := Position{Line: row}
	for _, r := range text {
		if col <= 0 {
			break
		}
		p.Character += utf16.RuneLen(r)
		col--
	}
	return p
}

// Column rejects a stale offset or a position inside a surrogate pair.
func (p Position) Column(line string) (int, bool) {
	n := 0
	for _, r := range line {
		if p.Character <= 0 {
			break
		}
		p.Character -= utf16.RuneLen(r)
		n++
	}
	return n, p.Character == 0
}

// Range is a half-open span in one file.
type Range struct{ Start, End Position }

// Edit replaces a range in the original snapshot.
type Edit struct {
	Range   Range
	NewText string
}

// Suggestion includes the primary replacement and optional import edits.
type Suggestion struct {
	Kind                         int
	Label, Detail, Documentation string
	TextEdit                     *Edit
	AdditionalTextEdits          []Edit
	InsertTextFormat             int
}

// LSP CompletionItemKind and InsertTextFormat values.
const (
	CompletionMethod   = 2
	CompletionFunction = 3
	CompletionField    = 5
	CompletionVariable = 6
	insertSnippet      = 2
)

// HasSignature reports whether gopls supplied a Go function signature.
func (s Suggestion) HasSignature() bool { return strings.HasPrefix(s.Detail, "func(") }

// Signature omits the import annotation gopls can append to a signature.
func (s Suggestion) Signature() string {
	signature, _, _ := strings.Cut(s.Detail, ` (from "`)
	return signature
}

// FieldOrVariable reports whether the completion names a field or variable.
func (s Suggestion) FieldOrVariable() bool {
	return s.Kind == CompletionField || s.Kind == CompletionVariable
}

// Callable includes function-valued fields and variables such as flag.FlagSet.Usage.
func (s Suggestion) Callable() bool {
	return s.Kind == CompletionFunction || s.Kind == CompletionMethod || (s.FieldOrVariable() && s.HasSignature())
}

// Member reports whether gopls identified a method or field.
func (s Suggestion) Member() bool { return s.Kind == CompletionMethod || s.Kind == CompletionField }

// DiagnosticCode retains symbolic gopls codes. Numeric codes from other
// producers have no matching local topics and must not drop the report.
type DiagnosticCode string

// UnmarshalJSON accepts string codes and ignores non-string codes.
func (c *DiagnosticCode) UnmarshalJSON(data []byte) error {
	*c = ""
	if len(data) > 0 && data[0] == '"' {
		return json.Unmarshal(data, (*string)(c))
	}
	return nil
}

// Diagnostic describes a problem in a specific version of an open file.
type Diagnostic struct {
	Code     DiagnosticCode
	Range    Range
	Severity int
	Message  string
}

// BrowseItem is a symbol or reference in the queried snapshot.
type BrowseItem struct {
	Path, Name, Kind, Package, Excerpt string
	MatchByte                          int // UTF-8 offset of the reference within the untrimmed excerpt.
	Position                           Position
	Library, Declaration               bool
}

// Method identifies an editor request, independent of the JSON-RPC method on the wire.
type Method string

// Editor requests and the internal definition lookup used to resolve imports.
const (
	Completion       Method = "completion"
	Hover            Method = "hover"
	Definition       Method = "definition"
	TypeDefinition   Method = "typeDefinition"
	Resolve          Method = "resolve"
	importDefinition Method = "importDefinition"
	PackageSymbols   Method = "packageSymbols"
	WorkspaceSymbols Method = "workspaceSymbols"
	References       Method = "references"
	OrganizeImports  Method = "organizeImports"
)

// Request identifies a cursor query. ID zero cancels the current query.
type Request struct {
	ID       int
	Method   Method
	Path     string
	Filter   string
	Position Position
	Target   DocLink // Optional hover destination. Path and Position remain the editor origin.
}

// State replaces the previous desired server state in its entirety.
type State struct {
	Files []File
	Query Request
}

// Event is a status change, a diagnostic publication, or a query reply.
type Event struct {
	Status        string
	Ready, Failed bool
	Path          string
	Version       int
	Problems      []Diagnostic
	ID            int
	Browse        []BrowseItem
	Truncated     bool
	Suggestions   []Suggestion
	ImportEdits   []Edit
	Documentation string
	Receiver      string
	ImportPath    string
	Definition    *Position
	Library       bool
	Err           error
}

type object = map[string]any

func uri(path string) string { return (&url.URL{Scheme: "file", Path: path}).String() }

func filePath(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "file" || u.Host != "" || !filepath.IsAbs(u.Path) {
		return "", errors.New("invalid gopls file location")
	}
	return filepath.Clean(u.Path), nil
}

type location struct {
	URI   string
	Range Range
}

type message struct {
	ID             json.RawMessage
	Method         string
	Params, Result json.RawMessage
	Error          *struct{ Message string }
}

func readMessage(r *bufio.Reader) (message, error) {
	var m message
	size := 0
	for {
		line, err := r.ReadSlice('\n')
		if err != nil {
			return m, err
		}
		if len(line) == 2 && line[0] == '\r' {
			break
		}
		key, value, _ := strings.Cut(string(line), ":")
		if strings.EqualFold(key, "Content-Length") {
			size, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil {
				return m, err
			}
		}
	}
	if size <= 0 || size > 32<<20 {
		return m, fmt.Errorf("invalid gopls content length %d", size)
	}
	body := make([]byte, size)
	if _, err := io.ReadFull(r, body); err != nil {
		return m, err
	}
	err := json.Unmarshal(body, &m)
	return m, err
}

func writeMessage(w io.Writer, body object) error {
	body["jsonrpc"] = "2.0"
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(w, "Content-Length: %d\r\n\r\n", len(data)); err != nil {
		return err
	}
	_, err = w.Write(data)
	return err
}

func (s *session) reply(m message) Event {
	q := s.pending
	e := Event{ID: q.ID}
	if m.Error != nil {
		e.Err = errors.New(m.Error.Message)
		return e
	}
	switch q.Method {
	case PackageSymbols:
		e.Err = s.packageSymbols(&e, m.Result)
	case WorkspaceSymbols:
		e.Err = s.workspaceSymbols(&e, m.Result)
	case References:
		e.Err = s.referenceItems(&e, m.Result)
	case OrganizeImports:
		id := s.fileURI(q.Path)
		e.ImportEdits, e.Err = importEdits(m.Result, id, s.files[id].Version)
	case Completion:
		var result struct{ Items []Suggestion }
		e.Err = json.Unmarshal(m.Result, &result)
		for _, item := range result.Items {
			if item.TextEdit != nil && item.InsertTextFormat != insertSnippet {
				e.Suggestions = append(e.Suggestions, item)
			}
		}
	case Hover:
		var result struct{ Contents struct{ Value string } }
		e.Err = json.Unmarshal(m.Result, &result)
		e.Documentation = strings.TrimSpace(result.Contents.Value)
	case Resolve:
		var result struct{ Matches []struct{ Location location } }
		e.Err = json.Unmarshal(m.Result, &result)
		if e.Err == nil && len(result.Matches) == 1 {
			loc := result.Matches[0].Location
			e.Path, e.Err = filePath(loc.URI)
			e.Definition = &loc.Range.Start
		}
	case importDefinition:
		var locs []location
		e.Err = json.Unmarshal(m.Result, &locs)
		if e.Err == nil && len(locs) == 1 && locs[0].URI == s.fileURI(q.Path) {
			e.ImportPath = importPathAt(s.files[locs[0].URI], locs[0].Range.Start)
		}
	case TypeDefinition:
		var locs []location
		e.Err = json.Unmarshal(m.Result, &locs)
		if e.Err == nil && len(locs) == 1 {
			e.Path, e.Err = filePath(locs[0].URI)
			if e.Err == nil {
				e.Receiver, e.Err = s.receiverName(locs[0], e.Path)
			}
		}
	case Definition:
		var locs []location
		e.Err = json.Unmarshal(m.Result, &locs)
		if len(locs) > 0 && e.Err == nil {
			e.Path, e.Err = filePath(locs[0].URI)
			if e.Err == nil {
				e.Definition = &locs[0].Range.Start
				if open, ok := s.files[locs[0].URI]; ok && !open.Preview {
					e.Path = open.Path
				} else {
					e.Library = s.library(e.Path)
				}
			}
		}
	}
	return e
}

package lsp

import (
	"bytes"
	"encoding/json"
	"errors"
)

const organizeKind = "source.organizeImports"

// Only accept the versioned, single-document text edits returned by gopls.
// Never execute server commands or apply resource operations.
func importEdits(data []byte, uri string, version int) ([]Edit, error) {
	var actions []struct {
		Kind              string
		Edit              json.RawMessage
		Command, Disabled json.RawMessage
	}
	if err := json.Unmarshal(data, &actions); err != nil {
		return nil, err
	}
	if len(actions) == 0 {
		return nil, nil
	}
	invalid := errors.New("unsupported import action")
	if len(actions) != 1 || actions[0].Kind != organizeKind || actions[0].Command != nil || actions[0].Disabled != nil {
		return nil, invalid
	}
	// Reject missing fields instead of treating them as edits at offset zero.
	type point struct{ Line, Character *int }
	var edit struct {
		DocumentChanges []struct {
			TextDocument struct {
				URI     string
				Version int
			}
			Edits []struct {
				Range   struct{ Start, End point }
				NewText *string
			}
		}
	}
	decoder := json.NewDecoder(bytes.NewReader(actions[0].Edit))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&edit) != nil || len(edit.DocumentChanges) != 1 {
		return nil, invalid
	}
	change := edit.DocumentChanges[0]
	if change.TextDocument.URI != uri || version == 0 || change.TextDocument.Version != version {
		return nil, errors.New("stale import edits")
	}
	if change.Edits == nil {
		return nil, invalid
	}
	var edits []Edit
	for _, e := range change.Edits {
		a, z := e.Range.Start, e.Range.End
		if a.Line == nil || a.Character == nil || z.Line == nil || z.Character == nil || e.NewText == nil {
			return nil, invalid
		}
		edits = append(edits, Edit{Range{Position{*a.Line, *a.Character}, Position{*z.Line, *z.Character}}, *e.NewText})
	}
	return edits, nil
}

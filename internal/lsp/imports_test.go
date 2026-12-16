package lsp

import (
	"strings"
	"testing"
)

func TestImportEdits(t *testing.T) {
	const id = "file:///main.go"
	const doc = `{"textDocument":{"uri":"file:///main.go","version":3},"edits":[{"range":{"start":{"line":1,"character":0},"end":{"line":2,"character":0}},"newText":""}]}`
	const good = `[{"kind":"source.organizeImports","edit":{"documentChanges":[` + doc + `]}}]`
	if edits, err := importEdits([]byte(good), id, 3); err != nil || len(edits) != 1 || edits[0].Range.End.Line != 2 {
		t.Fatal(edits, err)
	}
	for _, empty := range []string{"null", "[]"} {
		if edits, err := importEdits([]byte(empty), id, 3); err != nil || len(edits) != 0 {
			t.Fatal(edits, err)
		}
	}
	for _, change := range [][2]string{
		{"version\":3", "version\":2"},
		{"main.go", "other.go"},
		{"source.organizeImports", "quickfix"},
		{doc, doc + "," + doc},
		{doc, `{"kind":"delete","uri":"file:///main.go"}`},
		{`"kind":`, `"command":{"command":"other"},"kind":`},
		{`"edit":`, `"disabled":{"reason":"unsupported"},"edit":`},
		{`"documentChanges":`, `"changes":{},"documentChanges":`},
		{`"newText":""`, `"newText":null`},
		{`"line":1,`, ""},
	} {
		bad := strings.Replace(good, change[0], change[1], 1)
		if edits, err := importEdits([]byte(bad), id, 3); err == nil || len(edits) != 0 {
			t.Fatalf("accepted %s", bad)
		}
	}
}

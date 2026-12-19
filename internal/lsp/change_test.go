package lsp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestServerSync(t *testing.T) {
	for _, tc := range []struct {
		mode string
		want syncKind
	}{
		{"null", syncFull}, {"{}", syncFull},
		{fmt.Sprint(syncNone), syncNone}, {fmt.Sprint(syncFull), syncFull},
		{fmt.Sprint(syncIncremental), syncIncremental},
		{fmt.Sprintf(`{"change":%d,"openClose":true}`, syncIncremental), syncIncremental},
	} {
		raw := fmt.Sprintf(`{"capabilities":{"textDocumentSync":%s}}`, tc.mode)
		if got := serverSync(json.RawMessage(raw)); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.mode, got, tc.want)
		}
	}
}

type wireChange struct {
	Range *Range
	Text  string
}

func (c wireChange) apply(before string) string {
	if c.Range == nil {
		return c.Text
	}
	return sourcePrefix(before, c.Range.Start) + c.Text + before[len(sourcePrefix(before, c.Range.End)):]
}

func TestContentChange(t *testing.T) {
	pad := strings.Repeat("λ🙂\n", 500)
	for _, tc := range []struct {
		before, after string
		partial       bool
	}{
		{"a", "ab", false},
		{pad, strings.Repeat("abc", 900), false},
		{pad + "\r\n", pad + "\n", false},
		{pad + "x", pad + "x!", true},
		{pad + "\n", pad, true},
		{"Å🙂" + pad, "Å🙃" + pad, true},
		{"☀" + pad, "✀" + pad, true},
		{"a🙂界\nhello" + pad, "a🙂π\nfoo\nbar" + pad, true},
		{pad + "abc" + pad, pad + "a\nx\nc" + pad, true},
		{pad, pad, true},
	} {
		for _, mode := range []syncKind{syncFull, syncIncremental} {
			body, err := json.Marshal(mode.change(tc.before, tc.after))
			if err != nil {
				t.Fatal(err)
			}
			var change wireChange
			if err := json.Unmarshal(body, &change); err != nil {
				t.Fatal(err)
			}
			if (change.Range != nil) != (tc.partial && mode == syncIncremental) || change.apply(tc.before) != tc.after {
				t.Fatalf("mode %v, invalid replacement of %d bytes with %d, range %+v", mode, len(tc.before), len(tc.after), change.Range)
			}
		}
	}
}

func TestCoalescedLanguageChanges(t *testing.T) {
	path := filepath.Join(t.TempDir(), "main.go")
	pad := strings.Repeat("// 界\n", 400)
	initial := File{Path: path, Text: pad + "// 🙂abc\n", Version: 1}
	latest := File{Path: path, Text: pad + "// 🙂xyz\n", Version: 9, Saved: true}
	var buf bytes.Buffer
	s := session{
		ctx: t.Context(), cancel: func() {}, syncKind: syncIncremental, output: &buf,
		folders: map[string]documentPath{path: {filepath.Dir(path), path}},
	}
	send := func(file File, query Request) {
		t.Helper()
		s.state = &State{Files: []File{file}, Query: query}
		if err := s.sync(); err != nil {
			t.Fatal(err)
		}
	}
	reader := bufio.NewReader(&buf)
	read := func(method string) json.RawMessage {
		t.Helper()
		msg, err := readMessage(reader)
		if err != nil || msg.Method != method {
			t.Fatalf("want %s, got %s, %v", method, msg.Method, err)
		}
		return msg.Params
	}
	send(initial, Request{ID: 1, Path: path, Method: Completion})
	read("textDocument/didOpen")
	read("textDocument/completion")
	send(latest, Request{})
	read("$/cancelRequest")
	var changes struct {
		ContentChanges []wireChange
		TextDocument   struct{ Version int }
	}
	if err := json.Unmarshal(read("textDocument/didChange"), &changes); err != nil {
		t.Fatal(err)
	}
	if len(changes.ContentChanges) != 1 || changes.TextDocument.Version != latest.Version {
		t.Fatal("wrong change version or count")
	}
	change := changes.ContentChanges[0]
	if change.Range == nil || change.Range.Start != (Position{Line: 400, Character: 5}) || change.apply(initial.Text) != latest.Text {
		t.Fatalf("lost coalesced edits: %+v", change.Range)
	}
	read("textDocument/didSave")
	for i, text := range []string{initial.Text, latest.Text} {
		previous := s.files[uri(path)].Text
		send(File{Path: path, Text: text, Version: latest.Version + i + 1}, Request{})
		changes.ContentChanges = nil
		if err := json.Unmarshal(read("textDocument/didChange"), &changes); err != nil ||
			len(changes.ContentChanges) != 1 || changes.ContentChanges[0].apply(previous) != text {
			t.Fatal("undo or redo did not reconstruct the snapshot", err)
		}
	}
	s.files = nil
	send(latest, Request{})
	var open struct{ TextDocument struct{ Text string } }
	if err := json.Unmarshal(read("textDocument/didOpen"), &open); err != nil || open.TextDocument.Text != latest.Text {
		t.Fatal("restart did not open complete snapshot", err)
	}
}

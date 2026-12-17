package lsp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveBrowse(t *testing.T) {
	exe, home, _ := isolateGopls(t)
	root, err := filepath.EvalSymlinks(home)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, src string) string {
		t.Helper()
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	write("first/go.mod", "module example.com/first\n\ngo 1.25\n")
	write("second/go.mod", "module example.com/second\n\ngo 1.25\n")
	lib := write("first/lib/widgets.go", "package widgets\nfunc FindNeedle() {}\n")
	main := write("first/main.go", "package main\nfunc main() {}\n")
	write("first/helper.go", "package main\ntype Worker struct{}\n")
	other := write("second/other.go", "package other\n")
	const prefix = "func main() { _ = \"🌱\"; alias."
	const call = prefix + "FindNeedle() }"
	files := []File{
		{Path: main, Version: 2, Text: "package main\nimport alias \"example.com/first/lib\"\n" + call +
			"\nfunc (Worker) Work() {}\nfunc shadow(){FindNeedle := func(){}; FindNeedle()}\n"},
		{Path: other, Version: 3, Text: "package other\nfunc FindNeedle() {}\n"},
		{Version: 4, Text: "package main\nimport \"fmt\"\nfunc ScratchNeedle() { fmt.Println(); ScratchNeedle() }\n"},
	}
	// A fresh process must rebuild all overlays from the same snapshots.
	for _, run := range []string{"initial", "restart"} {
		t.Run(run, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
			inbox := make(chan State, 1)
			events := make(chan Event)
			done := make(chan struct{})
			go func() { defer close(done); Run(ctx, exe, inbox, events) }()
			defer func() { cancel(); <-done }()
			query := func(q Request) []BrowseItem {
				t.Helper()
				inbox <- State{Files: files, Query: q}
				for {
					select {
					case <-ctx.Done():
						t.Fatalf("%+v: %v", q, ctx.Err())
					case e := <-events:
						if e.Err != nil {
							t.Fatalf("%+v: %v", q, e.Err)
						}
						if e.ID == q.ID {
							return e.Browse
						}
					}
				}
			}
			method := query(Request{ID: 1, Method: "packageSymbols", Path: main, Filter: "worker.wor"})
			if len(method) != 1 || method[0].Name != "Worker.Work" || method[0].Package != "main" || method[0].Path != main || method[0].Kind != "method" || method[0].Position != (Position{3, 14}) {
				t.Fatalf("package method: %+v", method)
			}
			pos := At(2, len([]rune(prefix)), prefix)
			refs := query(Request{ID: 2, Method: "references", Path: main, Position: pos})
			if len(refs) != 2 || !refs[0].Declaration || refs[0].Path != lib || refs[0].Excerpt != "func FindNeedle() {}" ||
				refs[1].Declaration || refs[1].Path != main || refs[1].Position != pos || refs[1].Excerpt != call {
				t.Fatalf("references: %+v", refs)
			}
			hits := query(Request{ID: 3, Method: "workspaceSymbols", Path: main, Filter: "FindNeedle"})
			seen := map[string]string{}
			for _, item := range hits {
				if item.Name == "FindNeedle" && item.Kind == "func" {
					seen[item.Path] = item.Package
				}
			}
			if seen[lib] != "widgets" || seen[other] != "other" {
				t.Fatalf("workspace symbols: %+v", hits)
			}
			scratch := query(Request{ID: 4, Method: "packageSymbols"})
			if len(scratch) != 1 || scratch[0].Path != "" || scratch[0].Name != "ScratchNeedle" {
				t.Fatalf("scratch: %+v", scratch)
			}
			uses := query(Request{ID: 5, Method: "references", Position: Position{2, 6}})
			if len(uses) != 2 || uses[0].Path != "" || !uses[0].Declaration || uses[1].Declaration || !strings.Contains(uses[1].Excerpt, "ScratchNeedle()") {
				t.Fatalf("scratch references: %+v", uses)
			}
			if hits := query(Request{ID: 6, Method: "workspaceSymbols", Path: other}); len(hits) == 0 {
				t.Fatal("empty filter returned no symbols")
			}
			libSymbols := query(Request{ID: 7, Method: "workspaceSymbols", Filter: "fmt.Println"})
			if len(libSymbols) == 0 || libSymbols[0].Name != "Println" || libSymbols[0].Package != "fmt" || !libSymbols[0].Library {
				t.Fatalf("library symbols: %+v", libSymbols)
			}
		})
	}
}

func TestBrowseCancellation(t *testing.T) {
	var output bytes.Buffer
	events := make(chan Event, 4)
	s := session{ctx: t.Context(), cancel: func() {}, output: &output, events: events, state: &State{}}
	reader := bufio.NewReader(&output)
	expect := func(method, id, params string) {
		t.Helper()
		m, err := readMessage(reader)
		if err != nil || m.Method != method || string(m.ID) != id || !strings.Contains(string(m.Params), params) {
			t.Fatalf("got %s %s %s, %v; want %s %s %s", m.Method, m.ID, m.Params, err, method, id, params)
		}
	}
	send := func(q Request) {
		t.Helper()
		s.state.Query = q
		if err := s.sync(); err != nil {
			t.Fatal(err)
		}
	}
	reply := func(id, result string) {
		t.Helper()
		if err := s.handle(message{ID: json.RawMessage(id), Result: json.RawMessage(result)}); err != nil {
			t.Fatal(err)
		}
	}
	send(Request{ID: 1, Method: "workspaceSymbols", Filter: "Old"})
	expect("workspace/symbol", "1", `"query":"Old"`)
	send(Request{ID: 2, Method: "references", Path: "/new.go"})
	expect("$/cancelRequest", "", `"id":1`)
	expect("textDocument/references", "2", `"includeDeclaration":true`)
	reply("1", "null")
	reply("2", `[{"uri":"file:///new.go"}]`)
	expect("textDocument/references", "-3", `"includeDeclaration":false`)
	send(Request{})
	expect("$/cancelRequest", "", `"id":-3`)
	send(Request{ID: 3, Method: "references", Path: "/new.go"})
	expect("textDocument/references", "3", `"includeDeclaration":true`)
	reply("-3", "null")
	reply("3", "[]")
	if len(events) != 1 {
		t.Fatalf("stale replies: %d events", len(events))
	}
	if e := <-events; e.ID != 3 || len(e.Browse) != 0 || e.Err != nil {
		t.Fatalf("empty reply: %+v", e)
	}
	send(Request{ID: 4, Method: "references", Path: "/new.go"})
	reply("4", `[{"uri":"file:///new.go"}]`)
	reply("-5", `{"bad":"reply"}`)
	if len(events) != 1 || (<-events).Err == nil || s.references != nil {
		t.Fatal("invalid uses reply left pending state")
	}
}

func TestBrowseLimits(t *testing.T) {
	const file = "file:///pkg/unsaved.go"
	s := session{ctx: t.Context(), pending: Request{ID: 1, Method: "packageSymbols"}, files: map[string]File{file: {Path: "/pkg/unsaved.go", Text: strings.Repeat("🌱 needle\n", referenceLimit)}}}
	symbols := make([]packageSymbol, symbolLimit+1)
	for i := range symbols {
		symbols[i] = packageSymbol{Name: "field", Kind: 8}
	}
	symbols[symbolLimit].Name = "Last"
	raw, err := json.Marshal(object{"files": []string{file}, "symbols": symbols})
	if err != nil {
		t.Fatal(err)
	}
	if e := s.reply(message{Result: raw}); e.Err != nil || len(e.Browse) != symbolLimit || !e.Truncated {
		t.Fatalf("unbounded package: %d, %v, %v", len(e.Browse), e.Truncated, e.Err)
	}
	s.pending.Filter = "last"
	if e := s.reply(message{Result: raw}); e.Err != nil || len(e.Browse) != 1 || e.Truncated || e.Browse[0].Name != "Last" {
		t.Fatalf("filter applied after truncating: %+v", e)
	}
	s.pending = Request{ID: 2, Method: "references"}
	for i := range referenceLimit + 1 {
		s.references = append(s.references, location{URI: file, Range: Range{Start: Position{i, 3}}})
	}
	s.references[0].Range.Start.Character = 1 // Inside a surrogate pair.
	e := s.reply(message{Result: json.RawMessage("[]")})
	if e.Err != nil || !e.Truncated || len(e.Browse) != referenceLimit || e.Browse[0].Excerpt != "" || e.Browse[1].Excerpt != "🌱 needle" {
		t.Fatalf("bad excerpt or limit: %d, %v, %v", len(e.Browse), e.Truncated, e.Err)
	}
}

func TestInvalidBrowseLocations(t *testing.T) {
	for _, tc := range []struct{ method, raw string }{
		{"packageSymbols", `{"files":["file:///a.go"],"symbols":[{"name":"Test","file":-1}]}`},
		{"workspaceSymbols", `[{"name":"a.Test","location":{"uri":"https://example.com/a.go"}}]`},
		{"workspaceSymbols", `[{"name":"a.Test","location":{"uri":"file:///a.go","range":{"start":{"line":-1}}}}]`},
	} {
		s := session{ctx: t.Context(), pending: Request{ID: 4, Method: tc.method}}
		if e := s.reply(message{Result: json.RawMessage(tc.raw)}); e.Err == nil {
			t.Fatalf("accepted malformed symbol: %s", tc.raw)
		}
	}
}

func TestReferenceExcerpt(t *testing.T) {
	line := strings.Repeat("🌱", 80) + "FindNeedle" + strings.Repeat("東", 100)
	pos := Position{Line: 3, Character: 160}
	item := BrowseItem{Position: pos}
	item.Excerpt, item.MatchByte = pos.referenceExcerpt(line)
	want := strings.Repeat("🌱", 40) + "FindNeedle" + strings.Repeat("東", 70)
	if item.Excerpt != want || !item.MatchesLine(line) || item.MatchesLine(strings.Replace(line, "FindNeedle", "Other", 1)) || item.MatchesLine("short") {
		t.Fatalf("excerpt: %q", item.Excerpt)
	}
}

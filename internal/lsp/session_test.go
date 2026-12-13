package lsp

import (
	"context"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveScratch(t *testing.T) {
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GOPROXY", "off")
	t.Setenv("TMPDIR", home)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	events := make(chan Event)
	inbox := make(chan State, 1)
	done := make(chan struct{})
	go func() { defer close(done); Run(ctx, exe, inbox, events) }()
	defer func() { cancel(); <-done }()
	send := func(state State) {
		select {
		case inbox <- state:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	await := func(want func(Event) bool) Event {
		t.Helper()
		for {
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case e := <-events:
				if e.Err != nil {
					t.Fatalf("%s: %v", e.Status, e.Err)
				}
				if want(e) {
					return e
				}
			}
		}
	}
	f := File{Text: "package main\nimport \"fmt\"\nfunc main(){ fmtt.Println(42) }\n", Version: 1}
	send(State{Files: []File{f}})
	await(func(e Event) bool {
		for _, d := range e.Problems {
			if strings.Contains(d.Message, "undefined: fmtt") {
				return true
			}
		}
		return false
	})
	f.Text = strings.Replace(f.Text, "fmtt", "fmt", 1)
	f.Version++
	send(State{Files: []File{f}})
	await(func(e Event) bool { return e.Version == 2 && len(e.Problems) == 0 })
	query := func(id int, method string, col int) Event {
		send(State{Files: []File{f}, Query: Request{ID: id, Method: method, Position: Position{2, col}}})
		return await(func(e Event) bool { return e.ID == id })
	}
	if e := query(1, "hover", 19); !strings.Contains(e.Documentation, "Println") {
		t.Fatalf("hover: %+v", e)
	}
	if e := query(2, "definition", 19); e.Definition == nil || !e.Library || filepath.Base(e.Path) != "print.go" {
		t.Fatalf("definition: %+v", e)
	}
	f.Text = "package main\nimport \"fmt\"\nfunc main(){ fmt.Pr }\n"
	f.Version++
	printlnDoc := ""
	for _, item := range query(3, "completion", 19).Suggestions {
		if item.Label == "Println" {
			printlnDoc = item.Documentation
		}
	}
	if !strings.Contains(printlnDoc, "Println formats") || !strings.Contains(printlnDoc, "newline") {
		t.Fatalf("expected full Println documentation, got %q", printlnDoc)
	}
	f.Text = "package main\n\nfunc main(){ strings.ToU }\n"
	f.Version++
	e := query(4, "completion", 24)
	found := false
	for _, v := range e.Suggestions {
		if v.Label == "ToUpper" && len(v.AdditionalTextEdits) > 0 {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing import edit: %+v", e.Suggestions)
	}
	f.Text = "package main\n// Hello describes an unsaved function.\nfunc Hello() {}\n"
	f.Version++
	if e := query(5, "hover", 7); !strings.Contains(e.Documentation, "unsaved function") {
		t.Fatalf("unsaved documentation: %+v", e)
	}
	if e := query(6, "hover", 14); e.Documentation != "" {
		t.Fatalf("unexpected documentation at end of line: %+v", e)
	}
	matches, _ := filepath.Glob(filepath.Join(home, "tgo-scratch-*", "main.go"))
	if len(matches) > 0 {
		t.Fatal("source persisted", matches)
	}
}

package lsp

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func isolateGopls(t *testing.T) (exe, home, telemetry string) {
	t.Helper()
	exe, err := exec.LookPath("gopls")
	if err != nil {
		t.Skip("make integration installs gopls")
	}
	// Keep the build cache when isolating HOME so the Go tool doesn't
	// start rebuilding the standard library as a short test shuts down.
	if os.Getenv("GOCACHE") == "" {
		cache, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("GOCACHE", filepath.Join(cache, "go-build"))
	}
	home = t.TempDir()
	t.Setenv("GOWORK", "auto")
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", home)
	t.Setenv("GOPROXY", "off")
	t.Setenv("TMPDIR", home)
	// Both tools can spawn detached telemetry helpers that outlive cleanup.
	// gopls reads its default mode even when Go uses TEST_TELEMETRY_DIR.
	config, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(home, config); err != nil || !filepath.IsLocal(rel) {
		t.Fatal("configuration directory outside scratch home")
	}
	telemetry = filepath.Join(config, "go", "telemetry")
	if err := os.MkdirAll(telemetry, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(telemetry, "mode"), []byte("off\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TEST_TELEMETRY_DIR", telemetry)

	return exe, home, telemetry
}

// A restart receives both unsaved buffers in its initial snapshot.
func TestLiveDraftsAtStartup(t *testing.T) {
	exe, _, _ := isolateGopls(t)
	ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
	events := make(chan Event)
	inbox := make(chan State, 1)
	done := make(chan struct{})
	go func() { defer close(done); Run(ctx, exe, inbox, events) }()
	defer func() { cancel(); <-done }()
	inbox <- State{Files: []File{
		{Text: "package main\nfunc main() { firstMissing() }", Version: 3},
		{Path: "NONAME2.GO", Text: "package main\nfunc main() { secondMissing() }", Version: 9},
	}}
	want := map[string]string{"": "firstMissing", "NONAME2.GO": "secondMissing"}
	for len(want) > 0 {
		select {
		case <-ctx.Done():
			t.Fatalf("missing diagnostics for %v", want)
		case e := <-events:
			if e.Err != nil {
				t.Fatal(e.Err)
			}
			for _, d := range e.Problems {
				if name, ok := want[e.Path]; ok && strings.Contains(d.Message, "undefined: "+name) {
					delete(want, e.Path)
				}
			}
		}
	}
}

func TestLiveScratch(t *testing.T) {
	exe, home, telemetry := isolateGopls(t)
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
	// A second unnamed file has its own package, even with identical symbols.
	other := File{Path: "NONAME2.GO", Text: "package main\nfunc Hello() { missing() }\n", Version: 7}
	send(State{Files: []File{f, other}})
	await(func(e Event) bool {
		if e.Path != other.Path || e.Version != other.Version {
			return false
		}
		for _, d := range e.Problems {
			if strings.Contains(d.Message, "undefined: missing") {
				return true
			}
		}
		return false
	})
	if e := query(7, "hover", 7); !strings.Contains(e.Documentation, "unsaved function") {
		t.Fatalf("original draft lost its declaration: %+v", e)
	}
	if _, err := os.Stat(filepath.Join(telemetry, "local")); err == nil {
		t.Fatal("scratch analysis created local telemetry")
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	matches, _ := filepath.Glob(filepath.Join(home, "tgo-scratch-*", "main.go"))
	if len(matches) > 0 {
		t.Fatal("source persisted", matches)
	}
}

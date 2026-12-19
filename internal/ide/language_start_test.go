package ide

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestLanguageIdleBlank(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.startLanguage(filepath.Join(t.TempDir(), "missing-gopls"))
	for _, id := range []commandID{cmdCompletion, cmdDefinition, cmdHover, cmdOrganizeImports, cmdPackageSymbols, cmdWorkspaceSymbols, cmdReferences, cmdRestart} {
		if reason := a.disabled(id); reason != "" {
			t.Fatalf("%s disabled before first edit: %s", id, reason)
		}
	}
	checkIdle := func() {
		t.Helper()
		a.syncLanguage()
		if !a.lang.firstSync || len(a.lang.sent.Files) != 0 || a.lang.serial != 0 {
			t.Fatal("blank editor sent a language snapshot")
		}
	}
	checkIdle()
	press(a, tcell.KeyCtrlP)
	checkIdle()
	press(a, tcell.KeyEsc)
	a.execute(cmdHelp)
	checkIdle()
	press(a, tcell.KeyEsc, tcell.KeyCtrlO)
	checkIdle()
	press(a, tcell.KeyEsc)
	original := a.current()
	press(a, tcell.KeyCtrlN)
	checkIdle()
	if a.current() == original || a.current().Text() != "" {
		t.Fatal("expected a new empty draft")
	}
	a.addOpened(newDocument(filepath.Join(t.TempDir(), "notes.txt"), "notes"))
	a.lang.diskChanged("go.mod")
	checkIdle()
	a.execute(cmdRestart)
	a.syncLanguage()
	if a.lang.firstSync || len(a.lang.sent.Files) != 0 {
		t.Fatal("explicit restart without Go files must send an empty workspace")
	}
}

func TestLanguageFirstSnapshot(t *testing.T) {
	for _, test := range []struct {
		name    string
		trigger func(*testing.T, *app)
	}{
		{"paste", func(t *testing.T, a *app) { a.insertPaste("package main\n") }},
		{"empty Go file", func(t *testing.T, a *app) {
			if err := a.open(writeFixture(t, t.TempDir(), "empty.go", "")); err != nil {
				t.Fatal(err)
			}
		}},
		{"project", func(t *testing.T, a *app) {
			a.execute(cmdNew)
			if err := a.submitPath(filepath.Join(t.TempDir(), "hello")); err != nil {
				t.Fatal(err)
			}
		}},
		{"restore", func(t *testing.T, a *app) {
			path := writeFixture(t, t.TempDir(), "main.go", "package main\n")
			a.switching = true
			if err := a.applyStartup(loadStartup(t.Context(), path, false)); err != nil {
				t.Fatal(err)
			}
		}},
		{"completion", func(t *testing.T, a *app) {
			a.execute(cmdCompletion)
			if a.lang.query.Method != lsp.Completion {
				t.Fatal("completion was unavailable")
			}
		}},
		{"problems", func(t *testing.T, a *app) { a.execute(cmdProblems) }},
		{"restart", func(t *testing.T, a *app) { a.execute(cmdRestart) }},
	} {
		t.Run(test.name, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			a.startLanguage(filepath.Join(t.TempDir(), "missing-gopls"))
			a.syncLanguage()
			test.trigger(t, a)
			a.syncLanguage()
			s := a.lang.sent
			if len(s.Files) != 1 || s.Files[0].Path != a.current().languagePath() ||
				s.Files[0].Text != a.current().Text() || s.Query != a.lang.query {
				t.Fatalf("unexpected first snapshot: %+v", s)
			}
		})
	}
}

func TestLanguageLaunchCount(t *testing.T) {
	isolateState(t)
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	for name, script := range map[string]string{
		"go": `echo "$1" >> "$0.starts"`,
		"gopls": `read -r header || exit 1
echo start >> "$0.starts"
while read -r line; do :; done`,
	} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script+"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	a := setup(t, 80, 25)
	server := filepath.Join(bin, "gopls")
	a.startLanguage(server)
	a.syncLanguage()
	a.lang.cancel()
	<-a.lang.done
	for _, name := range []string{"go", "gopls"} {
		if _, err := os.Stat(filepath.Join(bin, name+".starts")); !os.IsNotExist(err) {
			t.Fatalf("%s started before first edit: %v", name, err)
		}
	}

	// Hold the server in initialization. Edits must still reach the inbox.
	a.startLanguage(server)
	press(a, "p")
	a.syncLanguage()
	timeout := time.After(10 * time.Second)
	for {
		if data, _ := os.ReadFile(server + ".starts"); len(data) != 0 {
			break
		}
		select {
		case e := <-a.lang.events:
			t.Fatal(e)
		case <-timeout:
			t.Fatal("gopls did not receive initialize")
		case <-time.After(10 * time.Millisecond):
		}
	}
	press(a, tcell.KeyCtrlZ)
	a.syncLanguage()
	if s := a.lang.sent; len(s.Files) != 1 || s.Files[0].Text != "" {
		t.Fatal("undo did not synchronize the empty draft")
	}
	press(a, "package one", tcell.KeyCtrlN, "package two")
	a.syncLanguage()
	a.syncLanguage()
	if files := a.lang.sent.Files; len(files) != 2 || files[0].Text != "package one" ||
		files[1].Text != "package two" || files[0].Path == files[1].Path {
		t.Fatalf("lost unsaved drafts: %+v", files)
	}
	a.lang.cancel()
	<-a.lang.done
	for name, want := range map[string]string{"go": "env\n", "gopls": "start\n"} {
		if got, err := os.ReadFile(filepath.Join(bin, name+".starts")); err != nil || string(got) != want {
			t.Fatalf("%s starts: %q, %v", name, got, err)
		}
	}
}

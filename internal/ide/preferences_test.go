package ide

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func BenchmarkOptionChanges(b *testing.B) {
	isolateState(b)
	a := setup(b, 80, 25)
	a.beginStartup(b.Context(), "", false)
	if err := a.applyStartup(<-a.startup); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	for b.Loop() {
		a.execute(cmdNumbers)
		a.execute(cmdAutoIdentifiers)
		a.execute(cmdColors)
	}
}

func TestPreferences(t *testing.T) {
	path := filepath.Join(filepath.Dir(isolateState(t)), "preferences.json")
	first, second := commandsFixture(t), commandsFixture(t)
	a := launch(t, first, false, 80, 25)
	dismissQuickOpen(t, a)
	if !a.lineNumbers || !a.highlight || !a.autoIdentifiers || a.tabWidth != project.DefaultTabWidth {
		t.Fatal("wrong fresh defaults")
	}
	press(a, tcell.KeyCtrlP, "ot8", tcell.KeyEsc)
	a.flushPreferences()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("cancel wrote options", err)
	}
	press(a, tcell.KeyCtrlP, "ol", tcell.KeyCtrlP, "os", tcell.KeyCtrlP, "oa", tcell.KeyCtrlP, "ot8", tcell.KeyEnter)
	check := func(a *app) {
		t.Helper()
		if a.lineNumbers || a.highlight || a.autoIdentifiers || a.tabWidth != project.WideTabWidth {
			t.Fatal(screenText(a))
		}
	}
	check(a)
	openPath(t, a, "go.mod")
	check(a)
	exitSession(t, a)
	before, err := os.ReadFile(path)
	if err != nil || strings.Contains(string(before), first) {
		t.Fatal(err, string(before))
	}
	b := launch(t, second, true, 40, 14)
	dismissQuickOpen(t, b)
	check(b)
	press(b, tcell.KeyCtrlP, "otr", tcell.KeyEsc)
	exitSession(t, b)
	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Fatal("cancel changed stored options", err, string(after))
	}
	c := launch(t, first, false, 132, 43)
	check(c)
	press(c, tcell.KeyCtrlP, "otr", tcell.KeyEnter)
	exitSession(t, c)
	d := launch(t, "", false, 80, 25)
	if d.tabWidth != project.DefaultTabWidth || d.highlight || d.lineNumbers || d.autoIdentifiers {
		t.Fatal(screenText(d))
	}
}

func TestPreferenceWriteFailure(t *testing.T) {
	path := filepath.Join(filepath.Dir(isolateState(t)), "preferences.json")
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	a := launch(t, "", false, 80, 25)
	typeText(a, "unsaved")
	a.execute(cmdColors)
	a.flushPreferences()
	if !strings.Contains(a.status, "Could not save") || a.highlight || a.current().Text() != "unsaved" {
		t.Fatal(a.status, screenText(a))
	}
}

func TestPreferenceCoalescing(t *testing.T) {
	isolateState(t)
	if err := (project.Preferences{TabWidth: project.NarrowTabWidth}).Save(t.Context()); err != nil {
		t.Fatal(err)
	}
	a := setup(t, 80, 25)
	a.beginStartup(t.Context(), "", false)
	a.execute(cmdColors)
	if err := a.applyStartup(<-a.startup); err != nil {
		t.Fatal(err)
	}
	if a.highlight || a.tabWidth != project.NarrowTabWidth {
		t.Fatal("startup overwrote an early option or lost stored width")
	}
	first := a.preferences.writing
	for range 1001 {
		a.execute(cmdNumbers)
	}
	if first == nil || a.preferences.writing != first {
		t.Fatal("unbounded writes")
	}
	a.flushPreferences()
	if a.preferences.writing != nil || a.preferences.pending != (project.Preferences{}) {
		t.Fatal("pending work at idle")
	}
	b := launch(t, "", false, 80, 25)
	if b.lineNumbers || b.highlight || b.tabWidth != project.NarrowTabWidth {
		t.Fatal(screenText(b))
	}
}

func TestPreferenceLaunchWarning(t *testing.T) {
	dir := filepath.Dir(isolateState(t))
	writeFixture(t, dir, "preferences.json", "{")
	root := commandsFixture(t)
	for _, path := range []string{root, filepath.Join(root, "go.mod")} {
		a := launch(t, path, false, 80, 25)
		if !strings.Contains(a.status, "Options unavailable") {
			t.Errorf("missing preferences warning: %q", a.status)
		}
	}
}

func TestPreferenceDelayedCompletion(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := identifierApp(t)
		press(a, "hel")
		id := settleIdentifier(t, a)
		p, err := project.LoadPreferences()
		if err != nil {
			t.Fatal(err)
		}
		p.AutoIdentifiers = new(false)
		a.applyPreferences(p)
		a.languageEvent(identifierReply(id, "helper"))
		if a.lang.popup.visible() {
			t.Fatal("delayed response opened completion after disabling suggestions")
		}
	})
}

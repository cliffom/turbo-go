package project

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func preferenceFixture(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)
	path, err := preferencesPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPreferenceRecovery(t *testing.T) {
	path := preferenceFixture(t)
	update := Preferences{TabWidth: WideTabWidth}
	for _, bad := range []string{"{", `{"Version":1,"TabWidth":2}`, `{"Version":1,"TabWidth":3,"LineNumbers":false,"SyntaxColors":true,"AutoIdentifiers":true}`, `{"Version":1,"TabWidth":4,"LineNumbers":null,"SyntaxColors":true,"AutoIdentifiers":true}`} {
		if err := os.WriteFile(path, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPreferences()
		if !errors.Is(err, errInvalidPreferences) || p.TabWidth != DefaultTabWidth || !*p.LineNumbers || !*p.SyntaxColors || !*p.AutoIdentifiers {
			t.Fatal(p, err)
		}
		if err := update.Save(t.Context()); err != nil {
			t.Fatal(err)
		}
		if p, err := LoadPreferences(); err != nil || p.TabWidth != WideTabWidth {
			t.Fatal(p, err)
		}
	}
	const future = `{"Version":2,"TabWidth":"new format"}`
	if err := os.WriteFile(path, []byte(future), 0600); err != nil {
		t.Fatal(err)
	}
	if err := update.Save(t.Context()); err == nil {
		t.Fatal("overwrote newer version")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != future {
		t.Fatal(string(data), err)
	}
}

func TestPreferenceWriters(t *testing.T) {
	path := preferenceFixture(t)
	done := make(chan error, 2)
	for _, update := range []Preferences{{TabWidth: NarrowTabWidth}, {LineNumbers: new(false)}} {
		go func() { done <- update.Save(t.Context()) }()
	}
	for range 2 {
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := (Preferences{TabWidth: WideTabWidth}).Save(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), ".state-interrupted"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPreferences()
	if err != nil || *p.LineNumbers || p.TabWidth != NarrowTabWidth || !*p.SyntaxColors || !*p.AutoIdentifiers {
		t.Fatal(p, err)
	}
}

func BenchmarkLoadPreferences(b *testing.B) {
	for _, name := range []string{"fresh", "saved"} {
		b.Run(name, func(b *testing.B) {
			preferenceFixture(b)
			if name == "saved" {
				if err := defaultPreferences().Save(b.Context()); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				if _, err := LoadPreferences(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

func TestReadOnlyPreferences(t *testing.T) {
	path := preferenceFixture(t)
	if err := defaultPreferences().Save(t.Context()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0400); err != nil {
		t.Fatal(err)
	}
	if err := (Preferences{TabWidth: WideTabWidth}).Save(t.Context()); err == nil {
		t.Fatal("replaced read-only preferences")
	}
	if p, err := LoadPreferences(); err != nil || p.TabWidth != DefaultTabWidth {
		t.Fatal(p, err)
	}
}

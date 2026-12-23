package ide

import (
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
)

func TestSetupRecovery(t *testing.T) {
	const main = "package main\nfunc main(){println(42)}\n"
	for _, tc := range []struct{ name, src, manifest, advice, raw string }{
		{"library", "package lib\n", "go 1.22", "Open Workspace", "no main package found"},
		{"scan", main, "invalid directive", "Scan failed", "unknown directive"},
		{"version", main, "go 1.99.0", "newer Go", "requires go >= 1.99.0"},
		{"unlisted", "package main\nimport _ \"example.invalid/lost\"\nfunc main(){}\n", "go 1.22", "Check the import", "no required module provides package"},
		{"transport", "package main\nimport _ \"example.invalid/lost\"\nfunc main(){}\n", "go 1.22\nrequire example.invalid/lost v1.0.0", "module cache", "dial tcp"},
		{"offline", "package main\nimport _ \"example.invalid/lost\"\nfunc main(){}\n", "go 1.22\nrequire example.invalid/lost v1.0.0", "module cache", "module lookup disabled by GOPROXY=off"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			t.Setenv("GOPROXY", "off")
			t.Setenv("GOTOOLCHAIN", "local")
			t.Setenv("GOFLAGS", "")
			if tc.name == "offline" {
				t.Setenv("GOFLAGS", "-mod=mod")
			}
			t.Setenv("GOMODCACHE", t.TempDir())
			a := setup(t, 40, 14)
			root := t.TempDir()
			writeFixture(t, root, "go.mod", "module example.org/setup\n"+tc.manifest+"\n")
			if tc.name == "transport" {
				proxy := httptest.NewServer(nil)
				proxy.Close()
				t.Setenv("GOPROXY", proxy.URL)
				writeFixture(t, root, "go.sum", "example.invalid/lost v1.0.0 h1:AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\n")
			}
			path := writeFixture(t, root, "main.go", tc.src)
			d := openPath(t, a, path)
			waitDiscovery(t, a)
			if tc.name == "library" && !strings.Contains(screenText(a), "New Project") {
				t.Errorf("unhelpful scan result\n%s", screenText(a))
			}
			press(a, tcell.KeyCtrlR)
			wait(t, a)
			if a.view != viewMessages || !strings.Contains(screenText(a), tc.advice) || a.output != "" {
				t.Fatal(screenText(a), a.items)
			}
			raw := -1
			for i, s := range a.items {
				if strings.Contains(s, tc.raw) {
					raw = i
				}
			}
			if raw < 0 {
				t.Fatal(a.items)
			}
			for range raw - a.selected {
				press(a, tcell.KeyDown)
			}
			for range a.selected - raw {
				press(a, tcell.KeyUp)
			}
			clickHint(t, a, "E Explain")
			if _, body := a.helpTopic(); a.topic == nil || !strings.Contains(body, tc.raw) {
				t.Fatal(body)
			}
			press(a, tcell.KeyEsc)
			clickHint(t, a, "Esc Back")
			if !a.editable() || a.current() != d || d.Text() != tc.src {
				t.Fatal(screenText(a))
			}
			if tc.name == "library" {
				press(a, tcell.KeyCtrlP, "ct")
				waitPicker(t, a)
				if !strings.Contains(screenText(a), tc.advice) {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc)
			}
			if tc.name == "scan" {
				writeFixture(t, root, "go.mod", "module example.org/setup\ngo 1.22\n")
				clickHint(t, a, "Ctrl+R Run")
				wait(t, a)
				if a.output != "42\n" {
					t.Fatal(screenText(a))
				}
			}
		})
	}
}

func TestDebugServerSetup(t *testing.T) {
	if _, err := exec.LookPath("dlv"); err != nil || runtime.GOOS != "darwin" {
		t.Skip("requires Delve")
	}
	for _, tc := range []struct{ name, file, want, raw string }{
		{"missing", "debugserver", "Command Line Tools", "no such file or directory"},
		{"permission", "debugserver", "Check file permissions", "permission denied"},
		{"unknown", "other", "", "no such file or directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			isolateState(t)
			root := t.TempDir()
			path := filepath.Join(root, tc.file)
			if tc.name == "permission" {
				writeFixture(t, root, tc.file, "")
			}
			t.Setenv("DELVE_DEBUGSERVER_PATH", path)
			a := setup(t, 40, 14)
			writeFixture(t, root, "go.mod", "module example.org/demo\ngo 1.22\n")
			d := openPath(t, a, writeFixture(t, root, "main.go", "package main\nfunc main(){println(42)}\n"))
			waitDiscovery(t, a)
			press(a, tcell.KeyCtrlP, "rd")
			wait(t, a)
			body := strings.Join(a.items, "\n")
			if a.view != viewMessages || !strings.Contains(body, path+": "+tc.raw) || !strings.Contains(screenText(a), tc.want) || tc.name == "unknown" && strings.Contains(body, "Command Line Tools") {
				t.Fatal(screenText(a), body)
			}
			press(a, tcell.KeyEsc)
			d.Insert("// draft\n")
			press(a, tcell.KeyCtrlB)
			wait(t, a)
			if d.dirty() || a.status != "Build successful" {
				t.Fatal(screenText(a))
			}
			clickHint(t, a, "Ctrl+R Run")
			wait(t, a)
			if a.output != "42\n" {
				t.Fatal(screenText(a))
			}
		})
	}
}

// Keep file access errors distinct from a developer permission decision.
func TestDebugLaunchAdvice(t *testing.T) {
	isolateState(t)
	for _, tc := range []struct{ reason, want string }{
		{"debugserver or lldb-server not found", "Command Line Tools"},
		{"Developer Tools access denied", "Developer Tools access"},
		{"not allowed to attach to process", "Developer Tools access"},
		{"permission denied", ""},
		{"fork/exec /tmp/otherdebugserver: no such file or directory", ""},
	} {
		raw := "debugger launch: " + tc.reason
		got := setupMessage(debug.LaunchError(raw), "")
		if !strings.HasSuffix(got, "Ctrl+R Run without debugging\n"+raw) || !strings.Contains(got, tc.want) || tc.want == "" && !strings.HasPrefix(got, "Ctrl+R") {
			t.Error(got)
		}
	}
}

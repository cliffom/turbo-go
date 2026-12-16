package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
)

type environment struct {
	previous, revision, mac, terminal, tmux, layout, fn, option string
	injected                                                    bool
}

func output(name string, args ...string) string {
	b, err := exec.Command(name, args...).Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(b))
}

func (e *environment) detect() {
	e.revision = output("git", "rev-parse", "HEAD")
	e.mac = output("sw_vers", "-productVersion") + " (" + output("sw_vers", "-buildVersion") + ")"
	if os.Getenv("TMUX") != "" {
		e.tmux = output("tmux", "display-message", "-p", "#{version}")
	}
	if e.terminal == "" {
		e.terminal = strings.TrimSpace(os.Getenv("TERM_PROGRAM") + " " + os.Getenv("TERM_PROGRAM_VERSION"))
		if e.terminal == "" && os.Getenv("KITTY_WINDOW_ID") != "" {
			e.terminal = "Kitty (version unknown)"
		}
		if e.terminal == "" || e.tmux != "" {
			e.terminal = "unknown (fill in outer terminal and version)"
		}
	}
}

func cell(s string) string {
	return strings.NewReplacer("\\", "\\\\", "|", "\\|", "\n", " ", "\r", " ", "<", "&lt;", ">", "&gt;").Replace(s)
}

func report(info environment, tests []probe, results []result) string {
	var b strings.Builder
	source := "Physical (operator supplied)"
	if info.injected {
		source = "Injected"
	}
	location := "in the direct terminal"
	if info.tmux != "" {
		location = "inside tmux " + info.tmux + " (compare a direct run before attributing differences)"
	}
	fmt.Fprintf(&b, "# Turbo Go keyboard baseline\n\n- Checkout %s\n- macOS %s\n- Terminal %s\n- Layout %s · Fn %s · Option %s\n- Input %s · bytes observed %s\n- Reviewed %d/%d selected chords\n\n", cell(info.revision), cell(info.mac), cell(info.terminal), cell(info.layout), cell(info.fn), cell(info.option), source, cell(location), len(results), len(tests))
	if info.previous != "" {
		fmt.Fprintf(&b, "Continued from %s starting at %s. This report covers only the new prompts.\n\n", cell(info.previous), tests[0].chord)
	}
	b.WriteString("Bytes and events share one input stream. No input means no bytes observed during the window. Verify actions and fallbacks separately in the unpacked IDE.\n\n")
	b.WriteString("Match means the expected event. Alias means a known alternative encoding. Focus notifications are excluded.\n\n")
	b.WriteString("Modifier bits: 1 Shift, 2 Ctrl, 4 Alt, 8 Meta, 16 Hyper. Fn may be invisible to the terminal.\n\n")
	b.WriteString("| Chord | Expected action | Hex | tcell | Comparison | Observation | Same event as | IDE action | Fallback |\n|---|---|---|---|---|---|---|---|---|\n")
	first := map[string]string{}
	for i, p := range tests {
		r := result{status: "Untested"}
		if i < len(results) {
			r = results[i]
		}
		same := ""
		if r.event != "" {
			same = first[r.event]
			if same == p.chord {
				same = ""
			}
			if same == "" {
				first[r.event] = p.chord
			}
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s | %s | %s | | |\n", p.chord, p.action, r.hex, cell(r.event), r.status, r.note, same)
	}
	return b.String()
}

func save(info environment, tests []probe, results []result) error {
	if err := os.MkdirAll("bin", 0755); err != nil {
		return err
	}
	f, err := os.CreateTemp("bin", "keyboard-*.md")
	if err != nil {
		return err
	}
	_, err = f.WriteString(report(info, tests, results))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	fmt.Println("Report:", f.Name())
	if len(results) < len(tests) {
		fmt.Println("Continue with bin/keydiag -resume", f.Name())
	}
	return nil
}

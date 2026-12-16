package main

import (
	"fmt"
	"os"
	"strings"
)

// Resume the pending prompts in a new report. Never reattribute earlier
// observations to a different terminal, revision or input source.
func remaining(path, from string) ([]probe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	header, table, ok := strings.Cut(string(data), "| Chord | Expected action | Hex | tcell | Comparison |")
	var done, total int
	_, counts, _ := strings.Cut(header, "\n- Reviewed ")
	if !ok || !strings.HasPrefix(header, "# Turbo Go keyboard baseline\n") {
		return nil, fmt.Errorf("expected a keydiag report")
	}
	if _, err := fmt.Sscanf(counts, "%d/%d selected chords", &done, &total); err != nil || done < 0 || done > total {
		return nil, fmt.Errorf("invalid review count")
	}
	var names []string
	for line := range strings.SplitSeq(table, "\n") {
		if strings.HasPrefix(line, "| ") {
			name, _, ok := strings.Cut(line[2:], " |")
			if !ok {
				return nil, fmt.Errorf("invalid chord row")
			}
			names = append(names, name)
		}
	}
	if len(names) != total {
		return nil, fmt.Errorf("expected %d chord rows, found %d", total, len(names))
	}
	if from != "" {
		found := false
		for i, name := range names {
			if strings.EqualFold(name, from) && i <= done {
				done = i
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("cannot rewind to %q in this report", from)
		}
	}
	if done == total {
		return nil, fmt.Errorf("report complete, use -from to repeat a section")
	}
	return selectProbes(strings.Join(names[done:], ","))
}

func plan(quick bool, only, resume, from string) ([]probe, error) {
	if quick && only != "" || resume != "" && (quick || only != "") {
		return nil, fmt.Errorf("choose one of -quick, -only or -resume")
	}
	if resume != "" {
		return remaining(resume, from)
	}
	if from != "" {
		return nil, fmt.Errorf("-from requires -resume")
	}
	if quick {
		only = quickAudit
	}
	return selectProbes(only)
}

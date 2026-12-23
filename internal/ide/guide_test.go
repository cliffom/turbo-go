package ide

import (
	"flag"
	"fmt"
	"os"
	"strings"
	"testing"
)

const guidePath = "../../docs/USER_GUIDE.md"

var updateGuide = flag.Bool("update-guide", false, "refresh the User’s Guide menu table")

func guideMenuTable() string {
	var table strings.Builder
	table.WriteString("| Command | Menu keys | Other shortcuts |\n| --- | --- | --- |\n")
	// Use the same command IDs and alternatives as Help, without an active job.
	var a app
	for _, m := range menus {
		for opener, row := range m.entries {
			path := m.name + " → "
			if opener.child != nil {
				path += opener.label + " → "
			}
			keys := row.menuKeys()
			other := ""
			if row.child == nil {
				other = a.shortcutList(row, " or ")
				if other == keys {
					other = ""
				}
			}
			fmt.Fprintf(&table, "| %s%s | %s | %s |\n", path, row.label, keys, other)
		}
	}
	return table.String()
}

func readGuide(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(guidePath)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestGuideMenus(t *testing.T) {
	const start = "<!-- menu-table -->\n\n"
	const end = "\n<!-- /menu-table -->"
	guide := readGuide(t)
	_, appendix, _ := strings.Cut(guide, "<!-- appendix: menus -->")
	section, _, bounded := strings.Cut(appendix, "<!-- /appendix -->")
	before, rest, opened := strings.Cut(guide, start)
	current, after, closed := strings.Cut(rest, end)
	if !opened || !closed || strings.Count(guide, start) != 1 || strings.Count(guide, end) != 1 ||
		!bounded || !strings.Contains(section, start+current+end) || strings.Contains(current, "<!--") {
		t.Fatal("expected one menu table in Appendix B with blank lines inside its markers")
	}
	want := guideMenuTable()
	if current == want {
		return
	}
	if !*updateGuide {
		t.Fatal("stale menu table in docs/USER_GUIDE.md; run make guide-menus and review the diff")
	}
	if err := os.WriteFile(guidePath, []byte(before+start+want+end+after), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestGuideGraphicsExamples(t *testing.T) {
	_, table, ok := strings.Cut(readGuide(t), "| Example | What to try |\n| --- | --- |\n")
	table, _, _ = strings.Cut(table, "\n\n")
	rows := strings.Split(table, "\n")
	if !ok || len(rows) != len(graphicsExamples) {
		t.Fatalf("expected a guide row for each of the %d graphics examples", len(graphicsExamples))
	}
	for i, example := range graphicsExamples {
		name, task, _ := strings.Cut(strings.Trim(rows[i], "| "), " | ")
		if label, _, linked := strings.Cut(name, "]("); linked {
			name = strings.TrimPrefix(label, "[")
		}
		if name != example.name || task == "" {
			t.Errorf("expected %q and a task in graphics row %d, got %q", example.name, i+1, rows[i])
		}
	}
}

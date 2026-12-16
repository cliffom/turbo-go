package ide

import (
	"strings"

	"github.com/cliffom/turbo-go/internal/lsp"
)

// Keep the topics independent of the list so offline help can index them too.
var diagnosticTopics = map[lsp.DiagnosticCode]string{
	"UndeclaredName":     "Undefined name\n\nGo cannot find this name in scope. Check spelling, capitalization and imports. For example, change fmtt.Println to fmt.Println and import \"fmt\".",
	"UnusedImport":       "Unused import\n\nEach file must use its imports. Remove the unused import or use the package in this file, for example fmt.Println(42) for \"fmt\".",
	"IncompatibleAssign": "Type mismatch\n\nThe value has a different type than the destination expects. For example, var n int = \"42\" assigns text to an integer. Use 42 for a number, or parse text with strconv.Atoi and check the error.",
	"MissingReturn":      "Missing return\n\nA function that declares results cannot reach its closing brace. Check every branch. For example, func abs(n int) int { if n < 0 { return -n }; return n } also returns when n is nonnegative.",
}

func diagnosticExplanation(code lsp.DiagnosticCode, message string) string {
	if diagnosticTopics[code] == "" {
		switch {
		case strings.HasPrefix(message, "undefined: "), strings.HasPrefix(message, "undeclared name: "):
			code = "UndeclaredName"
		case strings.HasPrefix(message, "\"") && strings.Contains(message, " imported and not used"):
			code = "UnusedImport"
		case strings.HasPrefix(message, "cannot use ") && strings.Contains(message, " as "):
			code = "IncompatibleAssign"
		case message == "missing return":
			code = "MissingReturn"
		}
	}
	if topic := diagnosticTopics[code]; topic != "" {
		return topic + "\n\n"
	}
	return ""
}

// Snapshot the selected row. A diagnostic refresh while reading must not
// substitute a different message underneath the explanation.
func (a *app) explainDiagnostic() {
	var body string
	switch a.view {
	case "Messages":
		if a.selected < 0 || a.selected >= len(a.items) {
			return
		}
		body = a.items[a.selected]
		if m := diagnostic.FindStringSubmatch(body); m != nil {
			body = diagnosticExplanation("", m[4]) + body
		}
	case "Live Problems":
		rows := a.problems()
		i, _ := a.lang.problemIndex(rows)
		if i < 0 || i >= len(rows) {
			return
		}
		p := rows[i]
		d := p.diagnostic
		body = diagnosticExplanation(d.Code, d.Message) + a.problemLocation(p) + "\n" + d.Message
		if p.doc.path != "" {
			body += "\n" + p.doc.path
		}
	}
	if body != "" {
		a.openContext()
		a.topic.explanation = body
	}
}

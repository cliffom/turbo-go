package ide

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestExplainMessages(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	for _, test := range []struct{ message, title string }{
		{"undefined: fmtt", "Undefined name"},
		{`"fmt" imported and not used`, "Unused import"},
		{`cannot use "42" (untyped string constant) as int value in assignment`, "Type mismatch"},
		{"missing return", "Missing return"},
		{"new compiler warning", ""},
	} {
		raw := strings.Repeat("long/", 20) + "main.go:8:2: " + test.message
		a.messages("# example\n" + raw)
		press(a, tcell.KeyRight)
		offset := a.messageOffset
		press(a, "e")
		title, body := a.helpTopic()
		if title != "Explain" || !strings.HasSuffix(body, raw) || !strings.HasPrefix(body, test.title) || test.title == "" && body != raw {
			t.Fatalf("unexpected topic %q, %q", title, body)
		}
		press(a, tcell.KeyPgDn, tcell.KeyEsc)
		if a.topic != nil || a.view != "Messages" || a.selected != 1 || offset == 0 || a.messageOffset != offset {
			t.Fatal(screenText(a))
		}
	}
}

func TestExplainLiveProblems(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	var rows []lsp.Diagnostic
	if err := json.Unmarshal([]byte(`[{"code":5,"message":"other"},{"code":"MissingReturn","message":"new wording"}]`), &rows); err != nil {
		t.Fatal(err)
	}
	d := a.current()
	d.path = "/example/long/path/main.go"
	d.problems = rows
	press(a, tcell.KeyCtrlK, "p", tcell.KeyDown, "e")
	title, body := a.helpTopic()
	if title != "Explain" || !strings.Contains(body, "Missing return") || !strings.Contains(body, "main.go:1:1\nnew wording") || !strings.Contains(body, d.path) {
		t.Fatal(body, screenText(a))
	}
	d.problems = nil
	if _, after := a.helpTopic(); body != after {
		t.Fatal("diagnostic refresh changed open explanation")
	}
	press(a, tcell.KeyEsc, "e")
	if a.topic != nil || a.view != "Live Problems" {
		t.Fatal(screenText(a))
	}
}

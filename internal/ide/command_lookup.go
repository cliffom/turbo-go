package ide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
)

// Only synonyms live here. The catalog owns names, paths and bindings.
var commandTerms = map[commandID]string{
	cmdArguments:       "args argv flags parameters command line",
	cmdBreak:           "break point debug pause",
	cmdAutoIdentifiers: "autocomplete suggestions gopls typing",
	cmdNumbers:         "gutter margin numbering",
	cmdFindFiles:       "grep project search",
	cmdWindowSelector:  "switch windows open files",
	cmdQuick:           "fuzzy file finder",
	cmdCompletion:      "autocomplete suggestions",
	cmdReferences:      "usages uses",
	cmdDefinition:      "jump declaration",
	cmdAbout:           "version tools credits",
	cmdHover:           "documentation docs signature",
	cmdOrganizeImports: "cleanup unused imports",
	cmdProblems:        "diagnostics errors warnings",
	cmdScreen:          "output console stdin stdout",
	cmdRunTerminal:     "full screen tty game",
	cmdDebugTerminal:   "full screen tty game delve",
	cmdSendCtrlP:       "terminal literal control",
	cmdStop:            "cancel terminate",
	cmdExit:            "quit",
}

type commandLookup struct {
	query         textField
	index, scroll int
}

func lookupKey(k *tcell.EventKey) bool {
	return k.Key() == tcell.KeyRune && k.Rune() == '/' && k.Modifiers()&^tcell.ModShift == 0
}

type commandMatch struct {
	id               commandID
	path, keys, name string
}

// Allow "ctrl k t" as well as "Ctrl+K, T". Keep punctuation that is
// itself a stroke, including the comma in "Ctrl+Q, ,".
func compactKeys(s string) string {
	s = strings.Join(strings.Fields(strings.ToLower(s)), "")
	s = strings.ReplaceAll(s, "+", "")
	if before, ok := strings.CutSuffix(s, ",,"); ok {
		return before + ","
	}
	return strings.ReplaceAll(s, ",", "")
}

func (a *app) commandMatches(query string, palette bool) []commandMatch {
	query = strings.ToLower(strings.TrimSpace(query))
	words := strings.Fields(query)
	strokes := compactKeys(query)
	var exact, prefixes, results, fuzzy []commandMatch
	for _, m := range menus {
		for opener, c := range m.entries {
			if c.child != nil || palette && c.id == cmdPalette {
				continue
			}
			path := m.name
			if opener.child != nil {
				path += " → " + opener.label
			}
			label := a.label(c)
			path += " → " + label
			name := strings.TrimSuffix(strings.TrimSuffix(label, "…"), " ✓")
			keys := a.commandKeys(c, " / ", true)
			route := c.menuKeys()
			full := strings.EqualFold(c.label, query) || compactKeys(route) == strokes
			for key := range strings.SplitSeq(keys, " / ") {
				full = full || compactKeys(key) == strokes
			}
			if keys != route {
				keys += "\n" + route
			}
			text := strings.ToLower(path + " " + c.label + " " + commandTerms[c.id])
			match := true
			for _, word := range words {
				if !strings.Contains(text, word) {
					match = false
					break
				}
			}
			result := commandMatch{id: c.id, path: path, keys: keys, name: name}
			switch {
			case full || palette && strings.EqualFold(name, query):
				exact = append(exact, result)
			case palette && strings.HasPrefix(strings.ToLower(name), query):
				prefixes = append(prefixes, result)
			case match || strokes != "" && strings.Contains(compactKeys(keys), strokes):
				results = append(results, result)
			case palette && (matchesLetters(name, query) || name != c.label && matchesLetters(c.label, query)):
				fuzzy = append(fuzzy, result)
			}
		}
	}
	return slices.Concat(exact, prefixes, results, fuzzy)
}

// Standalone Keyboard Help temporarily replaces a view. Report availability
// where the reader will return, without changing the active input owner.
func (a *app) helpView() string {
	if a.view == viewHelp {
		return a.priorView
	}
	return a.view
}

func (a *app) lookupForm(w, height int) form {
	l := a.topic.lookup
	results := a.commandMatches(string(l.query.input), false)
	l.index = max(0, min(l.index, len(results)-1))
	f := form{
		formState: &a.topic.formState, width: overlayWidth(w),
		title:   "Command Search",
		fields:  []formField{{label: "Search", short: "Search", value: &l.query}},
		buttons: []formButton{{markedLabel("&Back"), a.backFromHelp}},
		changed: func() { l.index, l.scroll = 0, 0 },
	}
	text := "No matching commands.\nTry a name, menu or shortcut.\nCtrl+U clears the search."
	if len(results) > 0 {
		m := results[l.index]
		f.title = fmt.Sprintf("Command %d of %d", l.index+1, len(results))
		state := "Available"
		if reason := a.disabledIn(m.id, a.helpView()); reason != "" {
			state = "Unavailable • " + reason
		}
		text = m.path + "\n" + m.keys + "\n" + state + "\n\n" + a.commandEffect(m.id)
	}
	rows := wrapDoc(text, formContent(f.width))
	// Keep the field and Back button still as the description changes.
	page := max(1, min(formBodyRows(height)-1, 10))
	last := max(0, len(rows)-page)
	l.scroll = min(l.scroll, last)
	f.lines = make([]string, page)
	copy(f.lines, rows[l.scroll:])
	if last > 0 {
		f.title += " • PgUp/Dn"
	}
	f.shortcut = func(key tcell.Key) bool {
		switch key {
		case tcell.KeyUp, tcell.KeyDown:
			l.index = listIndex(key, l.index, 1, len(results))
			l.scroll = 0
		case tcell.KeyPgUp, tcell.KeyPgDn:
			l.scroll = listIndex(key, l.scroll, page, last+1)
		default:
			return false
		}
		return true
	}
	return f
}

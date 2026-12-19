package lsp

import (
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// LSP TextDocumentSyncKind can be advertised directly or in the options.
type syncKind int

const (
	syncNone syncKind = iota
	syncFull
	syncIncremental
)

func serverSync(result json.RawMessage) syncKind {
	var init struct {
		Capabilities struct{ TextDocumentSync json.RawMessage }
	}
	if json.Unmarshal(result, &init) != nil {
		return syncFull
	}
	raw := init.Capabilities.TextDocumentSync
	var mode *syncKind
	if json.Unmarshal(raw, &mode) == nil && mode != nil {
		return *mode
	}
	var options struct{ Change *syncKind }
	if json.Unmarshal(raw, &options) == nil && options.Change != nil {
		return *options.Change
	}
	return syncFull
}

// A single replacement between common ends handles pastes, undo and
// disjoint edits. Keep small updates and ambiguous positions as full text.
func (kind syncKind) change(before, after string) object {
	const minSavings = 1024 // Amortize range metadata and offset conversion.
	full := object{"text": after}
	if kind != syncIncremental || min(len(before), len(after)) < minSavings ||
		strings.Contains(before, "\r") || strings.Contains(after, "\r") ||
		!utf8.ValidString(before) || !utf8.ValidString(after) {
		return full
	}
	left, right := commonEnds(before, after)
	if left+right < minSavings {
		return full
	}
	start := changePosition(before[:left])
	end := start
	if left+right != len(before) {
		end = changePosition(before[:len(before)-right])
	}
	return object{"range": object{"start": start, "end": end}, "text": after[left : len(after)-right]}
}

func changePosition(prefix string) object {
	line := prefix[strings.LastIndexByte(prefix, '\n')+1:]
	p := At(strings.Count(prefix, "\n"), utf8.RuneCountInString(line), line)
	return object{"line": p.Line, "character": p.Character}
}

func commonEnds(a, b string) (left, right int) {
	// Compare unchanged blocks before examining individual bytes. A common
	// prefix or suffix can end partway through two different UTF-8 runes.
	const block = 1024
	n := min(len(a), len(b))
	for left+block <= n && a[left:left+block] == b[left:left+block] {
		left += block
	}
	for left < n && a[left] == b[left] {
		left++
	}
	for left < len(a) && !utf8.RuneStart(a[left]) {
		left--
	}
	n -= left
	for right+block <= n && a[len(a)-right-block:len(a)-right] == b[len(b)-right-block:len(b)-right] {
		right += block
	}
	for right < n && a[len(a)-1-right] == b[len(b)-1-right] {
		right++
	}
	for right > 0 && !utf8.RuneStart(a[len(a)-right]) {
		right--
	}
	return left, right
}

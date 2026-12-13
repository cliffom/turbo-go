package project

import "strings"

// LineEnding describes the separators used on disk. Editors always see LF.
type LineEnding int

// LF and CRLF are writable formats. Mixed requires a conversion choice.
const (
	LF LineEnding = iota
	CRLF
	Mixed
)

// Revision identifies the exact bytes read, including the placement of mixed
// endings. Uniform files only need the normalized text and a separator.
type Revision struct {
	Text    string
	Endings LineEnding
	mixed   string
}

func revision(raw string) Revision {
	text := strings.ReplaceAll(raw, "\r\n", "\n")
	switch n := len(raw) - len(text); {
	case n == 0:
		return Revision{Text: text}
	case n == strings.Count(text, "\n"):
		return Revision{Text: text, Endings: CRLF}
	default:
		return Revision{Text: text, Endings: Mixed, mixed: raw}
	}
}

func (r Revision) diskText() string {
	switch r.Endings {
	case Mixed:
		return r.mixed
	case CRLF:
		return strings.ReplaceAll(r.Text, "\n", "\r\n")
	default:
		return r.Text
	}
}

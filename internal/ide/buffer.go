package ide

import (
	"cmp"

	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// A document binds an editor buffer to its last saved version and viewport.
type document struct {
	*editor.Buffer
	snapshot    lsp.File
	problems    []lsp.Diagnostic
	path        string
	saved       project.Revision
	logical     string // Go filename before resolving links.
	openedFrom  string // May be a directory containing a nested module.
	top, left   int
	colorSource string
	colors      map[int]span
}

func newDocument(path, src string) *document {
	return loadedDocument(path, project.Revision{Text: src})
}

func loadedDocument(path string, saved project.Revision) *document {
	return &document{Buffer: editor.New(saved.Text), path: path, saved: saved}
}

// sourcePath keeps the package spelling separate from the save destination.
func (b *document) sourcePath() string { return cmp.Or(b.logical, b.path) }

func (b *document) dirty() bool { return b.Text() != b.saved.Text }

func (b *document) save(endings project.LineEnding) error {
	src := b.Text()
	if err := project.Save(b.path, src, b.saved, endings); err != nil {
		return err
	}
	if b.dirty() {
		b.saved = project.Revision{Text: src, Endings: endings}
	}
	return nil
}

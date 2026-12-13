package ide

import (
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// A document binds an editor buffer to its last saved version and viewport.
type document struct {
	*editor.Buffer
	snapshot    lsp.File
	problems    []lsp.Diagnostic
	path, saved string
	openedFrom  string // May be a directory containing a nested module.
	top, left   int
	colorSource string
	colors      map[int]span
}

func newDocument(path, src string) *document {
	return &document{Buffer: editor.New(src), path: path, saved: src}
}

func (b *document) dirty() bool { return b.Text() != b.saved }

func (b *document) save() error {
	src := b.Text()
	if err := project.Save(b.path, src, b.saved); err != nil {
		return err
	}
	b.saved = src
	return nil
}

package ide

import (
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/project"
)

// A document binds an editor buffer to its last saved version and viewport.
type document struct {
	*editor.Buffer
	path, saved string
	openedFrom  string // May be a directory containing a nested module.
	top, left   int
	colorSource string
	colors      map[int]span
}

func newDocument(path, src string) *document {
	return &document{Buffer: editor.New(src), path: path, saved: src}
}

func openFile(path string) (*document, error) {
	path, err := project.SourcePath(path)
	if err != nil {
		return nil, err
	}
	src, err := project.ReadSource(path)
	if err != nil {
		return nil, err
	}
	return newDocument(path, src), nil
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

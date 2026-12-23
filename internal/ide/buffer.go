package ide

import (
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// A document binds an editor buffer to its last saved version and viewport.
type document struct {
	*editor.Buffer
	snapshot            lsp.File
	problems            []lsp.Diagnostic
	lastProblem         lsp.Diagnostic // Last jump from Problems, if still reported.
	path                string
	draftDir, draftName string // Suggested folder and display identity until first save.
	saved               project.Revision
	acknowledged        project.DiskChange
	openedFrom          string // May be a directory containing a nested module.
	top, left, digits   int
	syntax              syntaxCache
	dismissed           identifierDismissal
}

func newDocument(path, src string) *document {
	return loadedDocument(path, project.Revision{Text: src})
}

func loadedDocument(path string, saved project.Revision) *document {
	return &document{Buffer: editor.New(saved.Text), path: path, saved: saved}
}

func (b *document) dirty() bool { return b.Text() != b.saved.Text }

func (b *document) save(endings project.LineEnding) error {
	src := b.Text()
	if err := project.Save(b.path, src, b.saved, endings); err != nil {
		return err
	}
	b.acknowledged = project.DiskChange{}
	if b.dirty() {
		b.saved = project.Revision{Text: src, Endings: endings}
	}
	return nil
}

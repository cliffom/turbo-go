package ide

import (
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/benchdata"
	"github.com/cliffom/turbo-go/internal/lsp"
)

func BenchmarkPair(b *testing.B) {
	for _, key := range []rune{'x', '('} {
		b.Run(string(key), func(b *testing.B) {
			isolateState(b)
			a := setup(b, 80, 25)
			d := a.current()
			*d = *newDocument("", benchdata.ShortLines(50000)+"\nf")
			d.Move(d.Len()-1, 1)
			k := tcell.NewEventKey(tcell.KeyRune, key, 0)
			b.ReportAllocs()
			for b.Loop() {
				a.editorKey(k)
				d.Undo()
			}
		})
	}
	for _, key := range []tcell.Key{tcell.KeyEnter, tcell.KeyEscape} {
		b.Run(tcell.KeyNames[key], func(b *testing.B) {
			isolateState(b)
			a := setup(b, 80, 25)
			d := a.current()
			d.Insert("fmt.Fpr")
			a.lang.snapshotFile(d)
			edit := lsp.Edit{
				Range:   lsp.Range{Start: lsp.Position{Character: 4}, End: lsp.Position{Character: 7}},
				NewText: "Fprintln",
			}
			p := popup{items: []lsp.Suggestion{{Kind: lsp.CompletionFunction, Label: "Fprintln", TextEdit: &edit}}}
			k := tcell.NewEventKey(key, 0, 0)
			b.ReportAllocs()
			for b.Loop() {
				a.lang.version = d.snapshot.Version
				a.lang.popup = p
				a.languageKey(k)
				if key == tcell.KeyEnter {
					d.Undo()
				}
			}
		})
	}
}

// BenchmarkPairAfterEdit measures the first delimiter after a multiline
// edit near EOF. Exclude the paste and history restoration from the timing.
func BenchmarkPairAfterEdit(b *testing.B) {
	isolateState(b)
	a := setup(b, 80, 25)
	d := a.current()
	*d = *newDocument("", benchdata.ShortLines(50000))
	d.Move(d.Len()-1, 0)
	d.Move(d.Row(), d.Length())
	k := tcell.NewEventKey(tcell.KeyRune, '(', 0)
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		d.Insert("\nf")
		b.StartTimer()
		a.editorKey(k)
		b.StopTimer()
		if d.Line(d.Row()) != "f()" {
			b.Fatal(d.Line(d.Row()))
		}
		d.Undo()
		d.Undo()
		b.StartTimer()
	}
}

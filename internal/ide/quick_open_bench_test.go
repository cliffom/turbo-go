package ide

import (
	"fmt"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

func BenchmarkQuickOpen(b *testing.B) {
	files := make([]project.Item, 10000)
	for i := range files {
		files[i].Path = fmt.Sprintf("cmd/service%05d/rotation.go", i)
	}
	for _, mode := range []string{"TypeClear", "Scroll", "EmptyScroll"} {
		b.Run(mode, func(b *testing.B) {
			isolateState(b)
			a := setup(b, 80, 25)
			a.prompt = promptQuick
			a.picker = &picker{files: files}
			filter := func(query string) {
				a.input = []rune(query)
				a.caret = len(a.input)
				a.matchFiles()
				a.applyListing(<-a.results)
				a.draw()
			}
			const query = "main.go"
			filter("")
			if mode == "Scroll" {
				filter(query)
			}
			b.ReportAllocs()
			for b.Loop() {
				if mode == "TypeClear" {
					for i := range query {
						filter(query[:i+1])
					}
					filter("")
				} else {
					a.pickerForm().list.move(tcell.KeyPgDn)
					if a.picker.index == len(a.picker.rows)-1 {
						a.picker.index = 0
					}
					a.draw()
				}
			}
		})
	}
}

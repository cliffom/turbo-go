package ide

import (
	"fmt"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/benchdata"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
	"github.com/cliffom/turbo-go/internal/project"
)

// Moving across a diagnostic alternates between two target label widths.
func BenchmarkTargetFooter(b *testing.B) {
	isolateState(b)
	a := setupWithProgram(b, 80, 25)
	a.workspaceName = "turbo-graphics"
	targets := make([]project.Target, 1000)
	for i := range targets {
		targets[i] = project.Target{Root: "/repo", Dir: fmt.Sprintf("/repo/services/%04d/telemetry-collection-command", i)}
	}
	a.setTarget(targets[0])
	a.targetList = targets
	d := a.current()
	d.problems = []lsp.Diagnostic{{Message: "check"}}
	b.ReportAllocs()
	for b.Loop() {
		d.Move(1-d.Row(), 0)
		a.draw()
	}
}

func BenchmarkScreen(b *testing.B) {
	for _, src := range benchdata.Sources() {
		for _, size := range [][2]int{{80, 25}, {132, 43}} {
			w, h := size[0], size[1]
			name := fmt.Sprintf("%s/%dx%d/", src.Name, w, h)
			screen := func(b *testing.B, highlight bool) *app {
				isolateState(b)
				a := setup(b, w, h)
				*a.current() = *newDocument("", src.Text)
				a.highlight = highlight
				// Exercise snapshot coalescing without starting a language server.
				a.lang.inbox = make(chan lsp.State, 1)
				a.syncLanguage()
				b.ReportAllocs()
				return a
			}
			b.Run(name+"EditHighlight", func(b *testing.B) {
				benchmarkScreenEdit(b, screen(b, true))
			})
			b.Run(name+"EditPlain", func(b *testing.B) {
				benchmarkScreenEdit(b, screen(b, false))
			})
			b.Run(name+"Cached", func(b *testing.B) {
				a := screen(b, true)
				drawAtEnd(a)
				for b.Loop() {
					a.draw()
				}
			})
			b.Run(name+"Scroll", func(b *testing.B) {
				a := screen(b, true)
				d := a.current()
				drawAtEnd(a)
				end := d.Anchor()
				// Cross a viewport boundary on every draw, even on one line.
				next := editor.Position{Row: end.Row - h}
				if d.Len() == 1 {
					next = editor.Position{Col: end.Col - w}
				}
				for b.Loop() {
					d.Move(next.Row, next.Col)
					a.draw()
					next, end = end, next
				}
			})
		}
	}
}

// Drain a completed parse as the event loop would, without making typing
// wait for the worker. Cached draws always start with fully colored text.
func drainSyntax(a *app) {
	select {
	case names := <-a.parsing.done:
		a.finishParse(names)
	default:
	}
}

func drawAtEnd(a *app) {
	d := a.current()
	d.Move(d.Len()-1, 0)
	d.Move(d.Row(), d.Length())
	a.draw()
	if a.parsing.done != nil {
		a.finishParse(<-a.parsing.done)
		a.draw()
	}
}

func benchmarkScreenEdit(b *testing.B, a *app) {
	next := tcell.NewEventKey(tcell.KeyRune, ' ', 0)
	back := tcell.NewEventKey(tcell.KeyBackspace2, 0, 0)
	a.draw()
	version := a.current().snapshot.Version
	for b.Loop() {
		drainSyntax(a)
		a.key(next)
		a.syncLanguage()
		a.draw()
		next, back = back, next
	}
	if a.current().snapshot.Version != version+b.N {
		b.Fatal("expected a fresh language snapshot per edit")
	}
}

// Exercise both ends of the byte-offset table, including a continuation
// line where a change can force a complete scan.
func BenchmarkScreenPosition(b *testing.B) {
	src := benchdata.ShortLines(50000)
	for _, row := range []int{0, 25000, 49997, 49999} {
		b.Run(fmt.Sprintf("row%d", row), func(b *testing.B) {
			isolateState(b)
			a := setup(b, 80, 25)
			*a.current() = *newDocument("", src)
			a.current().Move(row, 0)
			a.highlight = true
			a.lang.inbox = make(chan lsp.State, 1)
			a.syncLanguage()
			b.ReportAllocs()
			benchmarkScreenEdit(b, a)
		})
	}
}

func BenchmarkHiddenSuffix(b *testing.B) {
	isolateState(b)
	a := setup(b, 80, 25)
	a.highlight = false
	*a.current() = *newDocument("", strings.Repeat("\t", 128<<10))
	a.draw()
	b.ReportAllocs()
	for b.Loop() {
		a.draw()
	}
}

func genericFunctions() string {
	return "package p\n" + strings.Repeat("func Apply[T any](x map[int][]T) T { return pick[T](x[0]) }\n", 10000)
}

// Force a full rescan on each iteration without starting the parser.
func BenchmarkSyntaxScan(b *testing.B) {
	scan := func(b *testing.B, src string) {
		lines := strings.Count(src, "\n") + 1
		var cache syntaxCache
		b.ReportAllocs()
		for b.Loop() {
			cache.scan(src, lines)
		}
	}
	b.Run("Lines", func(b *testing.B) { scan(b, benchdata.ShortLines(50000)) })
	b.Run("Brackets", func(b *testing.B) { scan(b, genericFunctions()) })
}

// Measure the full scanner and AST cost independently of the event loop.
func BenchmarkSyntax(b *testing.B) {
	src := genericFunctions()
	lines := strings.Count(src, "\n") + 1
	b.ReportAllocs()
	for b.Loop() {
		var cache syntaxCache
		cache.scan(src, lines)
		highlightNames(b.Context(), src, cache.spans)
	}
}

package editor

import (
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/benchdata"
)

func BenchmarkBuffer(b *testing.B) {
	for _, src := range benchdata.Sources() {
		b.Run(src.Name+"/Start", func(b *testing.B) {
			benchmarkEdit(b, New(src.Text))
		})
		b.Run(src.Name+"/End", func(b *testing.B) {
			buf := New(src.Text)
			buf.Move(buf.Len()-1, 0)
			buf.Move(buf.Row(), buf.Length())
			benchmarkEdit(b, buf)
		})
		b.Run(src.Name+"/Paste", func(b *testing.B) {
			buf := New(src.Text)
			// Replace the same range with different text so every paste is an edit.
			next := strings.Repeat("//\tA café 界\n", 2048)
			previous := strings.ReplaceAll(next, "A", "B")
			buf.Insert(previous)
			b.ReportAllocs()
			for b.Loop() {
				buf.SelectFrom(Position{})
				buf.Insert(next)
				next, previous = previous, next
			}
		})
		b.Run(src.Name+"/UndoRedo", func(b *testing.B) {
			buf := New(src.Text)
			buf.Insert(" ")
			b.ReportAllocs()
			for b.Loop() {
				buf.Undo()
				buf.Redo()
			}
		})
	}
}

func benchmarkEdit(b *testing.B, buf *Buffer) {
	insert := true
	b.ReportAllocs()
	for b.Loop() {
		if insert {
			buf.Insert(" ")
		} else {
			buf.Erase(true)
		}
		insert = !insert
	}
}

func TestRetainedHeap(t *testing.T) {
	if os.Getenv("TGO_MEASURE_HISTORY") != "1" {
		t.Skip("opt in to measuring the heap with 200 live edits")
	}
	liveBytes := func() int64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return int64(stats.HeapAlloc)
	}
	buf := New(benchdata.ShortLines(50000))
	before := liveBytes()
	for range 200 {
		buf.Insert(" ")
	}
	after := liveBytes()
	runtime.KeepAlive(buf)
	t.Logf("live bytes before=%d after=%d delta=%d (%.2f MiB)", before, after, after-before, float64(after-before)/(1<<20))
}

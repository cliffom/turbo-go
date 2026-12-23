package editor

import (
	"os"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/cliffom/turbo-go/internal/benchdata"
)

func BenchmarkBuffer(b *testing.B) {
	for _, src := range benchdata.Sources() {
		b.Run(src.Name+"/Start", func(b *testing.B) {
			benchmarkEdit(b, New(src.Text), false)
		})
		b.Run(src.Name+"/End", func(b *testing.B) {
			buf := New(src.Text)
			buf.Move(buf.Len()-1, 0)
			buf.Move(buf.Row(), buf.Length())
			benchmarkEdit(b, buf, false)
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

func benchmarkEdit(b *testing.B, buf *Buffer, snapshot bool) {
	insert := true
	b.ReportAllocs()
	for b.Loop() {
		if insert {
			buf.Insert(" ")
		} else {
			buf.Erase(true)
		}
		if snapshot {
			_ = buf.Text()
		}
		insert = !insert
	}
}

// BenchmarkEditSnapshot isolates the text handed to language and syntax
// workers from the cost of drawing a screen.
func BenchmarkEditSnapshot(b *testing.B) {
	for _, src := range benchdata.Sources() {
		b.Run(src.Name, func(b *testing.B) {
			benchmarkEdit(b, New(src.Text), true)
		})
	}
}

func TestRetainedHeap(t *testing.T) {
	if os.Getenv("TGO_MEASURE_HISTORY") != "1" {
		t.Skip("opt in to measuring history retention")
	}
	liveBytes := func() int64 {
		runtime.GC()
		var stats runtime.MemStats
		runtime.ReadMemStats(&stats)
		return int64(stats.HeapAlloc)
	}
	buf := New(benchdata.ShortLines(50000))
	before := liveBytes()
	report := func(stage string) {
		t.Logf("history %s delta_bytes=%d", stage, liveBytes()-before)
	}
	// Fixed workload across releases, including eviction past 200 edits.
	edits := 0
	for _, target := range []int{200, 250, 300} {
		for edits < target {
			buf.Insert(" ")
			edits++
		}
		report(strconv.Itoa(target))
	}
	for buf.CanUndo() {
		buf.Undo()
	}
	buf.Insert("!")
	report("branch")
	runtime.KeepAlive(buf)
}

// BenchmarkFormat times Format on identical unformatted buffers. Recreate
// them off the clock so Undo doesn't charge the next iteration for Text.
func BenchmarkFormat(b *testing.B) {
	for _, size := range []int{100, 50000} {
		src := "package main\nfunc main(){\nx:=0\n" + strings.Repeat("x++\n", size-5) + "println(x)\n}"
		for _, kind := range []string{"Plain", "Marked"} {
			b.Run(strconv.Itoa(size)+"/"+kind, func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					b.StopTimer()
					buf := New(src)
					if kind == "Marked" {
						for _, row := range []int{2, size / 2, size - 2} {
							buf.Move(row, 0)
							buf.ToggleBreakpoint()
							buf.SetBookmark(BookmarkID(row))
						}
					}
					b.StartTimer()
					if err := buf.Format(); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}

package ide

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gdamore/tcell/v2"
)

func TestDiscardCompletedParse(t *testing.T) {
	for _, change := range []string{"undo", "close", "workspace", "colors"} {
		t.Run(change, func(t *testing.T) {
			isolateState(t)
			a := setup(t, 80, 25)
			src := "package p\nfunc First() {}\n//" + strings.Repeat("x", backgroundParseSize)
			d := newDocument("first.go", src)
			a.add(d)
			a.draw()
			// The worker finished just before a new event won the select.
			old := <-a.parsing.done
			if old == nil {
				t.Fatal("expected a completed parse")
			}
			switch change {
			case "undo":
				d.Insert(" ")
				d.Undo()
			case "close":
				a.closeCurrent()
			case "workspace":
				a.reset()
				a.add(newDocument("first.go", src))
			case "colors":
				a.execute(cmdColors)
				a.execute(cmdColors)
			}
			a.draw()
			a.finishParse(old)
			if d.syntax.names != nil || a.current().syntax.names != nil {
				t.Fatal("obsolete completion applied after", change)
			}
		})
	}
}

func TestParseBurst(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := setup(t, 80, 25)
		d := a.current()
		d.ReplaceText("package p\nfunc First() {}\n//" + strings.Repeat("x", backgroundParseSize))
		d.Move(1, 5)
		starts, canceled := 0, 0
		a.parsing.parse = func(ctx context.Context, src string, names map[int]span) {
			starts++
			if starts == 1 {
				<-ctx.Done()
				canceled++
				return
			}
			highlightNames(ctx, src, names)
		}
		a.draw()
		synctest.Wait()
		if starts != 1 {
			t.Fatal("first visible revision should start immediately")
		}
		for range 20 {
			press(a, "a")
			a.draw()
			drainSyntax(a)
			time.Sleep(parseQuiet / 4)
		}
		a.insertPaste("Last")
		a.draw()
		press(a, tcell.KeyHome)
		a.draw()
		synctest.Wait()
		if starts != 1 || canceled != 1 || a.parsing.wakeup() == nil {
			t.Fatalf("during burst got %d starts, %d cancellations", starts, canceled)
		}
		<-a.parsing.wakeup()
		a.draw()
		a.finishParse(<-a.parsing.done)
		a.draw()
		name := d.syntax.names[strings.Index(d.Text(), "aaaa")]
		if starts != 2 || name.role != callName || name.end != strings.Index(d.Text(), "()") {
			t.Fatalf("final revision got %d starts and span %v", starts, name)
		}
		if a.parsing.wakeup() != nil || a.parsing.done != nil || len(a.parsing.queue) != 0 {
			t.Fatal("idle editor still has pending syntax work")
		}
	})
}

func TestParseTiles(t *testing.T) {
	isolateState(t)
	synctest.Test(t, func(t *testing.T) {
		a := setup(t, 132, 43)
		left := a.current()
		padding := "//" + strings.Repeat("x", backgroundParseSize)
		left.ReplaceText("package p\nfunc Left() {}\n" + padding)
		right := newDocument("right.go", "package p\nfunc Right() {}\n"+padding)
		a.add(right)
		a.execute(cmdTile)
		release := make(chan struct{})
		starts := 0
		a.parsing.parse = func(ctx context.Context, src string, names map[int]span) {
			starts++
			if starts == 1 {
				// Model a ParseFile call that cannot yet observe cancellation.
				select {
				case <-release:
				case <-a.quit:
				}
			}
			highlightNames(ctx, src, names)
		}
		a.draw()
		synctest.Wait()
		if a.parsing.doc != left {
			t.Fatal("expected the first tile to start")
		}
		left.Insert(" ")
		a.draw()
		time.Sleep(2 * parseQuiet)
		a.draw()
		synctest.Wait()
		if starts != 1 {
			t.Fatal("workers overlapped")
		}
		close(release)
		a.finishParse(<-a.parsing.done)
		a.draw()
		if a.parsing.doc != right || left.syntax.names != nil {
			t.Fatal("edited tile overtook its neighbor")
		}
		for range 3 {
			left.Insert(" ")
			a.draw()
		}
		a.finishParse(<-a.parsing.done)
		a.draw()
		if right.syntax.names[strings.Index(right.Text(), "Right")].role != callName {
			t.Fatal("stable tile was starved")
		}
		<-a.parsing.wakeup()
		a.draw()
		a.finishParse(<-a.parsing.done)
		a.draw()
		if starts != 3 || left.syntax.names[strings.Index(left.Text(), "Left")].role != callName {
			t.Fatal("latest left revision was not colored")
		}
	})
}

func TestParseStopAndShutdown(t *testing.T) {
	isolateState(t)
	s := tcell.NewSimulationScreen("UTF-8")
	if err := s.Init(); err != nil {
		t.Fatal(err)
	}
	defer s.Fini()
	s.SetSize(80, 25)
	a := create(s)
	a.current().ReplaceText(strings.Repeat("x", backgroundParseSize))
	exited := make(chan struct{})
	a.parsing.parse = func(ctx context.Context, _ string, _ map[int]span) {
		<-ctx.Done()
		close(exited)
	}
	a.draw()
	j := simulatedJob(t, a)
	a.execute(cmdStop)
	if !j.stopping {
		t.Error("Stop did not reach job")
	}
	a.job = nil
	a.shutdown()
	select {
	case <-exited:
	default:
		t.Fatal("shutdown did not join worker")
	}
}

// BenchmarkSyntaxBurst includes paced input and the final colored draw.
// Keep instrumentation on the UI side so workers see only their source.
func BenchmarkSyntaxBurst(b *testing.B) {
	isolateState(b)
	a := setup(b, 80, 25)
	src := "package p\nfunc Start() {}\n" + strings.Repeat("var _ = Start()\n", 12000)
	key := tcell.NewEventKey(tcell.KeyRune, ' ', 0)
	const interval = 33 * time.Millisecond
	var starts, canceled, completed int
	var final time.Duration
	b.ReportAllocs()
	for b.Loop() {
		d := a.current()
		*d = *newDocument("", src)
		remaining := 20
		var last time.Time
		input := time.NewTimer(interval)
		for {
			prev := a.parsing.done
			a.draw()
			if a.parsing.done != nil && prev != a.parsing.done {
				starts++
			}
			if remaining == 0 && d.syntax.names != nil {
				final += time.Since(last)
				break
			}
			select {
			case <-input.C:
				last = time.Now()
				a.key(key)
				remaining--
				if remaining > 0 {
					input.Reset(interval)
				}
			case <-a.parsing.wakeup():
			case names := <-a.parsing.done:
				if names == nil || a.parsing.doc == nil {
					canceled++
				} else {
					completed++
				}
				a.finishParse(names)
			}
		}
		if d.syntax.names[strings.Index(d.Text(), "Start")].role != callName {
			b.Fatal("missing final function name")
		}
	}
	b.ReportMetric(float64(starts)/float64(b.N), "starts/op")
	b.ReportMetric(float64(canceled)/float64(b.N), "canceled/op")
	b.ReportMetric(float64(completed)/float64(b.N), "completed/op")
	b.ReportMetric(float64(final)/float64(b.N), "final-ns/op")
}

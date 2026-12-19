package ide

import (
	"context"
	"slices"
	"time"
)

const (
	backgroundParseSize = 128 << 10
	// Start immediately after idle. During bursts, wait for a quiet gap
	// before entering parser.ParseFile, which cannot be interrupted.
	parseQuiet = 50 * time.Millisecond
)

type parseRequest struct {
	doc     *document
	version uint64
	after   time.Time
	visible bool
}

// The UI keeps visible revisions in request order. A changed tile goes to
// the back so that typing in it cannot starve a stable neighbor.
type syntaxParser struct {
	queue        []parseRequest
	last         time.Time
	timer        *time.Timer
	doc          *document
	version      uint64
	cancelWorker context.CancelFunc
	done         <-chan map[int]span
	parse        func(context.Context, string, map[int]span)
}

func (p *syntaxParser) request(d *document) {
	for i := range p.queue {
		r := &p.queue[i]
		if r.doc == d && r.version == d.Version() {
			r.visible = true
			return
		}
	}
	now := time.Now()
	r := parseRequest{doc: d, version: d.Version(), visible: true}
	if now.Sub(p.last) < parseQuiet {
		r.after = now.Add(parseQuiet)
	}
	p.last = now
	p.queue = append(p.queue, r)
}

func (p *syntaxParser) wakeup() <-chan time.Time {
	if p.timer == nil {
		return nil
	}
	return p.timer.C
}

func (p *syntaxParser) cancel() {
	if p.doc != nil {
		p.cancelWorker()
		// Invalidate even a result already buffered. Keep the channel until
		// the worker returns so that two parsers can never overlap.
		p.doc = nil
	}
}

func (p *syntaxParser) stop() {
	p.cancel()
	p.queue = nil
	p.stopTimer()
}

func (p *syntaxParser) stopTimer() {
	if p.timer != nil {
		p.timer.Stop()
		p.timer = nil
	}
}

// Each draw requests names only for visible sources, including previews.
// Drop hidden and superseded entries before considering the oldest request.
func (a *app) scheduleParse() {
	p := &a.parsing
	if len(p.queue) == 0 {
		return
	}
	p.queue = slices.DeleteFunc(p.queue, func(r parseRequest) bool { return !r.visible })
	for i := range p.queue {
		p.queue[i].visible = false
	}
	if len(p.queue) == 0 {
		p.stop()
		return
	}
	next := p.queue[0]
	if p.done != nil {
		if p.doc != next.doc || p.version != next.version {
			p.cancel()
		}
		return
	}
	if wait := time.Until(next.after); wait > 0 {
		if p.timer == nil {
			p.timer = time.NewTimer(wait)
		} else {
			p.timer.Reset(wait)
		}
		return
	}
	p.stopTimer()
	a.startParse(next)
}

func (a *app) startParse(next parseRequest) {
	p := &a.parsing
	ctx, cancel := context.WithCancel(context.Background())
	src := next.doc.syntax.source
	done := make(chan map[int]span, 1)
	p.doc, p.version, p.cancelWorker, p.done = next.doc, next.version, cancel, done
	parse := p.parse
	if parse == nil {
		parse = highlightNames
	}
	a.scans.Go(func() {
		names := make(map[int]span)
		parse(ctx, src, names)
		if ctx.Err() != nil {
			names = nil
		}
		done <- names
	})
}

func (a *app) finishParse(names map[int]span) {
	p := &a.parsing
	if d := p.doc; d != nil && d.Version() == p.version && a.highlight {
		d.syntax.names = names
	}
	p.cancel()
	p.done, p.cancelWorker = nil, nil
}

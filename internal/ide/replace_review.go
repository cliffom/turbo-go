package ide

import (
	"fmt"
	"slices"

	"github.com/cliffom/turbo-go/internal/editor"
)

type proposal struct {
	plan *replacement
	hit  editor.Match
}

type replaceReview struct {
	pending           []proposal
	accepted, skipped int
	stack             []*document
	restoreCursor     func()
	top, left         int
	view              string
}

// Freeze the review in Replace One order so inserted text is never rescanned.
func (a *app) beginReview() {
	r := &replaceReview{view: a.view}
	plans := make(map[*document]*replacement)
	with := string(a.newText.input)
	for d, hit := range a.candidates(a.current(), a.searchOptions, true) {
		if hit.Text == with {
			continue
		}
		plan := plans[d]
		if plan == nil {
			plan = &replacement{doc: d, version: d.Version()}
			plans[d] = plan
		}
		p := proposal{plan, hit}
		// Candidates are ordered except for one wrap at the cursor.
		// A match can overlap its predecessor or the first match after wrapping.
		if n := len(r.pending); n > 0 && (p.overlaps(r.pending[n-1]) || p.overlaps(r.pending[0])) {
			continue
		}
		r.pending = append(r.pending, p)
	}
	if len(r.pending) == 0 {
		a.problem = "No changes"
		return
	}
	a.review = r
	a.view = ""
	a.showProposal()
}

func (p proposal) overlaps(other proposal) bool {
	return p.plan == other.plan && overlaps(p.hit, other.hit)
}

func (p proposal) valid(a *app) bool {
	return slices.Contains(a.windows, p.plan.doc) && p.plan.doc.Version() == p.plan.version
}

func (a *app) showProposal() {
	r := a.review
	if len(r.pending) == 0 {
		a.endReview("")
		return
	}
	p := r.pending[0]
	if !p.valid(a) {
		a.endReview("Source changed")
		return
	}
	d := p.plan.doc
	r.stack = slices.Clone(a.stack)
	r.top, r.left = d.top, d.left
	a.raise(d)
	r.restoreCursor = d.PreviewMatch(p.hit)
	a.formState = formState{}
	a.prompt = promptReviewReplace
}

// Undo the temporary reveal before skipping, applying or cancelling.
func (a *app) leaveProposal() {
	r := a.review
	if r.stack == nil {
		return
	}
	if p := r.pending[0]; p.valid(a) {
		r.restoreCursor()
		p.plan.doc.top, p.plan.doc.left = r.top, r.left
	}
	r.restoreCursor = nil
	if len(r.stack) == len(a.stack) {
		a.stack = r.stack
	}
	r.stack = nil
}

func (a *app) endReview(reason string) {
	r := a.review
	a.leaveProposal()
	status := fmt.Sprintf("%d replaced • %d skipped • %d pending", r.accepted, r.skipped, len(r.pending))
	if reason != "" {
		status = reason + " • " + status
	}
	if reason == "" || r.accepted > 0 {
		a.closeSearch(status)
		return
	}
	a.view, a.status = r.view, status
	a.dialogState = dialogState{}
}

func (a *app) reviewChoice(choice rune) {
	r := a.review
	p := r.pending[0]
	a.leaveProposal()
	if !p.valid(a) {
		a.endReview("Source changed")
		return
	}
	if choice == 'a' {
		a.allRemaining()
		return
	}
	r.pending = r.pending[1:]
	if choice == 's' {
		r.skipped++
	} else {
		d := p.plan.doc
		a.raise(d)
		if !a.replaceRanges(d, []editor.Match{p.hit}) {
			return
		}
		d.Move(p.hit.Start.Row, p.hit.Start.Col+len(a.newText.input))
		p.plan.version = d.Version()
		r.accepted++
		delta := len(a.newText.input) - (p.hit.End.Col - p.hit.Start.Col)
		for i := range r.pending {
			next := &r.pending[i]
			if next.plan == p.plan && next.hit.Start.Row == p.hit.Start.Row && next.hit.Start.Col >= p.hit.End.Col {
				next.hit.Start.Col += delta
				next.hit.End.Col += delta
			}
		}
	}
	a.showProposal()
}

func (a *app) allRemaining() {
	groups := map[*replacement]int{}
	for _, p := range a.review.pending {
		if !p.valid(a) {
			a.endReview("Source changed")
			return
		}
		index, ok := groups[p.plan]
		if !ok {
			index = len(a.preview)
			groups[p.plan] = index
			a.preview = append(a.preview, *p.plan)
		}
		plan := &a.preview[index]
		plan.matches = append(plan.matches, p.hit)
	}
	for i := range a.preview {
		plan := &a.preview[i]
		slices.SortFunc(plan.matches, func(x, y editor.Match) int {
			if before(x.Start, y.Start) {
				return -1
			}
			if x.Start == y.Start {
				return 0
			}
			return 1
		})
	}
	if a.searchOptions.all {
		a.formState = formState{}
		a.prompt = promptConfirmReplace
		return
	}
	a.applyReplacements()
}

// Prefer the center. If the box or its one-row shadow would cover the
// match, use the nearer clear side of the painted source row. On short
// screens the dialog's own excerpt may be the only place the match fits.
func (a *app) proposalTop(h, height int) (int, bool) {
	center := (h - height) / 2
	for _, v := range a.mouse.windows {
		if v.doc != a.current() {
			continue
		}
		row := v.rect.Min.Y + 1 + v.doc.Row() - v.first
		if row < center || row > center+height {
			break
		}
		above, below := row-height-1, row+1
		inset := formInset(h)
		if below+height <= h-inset && (above < inset || below-center <= center-above) {
			return below, true
		}
		if above >= inset {
			return above, true
		}
		return center, false
	}
	return center, true
}

func (a *app) proposalForm() form {
	r := a.review
	p := r.pending[0]
	f := form{formState: &a.formState, width: 72, title: "Confirm Replacement", top: a.proposalTop, buttons: []formButton{a.cancelButton()}}
	if !p.valid(a) {
		f.formState = &formState{}
		f.lines = []string{"Source changed • Esc to cancel"}
		f.letter = func(r rune) bool {
			if r == 'r' || r == 's' || r == 'a' {
				a.endReview("Source changed")
				return true
			}
			return false
		}
		return f
	}
	width := a.formInner(f.width)
	d, m := p.plan.doc, p.hit
	loc := fmt.Sprintf(":%d:%d", m.Start.Row+1, m.Start.Col+1)
	line := []rune(d.Line(m.Start.Row))
	context := matchExcerpt(string(line[:m.Start.Col]), m.Text, string(line[m.End.Col:]), width)
	counts := fmt.Sprintf("%d replaced • %d skipped • %d pending", r.accepted, r.skipped, len(r.pending))
	if widthOf(counts) >= width {
		counts = fmt.Sprintf("%d done  %d skipped  %d left", r.accepted, r.skipped, len(r.pending))
	}
	f.lines = []string{a.reviewName(d, width-len(loc)) + loc, context, "", replacementSummary(m.Text, string(a.newText.input), width), counts}
	all := "&All Remaining"
	if width < 52 {
		all = "&All"
	}
	f.buttons = append(f.buttons, formButton{markedLabel("&Replace"), func() { a.reviewChoice('r') }}, formButton{markedLabel("&Skip"), func() { a.reviewChoice('s') }}, formButton{markedLabel(all), func() { a.reviewChoice('a') }})
	f.extra = buttonHints(f.buttons[1:])
	return f
}

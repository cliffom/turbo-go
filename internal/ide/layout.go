package ide

import (
	"image"
	"math"

	"github.com/gdamore/tcell/v2"
)

// Bounds use terminal cells, with exclusive right and bottom edges.
// Keep requested sizes intact when the terminal temporarily shrinks.
const (
	minWidth  = 32
	minHeight = 7
)

type layout struct {
	maximized bool
	tiled     bool
	custom    map[*document]image.Rectangle
	draft     *adjustment
}

type adjustment struct {
	priorView string
	rect      image.Rectangle
	resize    bool
}

func (a *app) desktop() image.Rectangle {
	w, h := a.screen.Size()
	if a.paused != nil {
		h -= 6 // Locals
	} else {
		h -= a.diagnosticHeight()
	}
	return image.Rect(0, 1, w, h-1)
}

func canTile(area image.Rectangle, n int) bool {
	return (area.Dx()/minWidth)*(area.Dy()/minHeight) >= n
}

// Prefer roughly square grids on a conventional terminal. Give extra rows to
// the last columns so the first file gets the full left half in a three-way split.
func tiles(area image.Rectangle, n int) []image.Rectangle {
	maxCols, maxRows := area.Dx()/minWidth, area.Dy()/minHeight
	if !canTile(area, n) {
		return nil
	}
	cols := min(maxCols, int(math.Ceil(math.Sqrt(float64(n)))))
	cols = max(cols, (n+maxRows-1)/maxRows)
	rects := make([]image.Rectangle, 0, n)
	for c := 0; c < cols; c++ {
		x := area.Min.X + area.Dx()*c/cols
		right := area.Min.X + area.Dx()*(c+1)/cols
		rows := (n - len(rects)) / (cols - c)
		for r := 0; r < rows; r++ {
			y := area.Min.Y + area.Dy()*r/rows
			bottom := area.Min.Y + area.Dy()*(r+1)/rows
			rects = append(rects, image.Rect(x, y, right, bottom))
		}
	}
	return rects
}

func cascade(area image.Rectangle, n int) []image.Rectangle {
	step := image.Pt(4, 2)
	steps := min(max(1, n-1), 4, (area.Dx()-minWidth)/step.X, (area.Dy()-minHeight)/step.Y)
	base := area
	base.Max = base.Max.Sub(step.Mul(steps))
	rects := make([]image.Rectangle, n)
	for i := range rects {
		rects[i] = base.Add(step.Mul(i % (steps + 1)))
	}
	return rects
}

func fit(rect, area image.Rectangle) image.Rectangle {
	size := image.Pt(min(rect.Dx(), area.Dx()), min(rect.Dy(), area.Dy()))
	last := area.Max.Sub(size)
	x := max(area.Min.X, min(rect.Min.X, last.X))
	y := max(area.Min.Y, min(rect.Min.Y, last.Y))
	return image.Rectangle{Min: image.Pt(x, y), Max: image.Pt(x, y).Add(size)}
}

// Geometry follows opening order. Raising a window only changes painting order.
// A nil result indicates insufficient space for tiling.
func (w *workspace) restored(area image.Rectangle) map[*document]image.Rectangle {
	if area.Dx() < minWidth || area.Dy() < minHeight {
		return nil
	}
	var rects []image.Rectangle
	if w.tiled {
		rects = tiles(area, len(w.windows))
		if rects == nil {
			return nil
		}
	} else {
		rects = cascade(area, len(w.windows))
	}
	result := make(map[*document]image.Rectangle, len(w.windows))
	for i, d := range w.windows {
		r := rects[i]
		if custom, ok := w.custom[d]; ok {
			r = fit(custom, area)
		}
		result[d] = r
	}
	return result
}

func (a *app) fullDesktopEditor() bool {
	return a.lang.preview != nil || a.paused != nil || (a.maximized && a.draft == nil)
}

func (a *app) pageSize() int {
	area := a.desktop()
	if !a.fullDesktopEditor() {
		if r := a.restored(area)[a.current()]; !r.Empty() {
			area = r
		}
	}
	return max(1, area.Dy()-3)
}

func (a *app) beginAdjustment() {
	rect := a.restored(a.desktop())[a.current()]
	if rect.Empty() {
		a.status = "Too small to tile"
		return
	}
	a.draft = &adjustment{rect: rect, priorView: a.view}
	a.view = ""
}

func (a *app) adjustKey(k *tcell.EventKey) {
	draft := a.draft
	area := a.desktop()
	if k.Key() == tcell.KeyEsc {
		a.view = draft.priorView
		a.draft = nil
		return
	}
	if area.Dx() < 40 || area.Dy()+a.diagnosticHeight() < 12 || (a.tiled && !canTile(area, len(a.windows))) {
		return
	}
	r := fit(draft.rect, area)
	var delta image.Point
	switch k.Key() {
	case tcell.KeyEnter:
		if a.custom == nil {
			a.custom = make(map[*document]image.Rectangle)
		}
		a.custom[a.current()] = r
		a.maximized = false
		a.status = ""
		a.draft = nil
		return
	case tcell.KeyTab:
		draft.resize = !draft.resize
		return
	case tcell.KeyLeft:
		delta.X--
	case tcell.KeyRight:
		delta.X++
	case tcell.KeyUp:
		delta.Y--
	case tcell.KeyDown:
		delta.Y++
	default:
		return
	}
	if draft.resize || k.Modifiers()&tcell.ModShift != 0 {
		r.Max = r.Max.Add(delta)
	} else {
		r = r.Add(delta)
	}
	if r.In(area) && r.Dx() >= minWidth && r.Dy() >= minHeight {
		draft.rect = r
	}
}

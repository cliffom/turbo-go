package ide

import (
	"context"
	"image/color"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/runner"
	"github.com/cliffom/turbo-go/internal/terminal"
)

// programScreen is owned by one job. Only the UI goroutine paints frames.
// The runner updates the emulator even while the editor covers it.
type programScreen struct {
	scratch   terminal.Frame // UI goroutine only
	transport *runner.Terminal
	screen    *terminal.Screen
	damage    chan struct{}
	fail      context.CancelCauseFunc
}

func newProgramScreen(cols, rows int, fail context.CancelCauseFunc) *programScreen {
	t := runner.NewTerminal(cols, rows)
	return &programScreen{transport: t, screen: terminal.New(cols, rows, t.Reply), damage: make(chan struct{}, 1), fail: fail}
}

func (p *programScreen) feed(data string) {
	if err := p.screen.Feed(data); err != nil {
		p.fail(err)
		return
	}
	select {
	case p.damage <- struct{}{}:
	default:
	}
}

func (p *programScreen) close() {
	if p != nil {
		_ = p.screen.Close()
	}
}

func (a *app) terminalDamage() <-chan struct{} {
	if a.job == nil || a.job.program == nil || a.view != viewUserScreen || a.paused != nil {
		return nil
	}
	return a.job.program.damage
}

func (a *app) resizeProgram() {
	if a.job == nil || a.job.program == nil {
		return
	}
	p := a.job.program
	cols, rows := a.screen.Size()
	if err := p.screen.Resize(cols, rows); err != nil {
		p.fail(err)
		return
	}
	p.transport.Resize(cols, rows)
}

func terminalColor(c color.Color) tcell.Color {
	switch v := c.(type) {
	case nil:
		return tcell.ColorDefault
	case ansi.BasicColor:
		return tcell.PaletteColor(int(v))
	case ansi.IndexedColor:
		return tcell.PaletteColor(int(v))
	}
	r, g, b, _ := c.RGBA()
	return tcell.NewRGBColor(int32(r>>8), int32(g>>8), int32(b>>8))
}

func terminalStyle(s uv.Style) tcell.Style {
	st := tcell.StyleDefault.Foreground(terminalColor(s.Fg)).Background(terminalColor(s.Bg))
	if s.Underline != uv.UnderlineNone {
		st = st.Underline(tcell.UnderlineStyle(s.Underline), terminalColor(s.UnderlineColor))
	}
	if s.Attrs == 0 {
		return st
	}
	return st.Bold(s.Attrs&uv.AttrBold != 0).Dim(s.Attrs&uv.AttrFaint != 0).
		Italic(s.Attrs&uv.AttrItalic != 0).Blink(s.Attrs&(uv.AttrBlink|uv.AttrRapidBlink) != 0).
		Reverse(s.Attrs&uv.AttrReverse != 0).StrikeThrough(s.Attrs&uv.AttrStrikethrough != 0)
}

func (a *app) drawProgram(f *terminal.Frame, w, h int) {
	for y := range h {
		for x := 0; x < w; x++ {
			if y >= f.Rows || x >= f.Cols {
				a.cells.Put(x, y, " ", tcell.StyleDefault)
				continue
			}
			c := f.Cells[y*f.Cols+x]
			text := c.Text
			first, _ := utf8.DecodeRuneInString(text)
			if text == "" || unicode.IsControl(first) || c.Style.Attrs&uv.AttrConceal != 0 || x+c.Width > w {
				text = " "
			}
			a.cells.Put(x, y, text, terminalStyle(c.Style))
			if text != " " && c.Width > 1 {
				x += c.Width - 1
			}
		}
	}
	if !f.Hidden && f.X < w && f.Y < h && a.menu < 0 && a.topic == nil && a.prompt == "" {
		a.screen.ShowCursor(f.X, f.Y)
	}
}

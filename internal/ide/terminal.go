package ide

import (
	"context"
	"errors"
	"image/color"
	"io"
	"sync"
	"unicode"
	"unicode/utf8"

	uv "github.com/charmbracelet/ultraviolet"
	"github.com/charmbracelet/x/ansi"
	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/runner"
	"github.com/cliffom/turbo-go/internal/terminal"
)

// programScreen is owned by one job. Only the UI goroutine paints frames.
// The runner updates the emulator even while the editor covers it.
type programScreen struct {
	pauseMu     sync.Mutex
	frozen      debug.PauseID
	diagnostics string
	received    bool           // written by the worker, read only after it joins
	scratch     terminal.Frame // UI goroutine only
	transport   *runner.Terminal
	screen      *terminal.Screen
	damage      chan struct{}
	fail        context.CancelCauseFunc
}

func newProgramScreen(cols, rows int, fail context.CancelCauseFunc) *programScreen {
	t := runner.NewTerminal(cols, rows)
	return &programScreen{transport: t, screen: terminal.New(cols, rows, t.Reply), damage: make(chan struct{}, 1), fail: fail}
}

// Keep the snapshot and its owner together when a new stop reaches the
// worker before the UI has consumed the previous retirement.
func (p *programScreen) freeze(id debug.PauseID) {
	p.pauseMu.Lock()
	defer p.pauseMu.Unlock()
	p.screen.Freeze()
	p.frozen = id
}

func (p *programScreen) resume(id debug.PauseID) {
	p.pauseMu.Lock()
	defer p.pauseMu.Unlock()
	if p.frozen == id {
		p.screen.Resume()
		p.frozen = debug.PauseID{}
		p.transport.ResumeInput(id)
	}
}

func (p *programScreen) frozenForPause() bool {
	p.pauseMu.Lock()
	defer p.pauseMu.Unlock()
	return p.frozen != (debug.PauseID{})
}

func (p *programScreen) feed(data string) {
	p.received = true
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
	start := 0
	if a.recalling() {
		a.scroll = min(a.scroll, max(0, len(f.History)+f.Rows-h))
		start = max(-len(f.History), f.Rows-h-a.scroll)
	}
	for y := range h {
		var row []terminal.Cell
		if i := start + y; i < 0 {
			row = f.History[len(f.History)+i]
		} else if i < f.Rows {
			row = f.Cells[i*f.Cols : (i+1)*f.Cols]
		}
		for x := 0; x < w; x++ {
			if x >= len(row) {
				a.cells.Put(x, y, " ", tcell.StyleDefault)
				continue
			}
			c := row[x]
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

func (a *app) programVisible() bool {
	return a.view == viewUserScreen && a.job != nil && a.job.program != nil
}

func (a *app) liveProgram() bool {
	return a.programVisible() && a.job.running && !a.job.stopping && a.paused == nil
}

func (a *app) terminalInputError(err error) {
	if errors.Is(err, io.ErrClosedPipe) && a.liveProgram() && a.job.program.frozenForPause() {
		return
	}
	if err != nil && !errors.Is(err, runner.ErrInputPaused) {
		a.closeMenus()
		a.view = ""
		a.invalidateInput()
		a.showPrefixNotice(err.Error())
	}
}

// A stop or exit revokes the old owner's pending keyboard and menu actions.
func (a *app) leaveProgram() {
	a.mouse.cancelProgram()
	a.invalidateInput()
	a.closeMenus()
	a.topic = nil
	a.localNav = false
	a.prefix = pendingPrefix{}
	if a.pasting {
		a.pasting = false
		a.skippingPaste = true
		a.paste.Reset()
		a.pasteOwner = pasteDestination{}
	}
}

func (a *app) terminalKey(k *tcell.EventKey) bool {
	if !a.programVisible() || a.topic != nil || a.prompt != "" || a.menu >= 0 {
		return false
	}
	if !a.liveProgram() {
		switch k.Key() {
		case tcell.KeyEsc:
			a.closeView()
		case tcell.KeyCtrlC:
			a.execute(cmdStop)
		}
		return true
	}
	p := a.job.program
	if (k.Key() == tcell.KeyCtrlP || k.Key() == tcell.KeyDLE) && k.Modifiers()&^tcell.ModCtrl == 0 {
		a.mouse.cancelProgram()
		a.focusMenu(0, headingOnly)
		a.menuOrigin = true
		return true
	}
	a.terminalInputError(p.screen.Key(k, p.transport.Send))
	return true
}

// Collect paste as data, even when a byte would normally open the menu.
func (a *app) pasteProgramKey(k *tcell.EventKey) {
	key := k.Key()
	switch {
	case k.Modifiers()&^tcell.ModCtrl != 0, key == tcell.KeyBackspace, key == tcell.KeyBackspace2:
		a.rejectProgramPaste()
		return
	case key == tcell.KeyRune && k.Modifiers() == 0:
		a.paste.WriteRune(k.Rune())
	case key >= tcell.KeyCtrlSpace && key <= tcell.KeyCtrlUnderscore:
		a.paste.WriteByte(byte(key - tcell.KeyCtrlSpace))
	case key >= tcell.KeyNUL && key <= tcell.KeyUS:
		a.paste.WriteByte(byte(key))
	default:
		a.rejectProgramPaste()
		return
	}
	if a.paste.Len() > runner.TerminalInputLimit {
		a.leaveProgram()
		a.terminalInputError(runner.ErrInputFull)
	}
}

// tcell can decode pasted escapes as modified or navigation keys. Their
// original bytes are ambiguous, so never submit a truncated paste.
func (a *app) rejectProgramPaste() {
	a.leaveProgram()
	a.terminalInputError(errors.New("paste canceled (ambiguous)"))
}

func (a *app) clearRecall() { a.recall = terminal.Recall{} }

func (a *app) recalling() bool {
	return a.view == viewUserScreen && a.recall.Final != nil && !a.programVisible()
}

func (a *app) recallFooter() bool {
	return a.recalling() && (a.prefix.first != 0 || a.prefix.notice != "" || a.prefix.repeat != single)
}

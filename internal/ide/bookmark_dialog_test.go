package ide

import (
	"slices"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/debug"
	"github.com/cliffom/turbo-go/internal/editor"
	"github.com/cliffom/turbo-go/internal/lsp"
)

func TestBookmarkDialog(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		a.target.Dir = t.TempDir()
		target := a.target
		helper := newDocument("helper/main.go", "one\n  two")
		a.add(helper)
		helper.Move(1, 5)
		helper.Insert("!")
		press(a, tcell.KeyCtrlD)
		typeText(a, "s9")
		checkSlot(t, a, 9, helper, 2)
		caller := newDocument("caller/main.go", strings.Repeat("call\n", 80)+strings.Repeat("x", 100))
		a.add(caller)
		a.execute("tile")
		caller.Move(80, 90)
		caller.SelectFrom(editor.Position{Row: 80, Col: 87})
		press(a, tcell.KeyCtrlK, "t", tcell.KeyCtrlD)
		typeText(a, "S0")
		checkSlot(t, a, 0, caller, 81)
		a.draw()
		origin := a.bookmark()
		a.lang.forward = []visit{origin}
		slots := a.bookmarks
		for _, tc := range []struct{ keys, title string }{
			{"s9", "Move bookmark 9?"},
			{"c0", "Clear bookmark 0?"},
			{"1", "Bookmark 1 is empty"},
			{"c1", "Bookmark 1 is empty"},
		} {
			press(a, tcell.KeyCtrlD)
			typeText(a, tc.keys)
			for _, sz := range [][2]int{{40, 14}, size} {
				a.screen.SetSize(sz[0], sz[1])
				s := screenText(a)
				if !strings.Contains(s, tc.title) || !strings.Contains(s, "caller/main.go:81") {
					t.Fatal(s)
				}
				if a.bookmarkConfirm {
					if strings.Contains(s, "Empty") || tc.keys == "s9" && (!strings.Contains(s, "To    ") || !strings.Contains(s, "helper/main.go *:2")) {
						t.Fatal(s)
					}
				} else if sz[1] == 14 {
					if strings.Count(s, "  Empty") != 6 || !strings.Contains(s, "▼") {
						t.Fatal(s)
					}
				} else if !strings.Contains(s, "helper/main.go *:2") || strings.Count(s, "  Empty") != 8 {
					t.Fatal(s)
				}
			}
			a.inputEvent(tcell.NewEventPaste(true))
			typeText(a, "s5")
			press(a, tcell.KeyEnter)
			a.inputEvent(tcell.NewEventPaste(false))
			press(a, tcell.KeyEsc)
			if tc.keys == "s9" || tc.keys == "c0" {
				if a.prompt != "bookmarks" || a.bookmarkConfirm || a.bookmarkDigit != int(tc.keys[1]-'0') || strings.Count(screenText(a), "  Empty") != 8 {
					t.Fatal(screenText(a))
				}
				press(a, tcell.KeyEsc)
			}
			a.draw()
			if a.bookmarks != slots || a.bookmark() != origin || !caller.Selected() || len(a.lang.forward) != 1 || len(a.lang.back) != 0 || !a.editable() {
				t.Fatal(screenText(a))
			}
		}
		press(a, tcell.KeyCtrlD, tcell.KeyUp, tcell.KeyEnter)
		if a.current() != helper || helper.Col() != 2 || a.target != target || !a.editable() {
			t.Fatal(screenText(a))
		}
		press(a, tcell.KeyCtrlD)
		typeText(a, "s0")
		press(a, tcell.KeyEnter)
		checkSlot(t, a, 0, helper, 2)
		press(a, tcell.KeyCtrlD)
		typeText(a, "c9")
		clickHint(t, a, "Enter Clear")
		checkSlot(t, a, 9, nil, 0)
		press(a, tcell.KeyCtrlD)
		typeText(a, "0")
		if !caller.Marked(81) || a.target != target || !a.editable() {
			t.Fatal(screenText(a))
		}
	}
}

func TestBookmarkRoutes(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		a.setBookmark(0)
		a.add(newDocument("", "second"))
		a.setBookmark(1)
		for _, dir := range []string{"a", "b"} {
			a.add(newDocument(dir+"/"+strings.Repeat("x", 70)+".go", ""))
			a.setBookmark(len(a.windows))
		}
		for _, id := range []commandID{cmdSetBookmark, cmdJumpBookmark, cmdClearBookmark} {
			c := commandByID(id)
			press(a, tcell.KeyCtrlP, tcell.KeyRight, tcell.KeyRight, tcell.KeyEnter)
			typeText(a, string(c.mnemonic))
			if a.bookmarkAction != id {
				t.Fatal(screenText(a))
			}
			press(a, tcell.KeyEsc)
			click(a, 16, 0)
			for y, row := range strings.Split(screenText(a), "\n") {
				if strings.Contains(row, c.label) {
					click(a, 18, y)
					break
				}
			}
			s := screenText(a)
			if a.bookmarkAction != id || !strings.Contains(s, "#1 NONAME.GO:1") || !strings.Contains(s, "#2 NONAME2.GO:1") || !strings.Contains(s, "#3 …") || !strings.Contains(s, "#4 …") {
				t.Fatal(s)
			}
			press(a, tcell.KeyEsc)
		}
		press(a, tcell.KeyCtrlD)
		clickHint(t, a, "S Set")
		press(a, tcell.KeyDown, tcell.KeyDown, tcell.KeyEnter)
		checkSlot(t, a, 2, a.current(), 1)
		press(a, tcell.KeyCtrlP, "w")
		typeText(a, "1")
		if a.current() != a.windows[0] {
			t.Fatal(screenText(a))
		}
	}
}

func TestBookmarkInput(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	disabled := func() {
		t.Helper()
		for _, id := range []commandID{cmdSetBookmark, cmdJumpBookmark, cmdClearBookmark} {
			if a.disabled(id) == "" {
				t.Fatal(id)
			}
		}
		press(a, tcell.KeyCtrlD)
		if a.prompt != "" {
			t.Fatal(screenText(a))
		}
	}
	a.discovery = make(chan discovery)
	press(a, tcell.KeyCtrlD, tcell.KeyCtrlC)
	if a.discovery != nil || a.bookmarkAction != "jumpBookmark" {
		t.Fatal("Ctrl+C did not stop discovery independently of the bookmark dialog")
	}
	press(a, tcell.KeyEsc)
	a.lang.preview = newDocument("preview.go", "")
	disabled()
	a.lang.preview = nil
	j := simulatedJob(t, a)
	j.running = false
	disabled()
	j.running = true
	disabled()
	a.paused = &debug.Stop{}
	disabled()
	a.paused = nil
	a.view = "User Screen"
	typeText(a, "s9")
	press(a, tcell.KeyCtrlD)
	if j.eof || string(j.line.input) != "s9" || a.status != "Send or clear first" {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlU, tcell.KeyCtrlD, tcell.KeyCtrlC)
	if !j.eof || !j.stopping || a.prompt != "" {
		t.Fatal(screenText(a))
	}
}

func TestBookmarkClippedLineNumber(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	d := newDocument(strings.Repeat("x", 70)+"\ttail.go", strings.Repeat("line\n", 123))
	a.add(d)
	d.Move(122, 0)
	a.setBookmark(9)
	press(a, tcell.KeyCtrlD, tcell.KeyEnd)
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}} {
		a.screen.SetSize(size[0], size[1])
		if s := screenText(a); !strings.Contains(s, "9  #2 …") || !strings.Contains(s, " tail.go:123") {
			t.Errorf("%dx%d clipped bookmark location\n%s", size[0], size[1], s)
		}
	}
}

func TestBookmarksPreserveSource(t *testing.T) {
	isolateState(t)
	for _, size := range [][2]int{{80, 25}, {132, 43}} {
		a := setup(t, size[0], size[1])
		d := newDocument("main.go", "func main() {\n    // "+strings.Repeat("x", 160))
		a.add(d)
		screen := a.screen.(tcell.SimulationScreen)
		for _, p := range []palette{classicPalette(), limitedPalette()} {
			a.palette = p
			for _, pos := range []editor.Position{{}, {Row: 1, Col: 4}, {Row: 1, Col: 160}} {
				d.Move(pos.Row, pos.Col)
				before := screenText(a)
				x, y, visible := screen.GetCursor()
				check := func() {
					t.Helper()
					after := screenText(a)
					if cx, cy, shown := screen.GetCursor(); !visible || !shown || cx != x || cy != y || after != before {
						t.Fatalf("bookmark changed source or cursor at %v\n%s", pos, after)
					}
				}
				a.setBookmark(2)
				check()
				a.setBookmark(7)
				check()
				a.clearBookmark(2)
				check()
				a.clearBookmark(7)
				check()
			}
		}
	}
}

func TestJoinedBookmarksInTiles(t *testing.T) {
	isolateState(t)
	a := setup(t, 80, 25)
	a.setBookmark(4)
	d := newDocument("helper.go", "abc\ndef")
	a.add(d)
	a.execute("tile")
	a.setBookmark(0)
	press(a, tcell.KeyDown)
	a.setBookmark(9)
	press(a, tcell.KeyHome, tcell.KeyBackspace2)
	press(a, tcell.KeyCtrlD)
	if s := screenText(a); !strings.Contains(s, "0  #2 helper.go *:1") || !strings.Contains(s, "9  #2 helper.go *:1") {
		t.Fatal(s)
	}
	press(a, tcell.KeyEsc)
	for _, digit := range []int{0, 9} {
		press(a, tcell.KeyCtrlD)
		typeText(a, string('0'+rune(digit)))
		if a.current() != d || d.Row() != 0 || d.Col() != 0 || a.prompt != "" {
			t.Fatal(screenText(a))
		}
	}
	for _, size := range [][2]int{{80, 25}, {40, 14}, {132, 43}, {80, 25}} {
		a.screen.SetSize(size[0], size[1])
		if s := screenText(a); !strings.Contains(s, "  1│abcdef") {
			t.Fatal(s)
		}
	}
	const start = 40 + defaultSourceX
	click(a, start+2, 2)
	x, y, shown := a.screen.(tcell.SimulationScreen).GetCursor()
	if d.Col() != 2 || !shown || x != start+2 || y != 2 {
		t.Fatal(x, y, shown, screenText(a))
	}
	click(a, start-1, 2)
	if d.Col() != 0 {
		t.Fatal(screenText(a))
	}
	press(a, tcell.KeyCtrlK, "t")
	press(a, tcell.KeyCtrlD)
	typeText(a, "c9")
	press(a, tcell.KeyEnter)
	checkSlot(t, a, 9, nil, 0)
	press(a, tcell.KeyCtrlQ, tcell.KeyDown, tcell.KeyCtrlD)
	typeText(a, "0")
	if a.current() != d || d.Row() != 0 || a.prompt != "" {
		t.Fatal(screenText(a))
	}
	d.problems = []lsp.Diagnostic{{Message: "diagnostic"}}
	a.paused = &debug.Stop{Path: d.path, Line: 1}
	for _, p := range []palette{classicPalette(), limitedPalette()} {
		a.palette = p
		if s := screenText(a); !strings.Contains(s, "▶●!  1│abcdef") {
			t.Fatal(s)
		}
	}
}

func TestBookmarkHelpFits(t *testing.T) {
	isolateState(t)
	a := setup(t, 40, 14)
	press(a, tcell.KeyCtrlP, "hh")
	for _, size := range [][2]int{{40, 14}, {80, 25}, {132, 43}} {
		w, h := size[0], size[1]
		a.screen.SetSize(w, h)
		a.draw()
		rows := a.helpRows(w)
		start := slices.Index(rows, "Bookmarks in editable source")
		if start < 0 {
			t.Fatal("missing bookmark help")
		}
		for i, row := range rows[start:] {
			a.scroll = start + i
			screen := screenText(a)
			if !strings.Contains(screen, row) {
				t.Fatalf("%dx%d clips %q\n%s", w, h, row, screen)
			}
		}
	}
}

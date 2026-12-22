package ide

import (
	"fmt"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
)

var sections = []string{"Getting Started", "File", "Editing", "Ctrl+Q", "Ctrl+K", "Search", "Navigation", "Debugging", "Windows", "Dialogs", "Terminal", "Bookmarks in editable source"}

type helpIndex struct {
	open     bool
	selected int
	previous []int
	width    int
}

func (a *app) indexActive() bool {
	if a.topic != nil {
		return a.topic.shortcuts && a.topic.index.open
	}
	return a.view == viewHelp && a.menu < 0 && a.prompt == "" && a.index.open
}

func (i *helpIndex) list(page int) []string {
	first := max(0, i.selected-page+1)
	rows := slices.Clone(sections[first:min(len(sections), first+page)])
	rows[i.selected-first] = "› " + rows[i.selected-first]
	return rows
}

func (i *helpIndex) handle(k tcell.Key, offset *int, rows []string) bool {
	if i.open {
		switch k {
		case tcell.KeyEsc, tcell.KeyTab:
			i.open = false
		case tcell.KeyEnter:
			i.open = false
			i.previous = append(i.previous, *offset)
			*offset = max(0, slices.Index(rows, sections[i.selected]))
		default:
			i.selected = listIndex(k, i.selected, 6, len(sections))
		}
		return true
	}
	if k == tcell.KeyTab {
		i.open = true
		i.selected = 0
		for n, title := range sections {
			if at := slices.Index(rows, title); at >= 0 && at <= *offset {
				i.selected = n
			}
		}
		return true
	}
	if k == tcell.KeyEsc && len(i.previous) > 0 {
		n := len(i.previous) - 1
		*offset = i.previous[n]
		i.previous = i.previous[:n]
		return true
	}
	return false
}

// Retain the section and relative line when the catalog reflows.
func (i *helpIndex) resize(w int, offset *int, build func(int) []string) {
	if i.width != 0 && i.width != w {
		old, next := build(i.width), build(w)
		translate := func(row int) int {
			for n := len(sections) - 1; n >= 0; n-- {
				title := sections[n]
				if at := slices.Index(old, title); at >= 0 && at <= row {
					end := len(next)
					if n+1 < len(sections) {
						end = slices.Index(next, sections[n+1])
					}
					return min(end-1, slices.Index(next, title)+row-at)
				}
			}
			return row
		}
		*offset = translate(*offset)
		for j, row := range i.previous {
			i.previous[j] = translate(row)
		}
	}
	i.width = w
}

func (a *app) repeatGuide() string {
	if a.sourceReadOnly() {
		return "Repeat words with ←/→. Shift moves without selecting. Repeat matches with ↑/↓. Esc finishes in place. Ctrl+L finds once."
	}
	return "Repeat words with ←/→ and Shift to select. Repeat windows or matches with ↑/↓. Esc finishes in place. Ctrl+L finds once."
}

func (a *app) helpRows(w int) []string {
	width := overlayWidth(w) - 4
	rows := []string{sections[0], "Run Ctrl+R     Stop Ctrl+C", "Ctrl+P Menu    Tab Index", "Ctrl+P, F, N New Project", "Ctrl+P, ? Help   ? All keys", "Ctrl+Q Navigate   Ctrl+K Edit", "Type the two underlined letters.", "In dialogs, [■] works like Esc."}
	add := func(lines ...string) {
		for _, line := range lines {
			rows = append(rows, wrapDoc(line, width)...)
		}
	}
	group := func(name string) {
		for _, m := range menus {
			if m.name != name {
				continue
			}
			for _, c := range m.entries {
				keys := strings.Split(a.shortcutList(c, " / "), " / ")
				label := a.label(c)
				if c.child != nil {
					label += " ►"
				}
				if width >= 50 {
					label = fmt.Sprintf("%-22s", label)
				}
				for j, key := range keys {
					if j == 0 && widthOf(label)+1+widthOf(key) <= width {
						label += " " + key
						continue
					}
					if width >= 50 && widthOf(label)+3+widthOf(key) <= width {
						label += " / " + key
						continue
					}
					add(strings.TrimSpace(label))
					label = "   " + key
				}
				rows = append(rows, label)
			}
		}
	}
	add("Start blank with tgo. Use tgo . to restore the workspace, open a single root main.go or choose a file in Quick Open. Ctrl+N starts a new file, Ctrl+O opens a file and Ctrl+S lets you name a draft.",
		"Enter opens a menu. Esc backs up one level. Ctrl+P closes menus.",
		"On ► use Enter, Right or the underlined letter. Letters act only in the open menu.",
		"Left or Esc returns to the parent. Use ↑↓, Home or End to select and ? for help.", "Build, Run and Debug save your changes first.", sections[1])
	group("File")
	add("Quick Open matches letters in order. Delete removes a Recent entry. Reopen restores positions, never discarded edits.", sections[2])
	group("Edit")
	add("Shift+arrows select. In editable source, drag to select text or double-click a word.", "Tab inserts a tab or indents selected lines. Shift+Tab unindents. A selection ending at column 1 skips that line. Duplicate keeps breakpoints on the original. Undo once per edit.")
	for n, key := range []tcell.Key{tcell.KeyCtrlQ, tcell.KeyCtrlK} {
		add(sections[3+n])
		for _, s := range sequences {
			if s.first == key && (s.id != cmdExit || !a.acceptingInputIn(a.helpView())) {
				c, _ := a.resolveSequence(s)
				add(fmt.Sprintf("%-9s %s", s.second, c.label))
			}
		}
		if key == tcell.KeyCtrlQ {
			add(a.repeatGuide(), "Direct Ctrl+← and Ctrl+→ work once. Use Ctrl+Q if the system intercepts them.")
		}
	}
	add(sections[5])
	group("Search")
	add("Search → Command Palette opens with " + commandByID(cmdPalette).menuKeys() + ". Type letters in order, ↑↓ to select, → at the end to fill, Enter to run or Esc to cancel.")
	group("Browse")
	add("Bracket matching checks under the cursor, then just before it.",
		"In previews and during jobs, Find, Go to Line and Matching Bracket use only the displayed source. Start a new Find after changing frames. Replace requires editable source.", sections[6])
	group("Compile")
	add("In Messages or Live Problems", diagnosticGuide)
	add("Select Target applies across windows. Error jumps wrap in Messages or Live Problems. A failed build selects Messages. Enter jumps.", sections[7])
	group("Run")
	add("Terminal programs use the full screen. "+terminalGuide, "After exit, Ctrl+Q, U recalls the grid. Tab switches screens when both were saved.")
	group("Debug")
	add("I and O step only in paused source. Run ignores breakpoints. "+commandByID(cmdDebug).menuKeys()+" starts Delve. Try line 7 in a new project created with Ctrl+P, F, N.", "● Breakpoint   ▶ Execution", "Navigation leaves ▶ in place. Without source you can still step, continue, stop or use Ctrl+Q, U for the User Screen.", "Enter sends a line. Ctrl+D ends input. During input use File → Exit.", sections[8])
	group("Window")
	add("Window Selector also opens with " + commandByID(cmdWindowSelector).menuKeys() + ". Type to filter, then use 1–9 or ↑↓ and Enter.")
	add("Use Ctrl+P, W then 1–9. Size / Move uses arrows and Tab. Shift+arrows resize. Enter accepts. Esc cancels. Drag a title or lower corner.", sections[9])
	add("Ctrl+P shows destinations. Tab cycles controls. Space toggles an option. Enter uses the focused or default button. Esc goes back.", "Find / Replace: T text, N new text, O options, D direction, S scope, R origin. Ctrl+R resets options.", "Open: P path, F files. Ctrl+B browses, Ctrl+Y recalls paths. Quick Open: F find, P files.", "Find in Files: T text, O options. Tab then P recalls results. S starts a new search in results.", sections[10])
	group("Options")
	group("Help")
	add("No Fn or Option required. Option may type text. Use menus if a key is intercepted. Start tgo --no-mouse for terminal selection.", "Release Ctrl before arrows, Q to exit, H, M and [. Tab works for I. Esc, Enter, Backspace or repeating the prefix cancels.")
	notes := []string{
		"Bookmarks in editable source",
		fmt.Sprintf("%s jumps, %s sets,\n%s clears. Add a digit (0–9).",
			commandByID(cmdJumpBookmark).shortcut(), commandByID(cmdSetBookmark).shortcut(),
			commandByID(cmdClearBookmark).shortcut()),
		"Enter confirms a move or clear. Esc cancels.",
		"Ctrl+Q, P goes back after a jump.", "Ctrl+Q, O goes forward.",
		fmt.Sprintf("%s lists bookmarks by window, file and line.", commandByID(cmdJumpBookmark).shortcut()),
		"Several bookmarks can share a line. Clear each by number.",
		"Marks follow edits and joins. Deleted lines lose marks.",
		"Save and Save As keep marks. Save a Copy leaves them here.",
		"Format keeps matched lines. Reload clears marks if text changes.",
		"Undo/Redo restore marks unless you cleared or reassigned them.",
		"Closing a window drops its marks. Leaving the workspace",
		"or exiting clears all marks.",
	}
	return append(rows, wrapDoc(strings.Join(notes, "\n"), overlayWidth(w)-4)...)
}

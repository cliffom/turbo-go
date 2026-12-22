package ide

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"

	"github.com/cliffom/turbo-go/internal/project"
)

// Keep a few rows for browsing small folders. Size Quick Open from the
// unfiltered scan so the query field stays put while the user types.
func (a *app) pickerPage() int {
	_, h := a.screen.Size()
	rows := len(a.picker.rows)
	switch a.prompt {
	case promptOpen:
		rows = max(8, rows)
	case promptQuick:
		rows = max(8, len(a.picker.files))
	}
	return listPage(h, 2, rows)
}

func (a *app) pickerForm() form {
	p := a.picker
	f := form{formState: &a.formState, width: 74, title: commandByID(commandID(a.prompt)).label, changed: a.inputChanged, shortcut: a.pickerShortcut}
	f.lines = []string{shortName(p.root, a.formInner(f.width))}
	l := &formList{index: &p.index, count: len(p.rows), page: a.pickerPage(), row: a.pickerRow, navigate: a.pickerMove}
	f.list = l
	if a.prompt != promptTarget {
		l.open = a.pick
	}
	l.selectRow = func(i int) {
		p.prefix = ""
		p.index, p.useRow, p.accept = i, true, false
		a.problem = ""
	}
	l.status = fmt.Sprintf("%d / %d", min(p.index+1, len(p.rows)), p.total)
	f.buttons = []formButton{{markedLabel("&Open"), a.pick}}
	switch a.prompt {
	case promptTarget:
		l.title, l.empty = "Go commands", "No commands"
		f.notice = "Use this target in all windows"
		if a.pending == cmdArguments || a.pending == cmdBuildAs {
			f.notice = "Select to open " + commandByID(a.pending).label
		} else if a.pending != "" {
			f.notice = "Selecting a target starts " + commandByID(a.pending).label
		}
		f.buttons = []formButton{{markedLabel("&Select"), func() {
			if a.results != nil {
				p.accept = true
				return
			}
			a.chooseTarget()
		}}}
	case promptRecent:
		f.lines = nil
		l.title, l.empty = "Last opened", "No recent files or projects"
		if l.count > 0 {
			f.extra = []hint{keyHint(tcell.KeyDelete, "Del", "Remove")}
		}
		f.notice = "Del removes only the history entry"
	case promptQuick:
		f.fields = []formField{{label: "Find", short: "Find", value: &a.textField}}
		l.title, l.empty = "Project files", "No matches"
		if p.query != "" {
			l.matches = p.quickMatches
		}
		switch {
		case p.total > l.count && p.skipped > 0:
			f.notice = fmt.Sprintf("Top 100 • %d folders skipped", p.skipped)
		case p.total > l.count:
			f.notice = "Top 100 shown • type more to narrow"
		case p.skipped > 0:
			f.notice = fmt.Sprintf("%d unreadable folders skipped", p.skipped)
		}
	case promptOpen:
		f.fields = []formField{{label: "Path", short: "Path", value: &a.textField}}
		if len(a.openHistory) > 0 {
			f.fields[0].history = &a.openHistory
		}
		l.typeRune = a.typeOpenName
		l.distinct = true
		l.title, l.empty = "Folders and files", "Empty folder"
		if a.formWidth(f.width) < 46 && len(a.input) == 0 {
			l.title = "Files"
		}
		f.focusField = func() {
			p.prefix = ""
			if len(a.input) > 0 {
				p.useRow, p.accept, p.queuedMoves = false, false, nil
			}
		}
		if len(a.input) > 0 && !p.useRow {
			none := -1
			l.index = &none
			l.status = fmt.Sprintf("%d items", len(p.rows))
		}
		browse := formButton{markedLabel("&Browse"), a.browsePath}
		if len(a.input) == 0 {
			browse.run = nil
		}
		f.buttons = append(f.buttons, browse)
		if browse.run != nil {
			f.extra = []hint{keyHint(tcell.KeyCtrlB, "Ctrl+B", browse.label), keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear")}
		} else if filepath.Dir(p.root) != p.root {
			l.parent = a.parentDir
			f.extra = []hint{keyHint(tcell.KeyBackspace, "Bksp", "Parent")}
		}
		if path := a.selectedOpenPath(); path != "" {
			f.detail = p.openDetail(path, a.formInner(f.width))
		}
	}
	if a.results != nil {
		l.status = "Scanning…"
		if a.prompt == promptQuick && p.files != nil {
			l.status = "Matching…"
		}
		l.count = 0
		l.empty = ""
	} else if l.count == 0 && (a.prompt != promptOpen || len(a.input) == 0) {
		f.buttons[0].run = nil
	}
	if a.problem != "" {
		f.notice = "! " + a.problem
	}
	f.buttons = append(f.buttons, a.cancelButton(), a.helpButton())
	return f
}

func (p *picker) quickMatches(i int, dst []int) []int {
	offsets := project.MatchOffsets(p.rows[i].Path, p.query, dst)
	return p.labels.visibleOffsets(i, offsets)
}

// Give the selected path priority when space is tight.
func (p *picker) openDetail(path string, width int) string {
	const prefix = "Open: "
	room := width - len(prefix)
	details := ""
	if p.info.path == path && p.info.details != "" && room >= len(p.info.details)+24 {
		details = p.info.details
		room -= len(details) + 2
	}
	name := shortName(path, room)
	if widthOf(p.rows[p.index].Path) >= room {
		name = p.openName(p.index, room)
	}
	if details == "" {
		return prefix + name
	}
	return prefix + name + strings.Repeat(" ", max(2, room+2-widthOf(name))) + details
}

func (p *picker) rowName(i int) string {
	row := p.rows[i]
	if row.Dir {
		return row.Path + string(filepath.Separator)
	}
	return row.Path
}

func (a *app) pickerRow(i, width int) string {
	p := a.picker
	prefix := ""
	switch a.prompt {
	case promptOpen:
		return p.openName(i, width)
	case promptTarget:
		prefix = "  "
		if p.targets[i] == a.target {
			prefix = "✓ "
		}
	case promptRecent:
		prefix = "File    "
		if p.rows[i].Dir {
			prefix = "Project "
		}
	}
	return prefix + p.labels.label(i, len(p.rows), width-widthOf(prefix), func(j int) (string, string, string) {
		return "", p.rowName(j), ""
	})
}

// An open directory can be arbitrarily large. Its rows are single
// filenames sorted within each kind, so compare only adjacent names.
func (p *picker) openName(i, width int) string {
	value := p.rowName(i)
	if widthOf(value) <= width {
		return value
	}
	shared := 0
	for j := max(0, i-1); j < min(len(p.rows), i+2); j++ {
		if i != j {
			shared = max(shared, commonStart(value, p.rowName(j)))
		}
	}
	return nameExcerpt(value, shared, width)
}

func (a *app) browsePath() {
	if len(a.input) == 0 {
		return
	}
	path, err := a.typedPath()
	if err != nil {
		a.problem = pathError(err)
		return
	}
	a.focus = 0
	a.listDir(path, true)
}

func (a *app) parentDir() {
	a.focus = 0
	a.listDir(filepath.Dir(a.picker.root), false)
}

func (a *app) pickerShortcut(key tcell.Key) bool {
	p := a.picker
	switch key {
	case tcell.KeyCtrlU:
		if a.prompt == promptOpen && len(a.input) > 0 {
			a.focus = 0
			a.textField = textField{}
			a.inputChanged()
			return true
		}
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.prompt == promptOpen && len(a.input) == 0 && filepath.Dir(p.root) != p.root {
			a.parentDir()
			return true
		}
	case tcell.KeyCtrlB:
		if a.prompt == promptOpen {
			a.browsePath()
			return true
		}
	case tcell.KeyDelete:
		if a.prompt == promptRecent && len(p.rows) > 0 {
			a.recent = slices.Delete(a.recent, p.index, p.index+1)
			p.rows, p.total = a.recent, len(a.recent)
			p.index = max(0, min(p.index, len(p.rows)-1))
			a.focus = 0
			a.problem = ""
			return true
		}
	}
	return false
}

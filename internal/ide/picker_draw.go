package ide

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/gdamore/tcell/v2"
)

// Keep a few rows for browsing small folders. Size Quick Open from the
// unfiltered scan so the query field stays put while the user types.
func (a *app) pickerPage() int {
	_, h := a.screen.Size()
	rows := len(a.picker.rows)
	switch a.prompt {
	case "open":
		rows = max(8, rows)
	case "quick":
		rows = max(8, len(a.picker.files))
	}
	return max(1, min(h-10, rows))
}

func (a *app) pickerForm() form {
	p := a.picker
	f := form{formState: &a.formState, width: 74, title: commandByID(a.prompt).label, changed: a.inputChanged, shortcut: a.pickerShortcut}
	f.lines = []string{shortName(p.root, a.formWidth(f.width)-4)}
	l := &formList{index: &p.index, count: len(p.rows), page: a.pickerPage(), row: a.pickerRow, navigate: a.pickerMove}
	f.list = l
	l.selectRow = func(i int) {
		p.index, p.useRow, p.accept = i, true, false
		a.problem = ""
	}
	l.status = fmt.Sprintf("%d / %d", min(p.index+1, len(p.rows)), p.total)
	f.buttons = []formButton{{"Open", 'o', a.pick}}
	switch a.prompt {
	case "target":
		l.title, l.empty = "Go commands", "No commands"
		f.notice = "Use this target in all windows"
		if a.pending != "" {
			f.notice = "Enter selects and starts " + commandByID(a.pending).label
		}
		f.buttons = []formButton{{"Select", 's', func() {
			if a.results != nil {
				p.accept = true
				return
			}
			a.chooseTarget()
		}}}
	case "recent":
		f.lines = []string{"Recent files and projects"}
		l.title, l.empty = "Last opened", "No recent files or projects"
		f.extra = []hint{keyHint(tcell.KeyDelete, "Del", "Remove")}
		f.notice = "Del removes only the history entry"
	case "quick":
		f.fields = []formField{{"Find", "Find", &a.textField, nil}}
		l.title, l.empty = "Project files", "No matches"
		if p.total > l.count {
			f.notice = "Top 100 shown • type more to narrow"
		}
		if p.skipped > 0 {
			f.notice = fmt.Sprintf("%d unreadable folders skipped", p.skipped)
		}
	case "open":
		f.fields = []formField{{"Path", "Path", &a.textField, nil}}
		l.title, l.empty = "Folders and files", "Empty folder"
		if len(a.input) > 0 && !p.useRow {
			none := -1
			l.index = &none
			l.status = fmt.Sprintf("%d items", len(p.rows))
		}
		browse := formButton{"Browse", 'b', a.browsePath}
		if len(a.input) == 0 {
			browse.run = nil
		}
		f.buttons = append(f.buttons, browse)
		f.extra = []hint{keyHint(tcell.KeyF4, "F4", "Browse")}
		if len(a.input) == 0 {
			f.extra = append(f.extra, keyHint(tcell.KeyBackspace, "Bksp", "Parent"))
		} else {
			f.extra = append(f.extra, keyHint(tcell.KeyCtrlU, "Ctrl+U", "Clear"))
		}
	}
	if a.results != nil {
		l.status = "Scanning…"
		if a.prompt == "quick" && p.files != nil {
			l.status = "Matching…"
		}
		l.count = 0
		l.empty = ""
	} else if l.count == 0 && (a.prompt != "open" || len(a.input) == 0) {
		f.buttons[0].run = nil
	}
	if a.problem != "" {
		f.notice = "! " + a.problem
	}
	f.buttons = append(f.buttons, a.cancelButton(), a.helpButton())
	return f
}

func (a *app) pickerRow(i, width int) string {
	p := a.picker
	item := p.rows[i]
	name := item.Path
	if item.Dir {
		name += string(filepath.Separator)
	}
	prefix := ""
	switch a.prompt {
	case "target":
		prefix = "  "
		if p.targets[i] == a.target {
			prefix = "✓ "
		}
	case "recent":
		prefix = "File    "
		if item.Dir {
			prefix = "Project "
		}
	}
	return prefix + shortName(name, width-widthOf(prefix))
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
	a.listDir(path)
}

func (a *app) pickerShortcut(key tcell.Key) bool {
	p := a.picker
	switch key {
	case tcell.KeyBackspace, tcell.KeyBackspace2:
		if a.prompt == "open" && len(a.input) == 0 {
			a.focus = 0
			a.listDir(filepath.Dir(p.root))
			return true
		}
	case tcell.KeyF4:
		if a.prompt == "open" {
			a.browsePath()
			return true
		}
	case tcell.KeyDelete:
		if a.prompt == "recent" && len(p.rows) > 0 {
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

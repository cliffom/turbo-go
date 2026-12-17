package ide

import (
	"cmp"
	"fmt"
	"strings"

	"github.com/cliffom/turbo-go/internal/lsp"
)

type browseResults struct {
	items     []lsp.BrowseItem
	index     int
	labels    pathLabels
	truncated bool
	versions  map[*document]browseVersion // nil once stale, so closed buffers can be released.
}

type browseVersion struct {
	path    string
	version uint64
}

// Track the editable workspace, not the transient library preview. Opening a
// result adds a clean window. Editing it must invalidate the same list too.
func (r *browseResults) check(windows []*document) {
	if r == nil || r.stale() {
		return
	}
	for _, d := range windows {
		if v, ok := r.versions[d]; ok {
			if v.path != d.path || v.version != d.Version() {
				r.versions = nil
				return
			}
		} else {
			r.versions[d] = browseVersion{d.path, d.Version()}
		}
	}
	if len(r.versions) != len(windows) {
		r.versions = nil // A window closed. Release all borrowed documents.
	}
}

func (r *browseResults) stale() bool { return r.versions == nil }

func (a *app) checkBrowse() {
	a.references.check(a.windows)
	if r := a.browse; r != nil {
		if r != a.references {
			r.check(a.windows)
		}
		if r.stale() {
			a.interruptNavigation()
			a.dismissLanguage()
		}
	}
}

func (a *app) browseDisabled(id commandID, view string) string {
	switch {
	case a.job != nil:
		return "Stop the current job first"
	case view != "":
		return "Return to source first"
	case id == cmdReferenceResults:
		if a.references == nil {
			return "Find references first"
		}
	case !goSource(a.active()):
		return "Focus Go source"
	case a.lang.inbox == nil:
		return "gopls unavailable"
	}
	return ""
}

func (a *app) openBrowse(id commandID) {
	a.dialogState = dialogState{prompt: promptID(id), navigationOwner: a.inputOwner()}
	if id == cmdReferenceResults {
		a.browse = a.references
		a.checkBrowse()
		return
	}
	a.requestBrowse()
}

func (a *app) requestBrowse() {
	a.interruptNavigation()
	a.browse = &browseResults{versions: make(map[*document]browseVersion)}
	a.browse.check(a.windows)
	a.listTop = 0
	a.askLanguage(languageMethods[commandID(a.prompt)], false)
	a.problem = ""
	if a.lang.query.ID == 0 {
		a.problem = "gopls unavailable"
		return
	}
	a.lang.query.Filter = string(a.input)
}

func (a *app) browseReply(q lsp.Request, e lsp.Event) {
	r := a.browse
	d := a.active()
	r.check(a.windows)
	switch {
	case r.stale() || a.navigationOwner != a.inputOwner() || q.Method != languageMethods[commandID(a.prompt)] ||
		q.Path != d.languagePath() || q.Position != lsp.At(d.Row(), d.Col(), d.Line(d.Row())):
		a.problem = "Lookup expired • Search again"
	case e.Err != nil:
		a.problem = "gopls: " + e.Err.Error()
	default:
		r.items, r.truncated = e.Browse, e.Truncated
		if q.Method == lsp.References && len(r.items) > 0 {
			a.references = r
		}
	}
}

func (a *app) openBrowseItem() {
	a.checkBrowse()
	r := a.browse
	if r.stale() || len(r.items) == 0 || a.navigationOwner != a.inputOwner() {
		return
	}
	item := r.items[r.index]
	a.problem = ""
	a.definition(lsp.Event{Path: item.Path, Definition: &item.Position, Library: item.Library})
}

func (a *app) browsingSymbols() bool {
	return a.prompt == promptPackageSymbols || a.prompt == promptWorkspaceSymbols
}

func (a *app) browseSelection() string {
	r := a.browse
	if r == nil || len(r.items) == 0 {
		return ""
	}
	item := r.items[r.index]
	desc := strings.TrimSpace(item.Excerpt)
	if a.browsingSymbols() {
		desc = item.Kind + " " + item.Package + "." + item.Name
	}
	return fmt.Sprintf("%s:%d  %s", cmp.Or(item.Path, "NONAME.GO"), item.Position.Line+1, desc)
}

func (a *app) browseForm() form {
	r := a.browse
	_, h := a.screen.Size()
	f := form{formState: &a.formState, title: commandByID(commandID(a.prompt)).label, width: 120, notice: a.problem}
	l := &formList{index: &r.index, count: len(r.items), title: "Results", empty: "No references", row: r.referenceRow, distinct: true,
		selectRow: func(i int) {
			a.interruptNavigation()
			r.index, a.problem = i, ""
		}}
	if a.browsingSymbols() {
		f.fields = []formField{{label: "Filter", short: "Filter", value: &a.textField}}
		f.changed = a.requestBrowse
		l.title, l.empty, l.row = "Symbols", "No matches", r.symbolRow
	}
	// Keep the input and buttons stationary while the filter changes.
	l.page = listPage(h, len(f.fields), 32)
	if r.truncated {
		l.status = fmt.Sprintf("%d / %d+", r.index+1, l.count)
	}
	switch {
	case r.stale():
		f.notice = "Stale results • Search again"
	case a.lang.query.ID != 0:
		l.empty = "Searching…"
	case l.count == 0 && a.problem != "":
		l.empty = "Lookup unavailable"
	case l.count != 0:
		l.open = a.openBrowseItem
		if a.navigation != nil {
			f.notice = "Opening…"
		}
		f.detail = shortName(cmp.Or(r.items[r.index].Path, "NONAME.GO"), a.formInner(f.width))
	}
	f.list = l
	f.buttons = []formButton{{markedLabel("&Open"), l.open}, a.cancelButton(), a.helpButton()}
	return f
}

func (r *browseResults) location(i, width int) string {
	return r.labels.label(i, len(r.items), width, func(j int) (string, string, string) {
		item := r.items[j]
		return "", cmp.Or(item.Path, "NONAME.GO"), fmt.Sprintf(":%d", item.Position.Line+1)
	})
}

func browseColumn(text string, width int) string {
	text = excerpt(text, 0, width, false)
	return text + strings.Repeat(" ", max(1, width-widthOf(text)+1))
}

func (r *browseResults) symbolRow(i, width int) string {
	item := r.items[i]
	name, kind, pkg := width*3/10, min(9, width/6), width/6
	return browseColumn(item.Name, name) + browseColumn(item.Kind, kind) + browseColumn(item.Package, pkg) + r.location(i, width-name-kind-pkg-3)
}

func (r *browseResults) referenceRow(i, width int) string {
	item := r.items[i]
	kind := "Use  "
	if item.Declaration {
		kind = "Decl "
	}
	path := browseColumn(r.location(i, width/2), width/2)
	text := strings.TrimLeft(item.Excerpt, " \t")
	at := max(0, item.MatchByte-(len(item.Excerpt)-len(text)))
	return kind + path + excerpt(strings.TrimSpace(text), at, width-widthOf(path)-len(kind), false)
}

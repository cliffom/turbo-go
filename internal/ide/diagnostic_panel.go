package ide

import (
	"fmt"
	"unicode"

	"github.com/gdamore/tcell/v2"
)

const diagnosticGuide = "Use ↑↓ or PgUp/PgDn to select a row, ←→ to scroll and Enter to jump. E explains the diagnostic offline. Space previews source once. P follows the selection or ends preview. Esc closes preview, then returns to source. Ctrl+P, C, L focuses the lower panel. L hides it."

func (a *app) diagnosticList() bool {
	return a.view == viewMessages || a.view == viewProblems
}

func (a *app) focusPanel() {
	a.stopPreview()
	a.docked = true
	a.useProblems = a.useProblems || len(a.items) == 0
	a.view = a.diagnosticTitle()
}

// Layout uses the current space without rewriting saved window bounds.
// A preview temporarily docks the list so the source remains unobscured.
func (a *app) diagnosticHeight() int {
	if (!a.docked && a.peek == nil) || a.job != nil || a.paused != nil || a.prompt != "" || a.topic != nil || a.switching || a.view != "" && !a.diagnosticList() {
		return 0
	}
	_, h := a.screen.Size()
	return max(0, min(h-2-minHeight, max(5, min(10, h/3))))
}

func (a *app) diagnosticKey(k *tcell.EventKey) bool {
	if !a.diagnosticList() || a.job != nil {
		return false
	}
	switch k.Key() {
	case tcell.KeyEnter:
		a.stopPreview()
	case tcell.KeyDown, tcell.KeyUp, tcell.KeyPgUp, tcell.KeyPgDn:
		a.viewKey(k.Key())
		a.refreshPreview()
		return true
	case tcell.KeyEsc:
		if a.peek != nil {
			a.stopPreview()
			return true
		}
	case tcell.KeyRune:
		if k.Modifiers()&^tcell.ModShift != 0 {
			return false
		}
		switch unicode.ToLower(k.Rune()) {
		case 'l':
			if a.docked {
				a.stopPreview()
				a.docked = false
				a.closeView()
			} else {
				a.focusPanel()
			}
		case 'p':
			if a.peek != nil && a.peek.follow {
				a.stopPreview()
			} else {
				a.previewDiagnostic(true)
			}
		case ' ':
			a.previewDiagnostic(false)
		case 'e':
			a.explainDiagnostic()
		}
		return true
	}
	return false
}

func (a *app) diagnosticHints(back hint) []hint {
	local := func(key rune, name string) hint {
		return hint{string(unicode.ToUpper(key)), name, command{key: tcell.KeyRune, mnemonic: key}}
	}
	dock := local('l', "Panel")
	if a.docked {
		dock.label = "Hide"
	}
	preview := local('p', "Preview")
	if a.peek != nil && a.peek.follow {
		preview.label = "End preview"
	}
	jump := keyHint(tcell.KeyEnter, "Enter", "Jump")
	hints := []hint{back, jump}
	scroll := hint{key: "←→", label: "Scroll"}
	count := len(a.items)
	if a.view == viewProblems {
		count = 0
		for _, d := range a.windows {
			count += len(d.problems)
		}
		if count == 0 {
			return []hint{back, dock}
		}
		if a.lang.problemLimit > 0 {
			hints = append(hints, scroll)
		}
	} else {
		hints[1].label = "Go to error"
	}
	if a.view == viewMessages {
		hints = append(hints, local('e', "Explain"), preview, dock)
	} else {
		hints = append(hints, preview, local('e', "Explain"), dock)
	}
	if count > 1 {
		hints = append(hints, hint{key: "↑↓", label: "Select"})
	}
	if a.view == viewMessages {
		hints = append(hints, scroll)
	}
	if count > 8 {
		hints = append(hints, hint{key: "PgUp/Dn", label: "Page"})
	}
	return hints
}

func (a *app) diagnosticTitle() string {
	if a.useProblems {
		return viewProblems
	}
	return viewMessages
}

func (a *app) drawDiagnostics(w, h, height int) {
	y := h - 1 - height
	title := a.diagnosticTitle()
	kind := singleFrame
	if a.diagnosticList() && a.menu < 0 {
		title = "▶ " + title
		kind = doubleFrame
	}
	if a.peek != nil && a.peek.follow {
		title += " • Follow"
	}
	base := a.palette[dialogText]
	for row := y + 1; row < y+height-1; row++ {
		a.fill(0, row, w, base)
	}
	a.box(0, y, w, height, " "+title+" ", base, kind)
	if a.useProblems {
		a.paintProblems(w, h, height)
		return
	}
	rows := min(height-2, len(a.items))
	first := max(0, a.selected-rows+1)
	a.paintRows(0, y, w, first, rows, a.items, true, a.selected, a.messageOffset)
	info := fmt.Sprintf(" %d / %d ", a.selected+1, len(a.items))
	a.put(w-3-len(info), y+height-1, len(info), info, base)
}

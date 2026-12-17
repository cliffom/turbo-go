package ide

import "github.com/gdamore/tcell/v2"

// Cache token roles, never resolved colors. A palette change then affects
// every window on the next draw without invalidating source highlighting.
type role uint8

const (
	sourceText role = iota
	keyword
	typeName
	callName
	bracketMatch
	comment
	literal
	numeric
	lineNumber
	currentLine
	activeFrame
	inactiveFrame
	statusText
	menuText
	mnemonicText
	selection
	selectedMnemonic
	unavailable
	selectedUnavailable
	dialogText
	inputText
	diagnosticText
	diagnosticError
	diagnosticWarning
	diagnosticInfo
	diagnosticHint
	selectedDiagnostic
	breakpoint
	execution
	programOutput
	dropShadow
	roleCount
)

type palette [roleCount]tcell.Style

func classicPalette() palette {
	const blue = 0x0000aa
	const gray = 0xd4d4d4
	rgb := func(fg, bg int32) tcell.Style {
		return tcell.StyleDefault.Foreground(tcell.NewHexColor(fg)).Background(tcell.NewHexColor(bg))
	}
	return palette{
		sourceText:          rgb(0xffffff, blue),
		keyword:             rgb(0xffff55, blue),
		typeName:            rgb(0x65ffbb, blue),
		callName:            rgb(0xffaaff, blue),
		bracketMatch:        rgb(0, 0xffff55),
		comment:             rgb(0xaaaaaa, blue),
		literal:             rgb(0x55ffff, blue),
		numeric:             rgb(0x55ff55, blue),
		lineNumber:          rgb(0x98baff, blue),
		currentLine:         rgb(0xffff55, blue).Bold(true),
		activeFrame:         rgb(0x55ffff, blue),
		inactiveFrame:       rgb(0x98baff, blue),
		statusText:          rgb(0xffff55, blue),
		menuText:            rgb(0x000000, gray),
		mnemonicText:        rgb(0x8c0000, gray),
		selection:           rgb(0xffffff, 0x00575f),
		selectedMnemonic:    rgb(0xffff55, 0x00575f),
		unavailable:         rgb(0x555565, gray),
		selectedUnavailable: rgb(0xffffff, 0x555565),
		dialogText:          rgb(0x000000, gray),
		inputText:           rgb(0xffffff, blue),
		diagnosticText:      rgb(0x8c0000, gray),
		diagnosticError:     rgb(0xffffff, blue).Underline(tcell.NewHexColor(0xff7777)),
		diagnosticWarning:   rgb(0xffffff, blue).Underline(tcell.NewHexColor(0xffff55)),
		diagnosticInfo:      rgb(0xffffff, blue).Underline(tcell.NewHexColor(0x55ffff)),
		diagnosticHint:      rgb(0xffffff, blue).Underline(tcell.NewHexColor(0x98baff)),
		selectedDiagnostic:  rgb(0xffffff, 0x00575f),
		breakpoint:          rgb(0xff6666, blue),
		execution:           rgb(0x000000, 0x55ffff),
		programOutput:       rgb(0xdddddd, 0x101010),
		dropShadow:          rgb(0, 0),
	}
}

// Use only the eight base ANSI colors on limited terminals. Keep focus and
// execution states distinguishable through attributes and explicit markers.
func limitedPalette() palette {
	pair := func(fg, bg tcell.Color) tcell.Style {
		return tcell.StyleDefault.Foreground(fg).Background(bg)
	}
	source := pair(tcell.ColorSilver, tcell.ColorNavy)
	menu := pair(tcell.ColorBlack, tcell.ColorSilver)
	selected := pair(tcell.ColorSilver, tcell.ColorBlack)
	accent := pair(tcell.ColorOlive, tcell.ColorNavy)
	return palette{
		sourceText:          source,
		keyword:             accent.Bold(true),
		typeName:            pair(tcell.ColorGreen, tcell.ColorNavy).Bold(true),
		callName:            pair(tcell.ColorPurple, tcell.ColorNavy).Bold(true),
		bracketMatch:        pair(tcell.ColorBlack, tcell.ColorOlive).Bold(true),
		comment:             source.Italic(true),
		literal:             pair(tcell.ColorTeal, tcell.ColorNavy).Bold(true),
		numeric:             source.Bold(true),
		lineNumber:          source,
		currentLine:         accent.Bold(true),
		activeFrame:         source.Bold(true),
		inactiveFrame:       source,
		statusText:          accent,
		menuText:            menu,
		mnemonicText:        pair(tcell.ColorMaroon, tcell.ColorSilver),
		selection:           selected,
		selectedMnemonic:    selected.Bold(true),
		unavailable:         menu.Dim(true),
		selectedUnavailable: selected.Dim(true),
		dialogText:          menu,
		inputText:           source,
		diagnosticText:      pair(tcell.ColorMaroon, tcell.ColorSilver),
		diagnosticError:     source.Underline(tcell.ColorMaroon),
		diagnosticWarning:   source.Underline(tcell.ColorOlive),
		diagnosticInfo:      source.Underline(tcell.ColorTeal),
		diagnosticHint:      source.Underline(tcell.ColorSilver),
		selectedDiagnostic:  selected,
		breakpoint:          source.Bold(true),
		execution:           menu.Bold(true),
		programOutput:       selected,
		dropShadow:          pair(tcell.ColorBlack, tcell.ColorBlack),
	}
}

package editor

import "unicode"

// WordRune reports whether r belongs to an identifier, including decimal digits.
func WordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_'
}

// MoveWord skips separators and crosses one word to the left (negative
// direction) or right. Extending keeps the anchor even when crossing it.
func (b *Buffer) MoveWord(direction int, extend bool) {
	anchor := b.Anchor()
	end := b.wordBoundary(direction)
	b.Move(end.Row, end.Col)
	if extend {
		b.SelectFrom(anchor)
	}
}

func (b *Buffer) wordBoundary(direction int) Position {
	row, col := b.row, b.col
	for {
		line := []rune(b.lines[row])
		if direction < 0 {
			for col > 0 && !WordRune(line[col-1]) {
				col--
			}
			if col > 0 || row == 0 {
				for col > 0 && WordRune(line[col-1]) {
					col--
				}
				break
			}
			row--
			col = len([]rune(b.lines[row]))
		} else {
			for col < len(line) && !WordRune(line[col]) {
				col++
			}
			if col < len(line) || row == b.Len()-1 {
				for col < len(line) && WordRune(line[col]) {
					col++
				}
				break
			}
			row++
			col = 0
		}
	}
	return Position{row, col}
}

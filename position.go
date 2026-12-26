package typolice

import "unicode/utf8"

// Position gives a one-based line and column in the input. LF starts a new
// line. Each Unicode code point or invalid UTF-8 byte counts as one column.
type Position struct {
	Line, Column int
}

func (p *Position) advance(data []byte) {
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		data = data[size:]
		if r == '\n' {
			p.Line++
			p.Column = 1
		} else {
			p.Column++
		}
	}
}

// Find the code point that contains i. A stray continuation byte belongs
// to its own column, even if a valid multi-byte character precedes it.
func runeStart(text []byte, i int) int {
	if utf8.RuneStart(text[i]) {
		return i
	}
	for start := i - 1; start >= 0 && i-start < utf8.UTFMax; start-- {
		if utf8.RuneStart(text[start]) {
			_, size := utf8.DecodeRune(text[start:])
			if start+size > i {
				return start
			}
			break
		}
	}
	return i
}

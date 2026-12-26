package prose

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MathText records HTML references that affect delimiter matching.
// Translate field boundaries as the scanner visits them in source order.
type MathText struct {
	edits changes
	chars []rune
}

// Reference records a visible character that can affect a math delimiter.
func (v *MathText) Reference(source string, start int, text string) {
	r, _ := utf8.DecodeRuneInString(text)
	switch {
	case unicode.IsDigit(r):
		r = '0'
	case unicode.IsSpace(r) && r != '\n':
		r = ' '
	case !strings.ContainsRune("$\\\\()[]\n", r):
		return
	}
	at := v.Offset(start)
	v.edits = append(v.edits, change{at, at + 1, MarkEnd(source, start, 1)})
	v.chars = append(v.chars, r)
}

// Offset maps a field boundary following the references seen so far.
func (v *MathText) Offset(at int) int {
	if len(v.edits) == 0 {
		return at
	}
	last := v.edits[len(v.edits)-1]
	return last.end + at - last.originalEnd
}

// Text decodes the references after hidden delimiters have been masked.
func (v *MathText) Text(source string) string {
	if len(v.edits) == 0 {
		return source
	}
	var b strings.Builder
	b.Grow(v.Offset(len(source)))
	prev := 0
	for i, edit := range v.edits {
		b.WriteString(source[prev : prev+(edit.start-b.Len())])
		b.WriteRune(v.chars[i])
		prev = edit.originalEnd
	}
	b.WriteString(source[prev:])
	return b.String()
}

// Original maps a delimiter boundary back to the HTML source.
func (v *MathText) Original(at int) int { return v.edits.original(at) }

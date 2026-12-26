package typolice

import (
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

type paragraphMarks struct {
	punctuation, brackets bool
	next, previous        int
	math                  [][2]int
	styles                uint8
	stack                 []opening
	open                  map[rune]int
}

type opening struct {
	close rune
	at    prose.Match
}

var (
	paragraphBreak = regexp.MustCompile(`\n[ \t\r　]*\n`)
	bracketEnd     = map[rune]rune{'(': ')', '（': '）', '[': ']', '［': '］', '「': '」', '『': '』', '【': '】', '〈': '〉', '《': '》'}
)

// Both rules follow the same nesting, even across code spans and links.
func checkMarks(d *documentChecks, span string, offset int) {
	if d.marks == nil {
		enabled := func(id RuleID) bool {
			return slices.Contains(d.checks, id) && (d.rules == nil || d.rules.levels[id] != "off")
		}
		d.marks = &paragraphMarks{
			punctuation: enabled(RuleJAPunctuationStyle),
			brackets:    enabled(RuleBrackets),
			open:        make(map[rune]int),
			math:        d.mathSpans(),
			previous:    offset,
		}
	}
	m := d.marks
	if offset < m.next {
		return
	}
	// Both rule IDs can visit the same source offset.
	m.next = offset + 1
	for i, r := range span {
		if bracketEnd[r] == 0 && !strings.ContainsRune("、。，．)）]］」』】〉》", r) {
			continue
		}
		at := offset + i
		if containsSpan(&m.math, at) {
			continue
		}
		if d.newParagraph(m.previous, at) {
			d.finishParagraph()
		}
		m.previous = at
		switch r {
		case '、', '。', '，', '．':
			if m.punctuation && m.open['」']+m.open['』']+m.open['】'] == 0 {
				d.checkStyle(at, r)
			}
		default:
			if r != ')' || !orderedListMarker(d.source, at) {
				d.checkBracket(at, r)
			}
		}
	}
}

func (d *documentChecks) newParagraph(from, to int) bool {
	return !d.field.IsHTML() && (d.field.FenceBoundary > from || paragraphBreak.MatchString(d.source[from:to]))
}

func (d *documentChecks) finishParagraph() {
	m := d.marks
	if m.brackets {
		for _, open := range m.stack {
			d.extra = append(d.extra, review{open.at, RuleBrackets, "unclosed bracket"})
		}
	}
	m.stack = m.stack[:0]
	m.styles = 0
	clear(m.open)
}

func (d *documentChecks) checkStyle(at int, r rune) {
	const japanese, western = 1, 2
	style := uint8(japanese)
	if r == '，' || r == '．' {
		before, after := d.field.Around(d.source, &d.html, at, prose.MarkEnd(d.source, at, utf8.RuneLen(r)))
		left, _ := utf8.DecodeLastRuneInString(before)
		right, _ := utf8.DecodeRuneInString(after)
		if unicode.IsDigit(left) && unicode.IsDigit(right) ||
			r == '．' && unicode.Is(unicode.Latin, left) && unicode.Is(unicode.Latin, right) {
			return
		}
		style = western
	}
	if d.marks.styles&style != 0 {
		return
	}
	d.marks.styles |= style
	if d.marks.styles == japanese|western {
		d.extra = append(d.extra, review{d.markRange(at, r), RuleJAPunctuationStyle, "paragraph mixes 、。 and ，．"})
	}
}

func (d *documentChecks) markRange(at int, r rune) prose.Match {
	return prose.Match{Start: d.message.Original(at), End: d.message.Original(prose.MarkEnd(d.source, at, utf8.RuneLen(r)))}
}

func (d *documentChecks) checkBracket(at int, r rune) {
	m := d.marks
	hit := d.markRange(at, r)
	if closer := bracketEnd[r]; closer != 0 {
		m.stack = append(m.stack, opening{closer, hit})
		m.open[bracketKind(closer)]++
		return
	}
	kind := bracketKind(r)
	if m.open[kind] == 0 {
		if m.brackets {
			d.extra = append(d.extra, review{hit, RuleBrackets, "unmatched closing bracket"})
		}
		return
	}
	// A match exists. Pop each opening at most once, including unclosed
	// inner pairs such as the quote in （「例）.
	for {
		last := len(m.stack) - 1
		op := m.stack[last]
		m.stack = m.stack[:last]
		m.open[bracketKind(op.close)]--
		if bracketKind(op.close) == kind {
			if m.brackets && op.close != r {
				d.extra = append(d.extra, review{hit, RuleBrackets, "brackets differ in width"})
			}
			return
		}
		if m.brackets {
			d.extra = append(d.extra, review{op.at, RuleBrackets, "unclosed bracket"})
		}
	}
}

func orderedListMarker(s string, at int) bool {
	if at+1 == len(s) || (s[at+1] != ' ' && s[at+1] != '\t') {
		return false
	}
	i := at
	for i > 0 && s[i-1] >= '0' && s[i-1] <= '9' {
		i--
	}
	if at == i || at-i > 9 {
		return false
	}
	prefix := strings.TrimRight(s[:i], " ")
	return prefix == "" || strings.HasSuffix(prefix, "\n")
}

func bracketKind(r rune) rune {
	switch r {
	case '）':
		return ')'
	case '］':
		return ']'
	}
	return r
}

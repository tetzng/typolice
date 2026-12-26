package prose

import (
	"iter"
	"strings"
	"unicode"
)

// ScanDocument returns matches and standalone directives in reading order.
func (matcher *Matcher) ScanDocument(source string) ([]Match, []Directive) {
	return matcher.scanDocument(source, 0)
}

func (matcher *Matcher) scanDocument(source string, offsetBase int) ([]Match, []Directive) {
	text, edits := matcher.comparison.transform(source, true)
	m := document{Matcher: matcher, source: source, edits: edits, offset: offsetBase}
	var directives []Directive
	var hits []Match
	var fence codeFence
	start, offset := 0, 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		end := offset + len(line)
		switch kind := fence.line(line); kind {
		case codeLine, fenceLine:
			if start < offset {
				hits = m.scanInline(text[:offset], start, hits, &directives)
			}
			if kind == fenceLine {
				m.fenceBoundary = m.offset + m.edits.original(end)
			}
			start = end
		case blankLine:
			hits = m.scanInline(text[:end], start, hits, &directives)
			start = end
		}
		offset = end
	}
	hits = m.scanInline(text, start, hits, &directives)
	if len(edits) > 0 {
		for i, h := range hits {
			hits[i].Start, hits[i].End = edits.original(h.Start), edits.original(h.End)
		}
	}
	return hits, directives
}

type codeFence struct {
	marker     byte
	width      int
	listIndent int
}

type lineKind int

const (
	proseLine lineKind = iota
	blankLine
	codeLine
	fenceLine
)

func (f *codeFence) line(line string) lineKind {
	body, indent := trimIndent(line, 0)
	body = strings.TrimRight(body, " \t\r\n")
	if f.marker != 0 && body != "" && indent < f.listIndent {
		f.marker = 0
	}
	switch {
	case f.marker != 0:
		if indent < f.listIndent+4 && len(body) >= f.width && body[0] == f.marker && runLength(body) == len(body) {
			f.marker = 0
		}
		return codeLine
	case indent >= 4:
		return codeLine
	case body == "":
		return blankLine
	}
	body, column := listContent(body, indent)
	if strings.HasPrefix(body, "```") || strings.HasPrefix(body, "~~~") {
		n := runLength(body)
		if body[0] == '~' || !strings.Contains(body[n:], "`") {
			f.marker, f.width, f.listIndent = body[0], n, column
			return fenceLine
		}
	}
	return proseLine
}

func trimIndent(s string, column int) (string, int) {
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			column++
		case '\t':
			column += 4 - column%4
		default:
			return s[i:], column
		}
	}
	return "", column
}

func listContent(s string, indent int) (string, int) {
	i := 0
	if digit(s[0]) {
		for i < len(s) && digit(s[i]) {
			i++
		}
		if i > 9 || i == len(s) || (s[i] != '.' && s[i] != ')') {
			return s, 0
		}
	} else if s[0] != '-' && s[0] != '+' && s[0] != '*' {
		return s, 0
	}
	i++
	content, column := trimIndent(s[i:], indent+i)
	if padding := column - (indent + i); padding < 1 || padding > 4 {
		return s, 0
	}
	return content, column
}

func runLength(s string) int {
	n := 1
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return n
}

func ticks(s string, start int) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for pos := start; pos < len(s); {
			n := strings.IndexAny(s[pos:], "`<")
			if n < 0 {
				return
			}
			pos += n
			if s[pos] == '<' {
				if d, ok := directive(s, pos); ok {
					pos = d.End
				} else {
					pos++
				}
				continue
			}
			width := runLength(s[pos:])
			if !yield(pos, width) {
				return
			}
			pos += width
		}
	}
}

func escaped(text string, i int) bool {
	start := i
	for start > 0 && text[start-1] == '\\' {
		start--
	}
	return (i-start)%2 != 0
}

const markup = 1

var commandSecondByteOrMarkup = [256]byte{
	'&': markup, '<': markup, '/': markup, '\\': markup, '@': markup, '.': markup, '[': markup, ']': markup, '\r': markup, '\n': markup, '`': markup,
	'$': ' ', '%': ' ', 'a': 'w', 'n': 'p', 'i': 'm', 'f': 'r', 'r': 'e', 'c': 'a', 'e': 'c', 'p': 'r',
}

// WithMathDelimiters leaves math markers in visible text for a span visitor.
func (matcher Matcher) WithMathDelimiters() *Matcher {
	matcher.mathDelimiters = true
	return &matcher
}

func (m *document) scanInline(text string, start int, hits []Match, directives *[]Directive) []Match {
	last := make(map[int]int)
	var labels int
	for i := start; i < len(text); {
		for i < len(text) && commandSecondByteOrMarkup[text[i]] == 0 {
			i++
		}
		if i == len(text) {
			break
		}
		next := commandSecondByteOrMarkup[text[i]]
		if next != markup && (i+1 == len(text) || text[i+1] != next) {
			i++
			continue
		}
		if text[i] == '`' {
			if len(last) == 0 {
				for pos, size := range ticks(text, i) {
					last[size] = pos
				}
			}
			width := runLength(text[i:])
			if last[width] <= i || escaped(text, i) {
				i += width
				continue
			}
			hits = m.scanText(text[:i], start, hits)
			i += width
			for pos, size := range ticks(text, i) {
				if size == width {
					i = pos + size
					break
				}
			}
			start = i
			continue
		}
		if m.mathDelimiters && text[i] == '\\' && i+1 < len(text) {
			if strings.ContainsRune("()[]", rune(text[i+1])) {
				i += 2
				continue
			}
			// A delimiter can combine a literal backslash and an HTML reference.
			if m.html != 0 && text[i+1] == '&' {
				i++
				continue
			}
		}
		left, right := i, i
		switch {
		case text[i] == '&':
			if m.html != 0 {
				right += m.html.referenceLength(text[i:])
			}
		case text[i] == '<':
			if m.html != 0 {
				i++
				continue
			}
			if d, ok := directive(text, i); ok {
				right = d.End
				if len(m.edits) > 0 {
					// Only the original comment can enable a suppression.
					d, ok = directive(m.source, m.edits.original(i))
					if !ok {
						i++
						continue
					}
				}
				*directives = append(*directives, d)
				labels = 0
			}
		case next != markup:
			right += commandLength(text, i)
		default:
			left, right = address(text, start, i, &labels)
		}
		if left == right {
			i++
			continue
		}
		hits = m.scanText(text[:left], start, hits)
		if m.html != 0 && text[i] == '&' && m.reference != nil {
			m.visitHTMLContext(text, left, right)
		}
		start, i = right, right
	}
	return m.scanText(text, start, hits)
}

// ReviewReason explains when a Markdown line may preserve the author's spelling.
func ReviewReason(line string) string {
	body := strings.TrimLeft(line, " ")
	if strings.HasPrefix(body, ">") {
		return "preserve quoted text"
	}
	if strings.HasPrefix(body, "#") {
		n := runLength(body)
		if n <= 6 && n < len(body) && (body[n] == ' ' || body[n] == '\t') &&
			strings.IndexFunc(body, unicode.IsLower) < 0 && strings.IndexFunc(body, unicode.IsUpper) >= 0 {
			return "all-caps heading"
		}
	}
	return ""
}

// Recognize a single emphasized word fragment, such as the "hub" in Git**hub**.
func emphasis(text string, i int) (closeAt, width int) {
	if (i > 0 && text[i-1] == '*') || escaped(text, i) {
		return 0, 0
	}
	width = runLength(text[i:])
	if width > 2 {
		return 0, 0
	}
	closeAt = i + width
	for closeAt < len(text) && word(text[closeAt]) {
		closeAt++
	}
	if closeAt == i+width || !strings.HasPrefix(text[closeAt:], text[i:i+width]) {
		return 0, 0
	}
	end := closeAt + width
	if end < len(text) && text[end] == '*' {
		return 0, 0
	}
	return closeAt, width
}

// A run between words joins them only if it opens or closes emphasis.
func joinsName(text string, i int) bool {
	start, end := i, i+1
	if start > 0 && text[start-1] == '*' {
		start--
	}
	if end < len(text) && text[end] == '*' {
		end++
	}
	if start == 0 || end == len(text) || !wordBefore(text[:start]) || !wordAfter(text[end:]) {
		return false
	}
	if _, width := emphasis(text, start); width != 0 {
		return true
	}
	left := start
	for left > 0 && word(text[left-1]) {
		left--
	}
	open := left - (end - start)
	if open < 0 || text[open] != '*' {
		return false
	}
	closeAt, _ := emphasis(text, open)
	return closeAt == start
}

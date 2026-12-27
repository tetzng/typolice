package prose

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Match identifies the original byte range [Start, End) to replace.
type Match struct {
	Start, End int
	Preferred  string
	decoded    string
}

// Alias returns the spelling used for rule selection before source encoding.
func (m Match) Alias(source string) string {
	if m.decoded != "" {
		return m.decoded
	}
	return source[m.Start:m.End]
}

// Scan returns non-overlapping corrections in reading order.
func (m *Matcher) Scan(text string) []Match {
	hits, _ := m.ScanDocument(text)
	return hits
}

// SkippedOverlaps returns a matcher that emits only the omitted matches
// crossing the end of an earlier selection.
func (m Matcher) SkippedOverlaps() *Matcher {
	m.skippedOnly = true
	return &m
}

// ScanSpan matches an unprotected span without parsing Markdown a second time.
func (m *Matcher) ScanSpan(span string) []Match {
	d := document{Matcher: m, source: span}
	return d.scanText(span, 0, nil)
}

func (m *document) scanText(text string, i int, hits []Match) []Match {
	if m.visit != nil && i < len(text) {
		if span := m.original(i, len(text)); span != "" {
			m.visit(span, m.offset+m.edits.original(i), nil, m.field())
		}
	}
	start := i
	var views []aliasView
	for _, group := range m.normalized {
		key, edits := group.comparison.transform(text[start:], true)
		filtered := group.WithFilter(m.skip)
		views = append(views, aliasView{document: document{Matcher: filtered, source: text[start:], edits: edits}, text: key})
	}
	selectedEnd := 0
	for i < len(text) {
		var best Match
		var correct bool
		if text[i] < utf8.RuneSelf && (m.html != 0 && i == start || WordStart(text, i)) {
			best, correct = m.longest(text, i)
		}
		if len(m.literal.edges) > 0 {
			if hit := m.longestLiteral(text, i); hit.End > 0 && hit.End >= best.End {
				best, correct = hit, m.original(i, hit.End) == hit.Preferred
			}
		}
		for j := range views {
			hit := views[j].longestAt(i - start)
			if hit.End > 0 && start+hit.End >= best.End {
				hit.Start, hit.End = i, start+hit.End
				best, correct = hit, text[i:hit.End] == hit.Preferred
			}
		}
		if best.End == 0 {
			i++
			continue
		}
		if m.skippedOnly {
			if i >= selectedEnd {
				selectedEnd = best.End
			} else if !correct && best.End > selectedEnd {
				hits = append(hits, best)
			}
			i++
			continue
		}
		if !correct {
			hits = append(hits, best)
		}
		i = best.End
	}
	return hits
}

func (m *document) active(alias, key, preferred string, literal bool) bool {
	return alias != "" && (m.skip == nil || alias == preferred || !m.skip(alias, key, preferred, literal))
}

func (m *document) longestLiteral(text string, start int) Match {
	var best Match
	n := &m.literal
	for pos := start; pos < len(text); pos++ {
		n = n.next(text[pos])
		if n == nil {
			break
		}
		if n.term != nil && m.active(m.original(start, pos+1), text[start:pos+1], n.term.preferred, true) {
			best = Match{Start: start, End: pos + 1, Preferred: n.term.preferred}
		}
	}
	return best
}

func (m *document) longest(text string, start int) (best Match, correct bool) {
	if start > 0 && text[start-1] == '*' && joinsName(text, start-1) {
		return best, false
	}
	var closeAt, width int
	var glyph bool
	n := &m.root
	var local [8]int
	gaps := local[:0]
	for pos, depth := start, 0; pos < len(text); {
		if text[pos] == '*' && width == 0 {
			closeAt, width = emphasis(text, pos)
			end := closeAt + width
			if pos == start && width > 0 && (end == len(text) || !word(text[end])) {
				break
			}
			pos += width
		}
		next, size := n.next(fold(text[pos])), 1
		if next == nil && m.comparison.CheckGlyphs && width == 0 {
			next, size = n.glyph(text[pos:])
			glyph = true
		}
		if next == nil {
			break
		}
		pos += size
		if next == n {
			// An invisible character can precede a space in the name.
			// Glyph checks the original spacing against the preferred form.
			pos = m.skipSpaces(text, pos)
			continue
		}
		n = next
		depth++
		if pos == closeAt {
			pos += width
		}
		if n.term != nil && pos >= closeAt && n.term.accepts(text[start:pos], gaps, glyph) &&
			(pos == len(text) || !wordAfter(text[pos:]) && (text[pos] != '*' || !joinsName(text, pos))) {
			alias := m.original(start, pos)
			raw := alias
			if width > 0 && len(raw) == len(n.term.preferred)+2*width {
				raw = strings.ReplaceAll(raw, "*", "")
			}
			if raw == n.term.preferred || !m.localTools[raw] && !m.localTools[n.term.preferred] &&
				ToolContext(n.term.preferred, text[:start], text[pos:]) && m.active(alias, text[start:pos], n.term.preferred, false) {
				best = Match{Start: start, End: pos, Preferred: n.term.preferred}
				correct = raw == n.term.preferred
			}
		}
		if len(n.edges) == 0 {
			break
		}
		if end := m.skipSpaces(text, pos); end != pos {
			gaps = append(gaps, depth)
			pos = end
		}
	}
	return best, correct
}

func (t *term) accepts(raw string, gaps []int, glyph bool) bool {
	if glyph {
		_, kind := Glyph(raw, t.preferred)
		return kind != ""
	}
	if t.exact != "" {
		return raw == t.exact
	}
	missing := t.required
	for _, gap := range gaps {
		switch t.breaks[gap] {
		case noSpace:
			return false
		case requiredSpace:
			missing--
		}
	}
	return missing == 0
}

func (m *Matcher) skipSpaces(text string, i int) int {
	for i < len(text) {
		switch {
		case text[i] == ' ' || m.comparison.AllowTabs && text[i] == '\t':
			i++
		case strings.HasPrefix(text[i:], "\u00a0"):
			i += len("\u00a0")
		case strings.HasPrefix(text[i:], "\u3000"):
			i += len("\u3000")
		default:
			return i
		}
	}
	return i
}

// WordStart reports whether a name may start at i.
func WordStart(text string, i int) bool { return i == 0 || !wordBefore(text[:i]) }

// WordEnd reports whether a name may end at i.
func WordEnd(text string, i int) bool { return i == len(text) || !wordAfter(text[i:]) }

func wordBefore(prefix string) bool {
	if c := prefix[len(prefix)-1]; c < utf8.RuneSelf {
		return word(c)
	}
	r, size := utf8.DecodeLastRuneInString(prefix)
	if !unicode.IsMark(r) {
		return extendedWord(r)
	}
	for unicode.IsMark(r) {
		prefix = prefix[:len(prefix)-size]
		r, size = utf8.DecodeLastRuneInString(prefix)
	}
	return !unicode.In(r, unicode.Hiragana, unicode.Katakana, unicode.Han)
}

func wordAfter(suffix string) bool {
	if suffix[0] < utf8.RuneSelf {
		return word(suffix[0])
	}
	r, _ := utf8.DecodeRuneInString(suffix)
	return extendedWord(r)
}

func extendedWord(r rune) bool {
	return unicode.Is(unicode.Latin, r) || unicode.IsDigit(r) || unicode.IsMark(r) || r == '＿'
}

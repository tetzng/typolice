package prose

import (
	"errors"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"
)

// Comparison selects opt-in transformations for prose and dictionary aliases.
type Comparison struct {
	FoldWidth, NFC, CheckGlyphs, AllowTabs bool
}

// ParseNormalization reads a preferred name's comparison settings.
func ParseNormalization(options []string) (Comparison, error) {
	var c Comparison
	for _, option := range options {
		switch {
		case option == "nfc" && !c.NFC:
			c.NFC = true
		case option == "fold-width" && !c.FoldWidth:
			c.FoldWidth = true
		default:
			return Comparison{}, errors.New("normalize expects nfc or fold-width without duplicates")
		}
	}
	if len(options) == 0 {
		return Comparison{}, errors.New("normalize expects at least one comparison")
	}
	return c, nil
}

// WithComparison shares the index. Supply overlay aliases in comparison form.
func (m Matcher) WithComparison(c Comparison) *Matcher {
	m.comparison = c
	return &m
}

// Key returns the spelling used for dictionary lookups.
func (c Comparison) Key(text string) string {
	key, _ := c.transform(text, false)
	return key
}

// A changed segment can map to multiple bytes in either representation.
// A match must include all or none of the segment.
type change struct {
	start, end, originalEnd int
}

type changes []change

func (edits changes) original(pos int) int {
	i := sort.Search(len(edits), func(i int) bool { return edits[i].end > pos })
	if i < len(edits) && edits[i].start < pos {
		return -1
	}
	if i == 0 {
		return pos
	}
	last := edits[i-1]
	return last.originalEnd + (pos - last.end)
}

func (c Comparison) transform(text string, track bool) (string, changes) {
	if !c.FoldWidth && !c.NFC {
		return text, nil
	}
	var b strings.Builder
	var edits changes
	last := 0
	for i := 0; i < len(text); {
		r, n := utf8.DecodeRuneInString(text[i:])
		fold := c.FoldWidth && ('Ａ' <= r && r <= 'Ｚ' || 'ａ' <= r && r <= 'ｚ' || '０' <= r && r <= '９')
		size := n
		if c.NFC {
			size = norm.NFC.NextBoundaryInString(text[i:], true)
		}
		segment := text[i : i+size]
		if fold && !strings.HasPrefix(text[i+n:], "\ufe0f") && !strings.HasPrefix(text[i+n:], "\u20e3") {
			segment = string(r-('Ａ'-'A')) + segment[n:]
		}
		if c.NFC {
			segment = norm.NFC.String(segment)
		}
		if segment != text[i:i+size] {
			b.WriteString(text[last:i])
			if track {
				edits = append(edits, change{b.Len(), b.Len() + len(segment), i + size})
			}
			b.WriteString(segment)
			last = i + size
		}
		i += size
	}
	if last == 0 {
		return text, nil
	}
	b.WriteString(text[last:])
	return b.String(), edits
}

type document struct {
	*Matcher
	source        string
	offset        int
	edits         changes
	html          htmlContext
	fenceBoundary int
	quoted        bool
}

func (d *document) original(start, end int) string {
	if len(d.edits) > 0 {
		start, end = d.edits.original(start), d.edits.original(end)
		if start < 0 || end < 0 {
			return ""
		}
	}
	return d.source[start:end]
}

// Each comparison gets one view of the visible span. Advance in source
// order so a change in one view cannot hide a literal match in another.
type aliasView struct {
	document
	text  string
	next  int
	delta int
}

func (v *aliasView) longestAt(start int) Match {
	for v.next < len(v.edits) && v.edits[v.next].originalEnd <= start {
		edit := v.edits[v.next]
		v.delta = edit.end - edit.originalEnd
		v.next++
	}
	pos := start + v.delta
	if v.next < len(v.edits) && v.edits[v.next].start < pos {
		return Match{}
	}
	h := v.longestLiteral(v.text, pos)
	if h.End > 0 {
		h.Start, h.End = start, v.edits.original(h.End)
	}
	return h
}

// WouldMatchAlias reports whether a literal alias would overlap a proposed replacement.
func (m *Matcher) WouldMatchAlias(before, replacement, after string) bool {
	for _, group := range m.normalized {
		if group.WouldMatchAlias(before, replacement, after) {
			return true
		}
	}
	if m.maxLiteral == 0 {
		return false
	}
	// Bound the context even when a document has many suggestions. A full-width
	// digit can shrink to one byte when we build the comparison key.
	limit := m.maxLiteral
	if m.comparison.FoldWidth || m.comparison.NFC {
		limit *= utf8.UTFMax
	}
	left := m.comparison.Key(before[max(0, len(before)-limit):])
	right := m.comparison.Key(after[:min(limit, len(after))])
	edit := m.comparison.Key(replacement)
	text := left + edit + right
	d := document{Matcher: m, source: text}
	for i := max(0, len(left)-m.maxLiteral+1); i < len(left)+len(edit); i++ {
		if d.longestLiteral(text, i).End > len(left) {
			return true
		}
	}
	return false
}

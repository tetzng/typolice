package prose

import (
	"iter"
	"strings"
)

func (m *Matcher) scanMarkdown(text string) []Match {
	var hits []Match
	var fence string
	start, offset := 0, 0
	for line := range strings.SplitAfterSeq(text, "\n") {
		body := strings.TrimLeft(line, " ")
		indented := len(line)-len(body) >= 4 || strings.HasPrefix(body, "\t")
		body = strings.TrimRight(body, " \t\r\n")
		end := offset + len(line)
		switch {
		case fence != "":
			if !indented && strings.HasPrefix(body, fence) && runLength(body) == len(body) {
				fence = ""
			}
			start = end
		case indented:
			hits = m.scanInline(text[:offset], start, hits)
			start = end
		case body == "":
			hits = m.scanInline(text[:end], start, hits)
			start = end
		case strings.HasPrefix(body, "```") || strings.HasPrefix(body, "~~~"):
			n := runLength(body)
			if body[0] == '~' || !strings.Contains(body[n:], "`") {
				fence = body[:n]
				hits = m.scanInline(text[:offset], start, hits)
				start = end
			}
		}
		offset = end
	}
	return m.scanInline(text, start, hits)
}

func runLength(s string) int {
	n := 1
	for n < len(s) && s[n] == s[0] {
		n++
	}
	return n
}

func ticks(s string) iter.Seq2[int, int] {
	return func(yield func(int, int) bool) {
		for pos := 0; pos < len(s); {
			n := strings.IndexByte(s[pos:], '`')
			if n < 0 {
				return
			}
			pos += n
			width := runLength(s[pos:])
			if !yield(pos, width) {
				return
			}
			pos += width
		}
	}
}

func (m *Matcher) scanInline(text string, start int, hits []Match) []Match {
	var labels int
	paragraph := text[start:]
	if !strings.Contains(paragraph, "`") {
		return m.scanLinks(text, start, hits, &labels)
	}
	remaining := make(map[int]int)
	for _, width := range ticks(paragraph) {
		remaining[width]++
	}

	base, open := start, 0
	for pos, width := range ticks(paragraph) {
		remaining[width]--
		if open != 0 {
			if width == open {
				start = base + pos + width
				open = 0
			}
			continue
		}
		before := pos
		for before > 0 && paragraph[before-1] == '\\' {
			before--
		}
		if (pos-before)%2 == 0 && remaining[width] > 0 {
			hits = m.scanLinks(text[:base+pos], start, hits, &labels)
			open = width
		}
	}
	return m.scanLinks(text, start, hits, &labels)
}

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

func escaped(text string, i int) bool {
	start := i
	for start > 0 && text[start-1] == '\\' {
		start--
	}
	return (i-start)%2 != 0
}

func (m *Matcher) scanInline(text string, start int, hits []Match) []Match {
	last := make(map[int]int)
	for pos, width := range ticks(text[start:]) {
		last[width] = start + pos
	}

	var labels int
	for i := start; i < len(text); {
		n := strings.IndexAny(text[i:], "/\\@.[]\r\n`")
		if n < 0 {
			break
		}
		i += n
		if text[i] == '`' {
			width := runLength(text[i:])
			if last[width] <= i || escaped(text, i) {
				i += width
				continue
			}
			hits = m.scanText(text[:i], start, hits)
			i += width
			for pos, size := range ticks(text[i:]) {
				if size == width {
					i += pos + size
					break
				}
			}
			start = i
			continue
		}
		left, right := address(text, start, i, &labels)
		if left == right {
			i++
			continue
		}
		hits = m.scanText(text[:left], start, hits)
		start, i = right, right
	}
	return m.scanText(text, start, hits)
}

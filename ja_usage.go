package typolice

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

func (c *Checker) usageMatcher() *prose.Matcher {
	reserved := make(map[string]bool)
	for name := range c.prose.CustomNames() {
		reserved[name] = true
	}
	entries := make(map[string][]string)
	if c.rules != nil {
		for preferred, examples := range c.rules.usage {
			if c.custom[c.aliasKey(preferred)] {
				continue
			}
			for _, example := range examples {
				if !reserved[example] && !c.custom[c.aliasKey(example)] {
					entries[preferred] = append(entries[preferred], example)
					reserved[example] = true
				}
			}
			reserved[preferred] = true
		}
	}
	// An empty preferred form records a spelling for comparison only.
	for _, form := range []string{"申し込み", "申込み"} {
		if !reserved[form] && !c.custom[form] {
			entries[""] = append(entries[""], form)
		}
	}
	return new(prose.Matcher).WithOverlays(entries)
}

func checkJapaneseUsage(d *documentChecks, span string, offset int) {
	if d.rules != nil && d.rules.levels[RuleJAUsage] == "off" {
		return
	}
	d.usageQuote.begin(d.source, offset, len(span))
	for pos := d.usageQuote.skip(span, 0); pos < len(span); {
		start := pos
		for pos < len(span) {
			r, n := utf8.DecodeRuneInString(span[pos:])
			closer := usageQuoteEnd(r)
			if closer != 0 && (r != '\'' || prose.WordStart(span, pos)) {
				d.usageQuote.closer, d.usageQuote.depth = closer, 1
				break
			}
			pos += n
		}
		for _, hit := range d.usage.ScanSpan(span[start:pos]) {
			at := offset + start + hit.Start
			raw := hit.Alias(span[start:pos])
			end := at + len(raw)
			if hit.Preferred == "" {
				if !strings.HasPrefix(d.source[end:], "ボタン") {
					d.recordTerm(termKey{RuleJAUsage, "申込み"}, raw, termRange{d.message.Original(at), d.message.Original(end)})
				}
			} else if usageContext(d.source[:at], raw, d.source[end:], hit.Preferred) {
				d.suggest(RuleJAUsage, at, raw, hit.Preferred, "project usage example")
			}
		}
		if d.usageQuote.closer != 0 {
			_, n := utf8.DecodeRuneInString(span[pos:])
			pos = d.usageQuote.skip(span, pos+n)
		}
	}
}

func usageContext(before, raw, after, preferred string) bool {
	first, _ := utf8.DecodeRuneInString(raw)
	last, _ := utf8.DecodeLastRuneInString(raw)
	left, _ := utf8.DecodeLastRuneInString(before)
	right, _ := utf8.DecodeRuneInString(after)
	if unicode.Is(unicode.Katakana, first) && (unicode.Is(unicode.Katakana, left) || left == 'ー') ||
		unicode.Is(unicode.Katakana, last) && (unicode.Is(unicode.Katakana, right) || right == 'ー') {
		return false
	}
	const separators = " \t　/／・:：,、（(＝=【［[「『*`"
	before = strings.TrimRight(before, separators)
	after = strings.TrimLeft(after, separators)
	before = strings.TrimRight(strings.TrimSuffix(before, "と"), separators)
	after = strings.TrimLeft(strings.TrimPrefix(after, "と"), separators)
	if strings.HasSuffix(before, preferred) || strings.HasPrefix(after, preferred) {
		return false
	}
	if r, n := utf8.DecodeLastRuneInString(before); strings.ContainsRune("はをが", r) {
		before = strings.TrimRight(before[:len(before)-n], separators)
	}
	for _, cue := range []string{"読み", "読み方", "読み仮名", "発音", "よみかた"} {
		if strings.HasSuffix(before, cue) {
			return false
		}
	}
	for _, cue := range []string{"読", "発音", "よみ", "の読", "の発音"} {
		if strings.HasPrefix(after, cue) {
			return false
		}
	}
	return true
}

func usageQuoteEnd(r rune) rune {
	switch r {
	case '【':
		return '】'
	case '［':
		return '］'
	case '（':
		return '）'
	case '(':
		return ')'
	default:
		return quoteEnds[r]
	}
}

type usageSpan struct {
	closer     rune
	depth, end int
}

func (q *usageSpan) begin(source string, offset, size int) {
	if q.closer != 0 && (offset < q.end || strings.ContainsAny(source[q.end:offset], "\r\n")) {
		q.closer, q.depth = 0, 0
	}
	q.end = offset + size
}

func (q *usageSpan) skip(span string, start int) int {
	if q.closer == 0 {
		return start
	}
	for i, r := range span[start:] {
		end := start + i + utf8.RuneLen(r)
		switch {
		case r == '\n' || r == '\r':
			q.depth = 0
		case r == q.closer:
			if (r == '\'' || r == '’') && !prose.WordEnd(span, end) {
				continue
			}
			q.depth--
		case usageQuoteEnd(r) == q.closer:
			q.depth++
		}
		if q.depth == 0 {
			q.closer = 0
			return end
		}
	}
	return len(span)
}

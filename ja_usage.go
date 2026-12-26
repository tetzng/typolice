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
	d.usageSpan(span, offset, false)
}

type usageSpan struct {
	quoteState[prose.Match]
	end int
}

func (d *documentChecks) usageSpan(span string, offset int, reference bool) {
	q := &d.usageQuote
	if offset < q.end || strings.ContainsAny(d.source[q.end:offset], "\r\n") {
		d.flushUsage()
	}
	q.resolve(span, usageQuoteEnd(q.mark))
	start := 0
	collect := func(end int) {
		if reference || start == end {
			return
		}
		for _, hit := range d.usage.ScanSpan(span[start:end]) {
			hit.Start += offset + start
			hit.End += offset + start
			q.pending = append(q.pending, hit)
		}
	}
	for i, r := range span {
		if r != '\r' && r != '\n' && usageQuoteEnd(r) == 0 && len(q.open[r]) == 0 {
			continue
		}
		collect(i)
		start = i + utf8.RuneLen(r)
		if r == '\r' || r == '\n' {
			d.flushUsage()
			continue
		}
		if i > 0 {
			q.previous, _ = utf8.DecodeLastRuneInString(span[:i])
		}
		q.mark, q.markAt = r, offset+i
		if start < len(span) {
			q.resolve(span[start:], usageQuoteEnd(r))
		}
	}
	collect(len(span))
	if len(span) > 0 && q.mark == 0 {
		q.previous, _ = utf8.DecodeLastRuneInString(span)
	}
	q.end = offset + len(span)
}

func (d *documentChecks) flushUsage() {
	q := &d.usageQuote
	q.resolve("", usageQuoteEnd(q.mark))
	for _, hit := range q.pending {
		raw := hit.Alias(d.source)
		if hit.Preferred == "" {
			if !strings.HasPrefix(d.source[hit.End:], "ボタン") {
				d.recordTerm(termKey{RuleJAUsage, "申込み"}, raw, termRange{d.message.Original(hit.Start), d.message.Original(hit.End)})
			}
		} else if usageContext(d.source[:hit.Start], raw, d.source[hit.End:], hit.Preferred) {
			d.suggest(RuleJAUsage, hit.Start, raw, hit.Preferred, "project usage example")
		}
	}
	q.pending = q.pending[:0]
	q.previous = 0
	clear(q.open)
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

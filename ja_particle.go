package typolice

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

var (
	particleBreak = regexp.MustCompile("^(?:#{1,6}(?:[ \\t]|$)|[-+*][ \\t]|[0-9]{1,9}[.)][ \\t]|```|~~~|(?:-{3,}|_{3,}|[*]{3,})$)")
	objectEnd     = regexp.MustCompile(`[\p{Han}\p{Katakana}ー]{2}$`)
	objectAction  = regexp.MustCompile(`^をを(?:` +
		`(?:変更|保存|確認|追加|削除|選択|入力|更新|作成|表示|実行|設定|指定|使用)` +
		`(?:する|します|しました|して|した|しない)|開く|開いて|押す|押して|使う|使って)`)
)

type particleContext struct {
	quotes   [][]int
	math     [][2]int
	quoteEnd int
}

func (c *Checker) particleNameMatcher() *prose.Matcher {
	var names []string
	for name := range c.prose.CustomNames() {
		if strings.Contains(name, "を") {
			names = append(names, name)
		}
	}
	if len(names) == 0 {
		return nil
	}
	return new(prose.Matcher).WithOverlays(map[string][]string{"": names})
}

func checkJapaneseParticles(d *documentChecks, span string, offset int) {
	if d.field.Quoted || d.rules != nil && d.rules.levels[RuleJAParticle] == "off" {
		return
	}
	if d.particles == nil {
		d.particles = &particleContext{math: d.mathSpans()}
	}
	p, q := d.particles, &d.particleQuote
	if !d.field.IsHTML() && d.field.End > p.quoteEnd {
		p.quoteEnd = d.field.End
		p.quotes = particleBlockQuotes(d.source[d.field.Start:d.field.End], d.field.Start)
	}
	q.resolve(span, particleQuoteEnd(q.mark))
	var names []prose.Match
	if d.particleNames != nil && strings.Contains(span, "をを") {
		names = d.particleNames.ScanSpan(span)
	}
	for i, r := range span {
		at := offset + i
		if containsSpan(&p.quotes, at) || containsSpan(&p.math, at) {
			continue
		}
		if closer := particleQuoteEnd(r); closer != 0 || len(q.open[bracketKind(r)]) != 0 {
			if len(q.open) > 0 && d.newParagraph(q.markAt, at) {
				d.flushParticles()
			}
			if i > 0 {
				q.previous, _ = utf8.DecodeLastRuneInString(span[:i])
			}
			q.mark, q.markAt = bracketKind(r), at
			if end := i + utf8.RuneLen(r); end < len(span) {
				q.resolve(span[end:], closer)
			}
			continue
		}
		if r != 'を' || !objectAction.MatchString(span[i:]) || !objectEnd.MatchString(span[max(0, i-2*utf8.UTFMax):i]) {
			continue
		}
		end := i + len("をを")
		for len(names) > 0 && names[0].End <= i {
			names = names[1:]
		}
		if len(names) > 0 && names[0].Start < end {
			continue
		}
		hit := prose.Match{Start: d.message.Original(at), End: d.message.Original(offset + end)}
		q.pending = append(q.pending, review{hit, RuleJAParticle, "possible repeated object particle"})
	}
	if q.mark == 0 {
		q.previous, _ = utf8.DecodeLastRuneInString(span)
	}
}

func particleQuoteEnd(r rune) rune {
	if closer := quoteEnds[r]; closer != 0 {
		return closer
	}
	return bracketKind(bracketEnd[r])
}

func (d *documentChecks) flushParticles() {
	q := &d.particleQuote
	q.resolve("", 0)
	d.extra = append(d.extra, q.pending...)
	*q = quoteState[review]{}
}

// A Markdown paragraph may continue a quote without repeating its marker.
func particleBlockQuotes(text string, offset int) [][]int {
	if !strings.Contains(text, ">") {
		return nil
	}
	var quotes [][]int
	quoted := false
	for line := range strings.SplitAfterSeq(text, "\n") {
		body := strings.TrimSpace(line)
		end := offset + len(line)
		if rest, ok := strings.CutPrefix(body, ">"); ok {
			if len(quotes) > 0 && quotes[len(quotes)-1][1] == offset {
				quotes[len(quotes)-1][1] = end
			} else {
				quotes = append(quotes, []int{offset, end})
			}
			rest = strings.TrimSpace(rest)
			quoted = rest != "" && !particleBreak.MatchString(rest)
		} else if quoted {
			quoted = body != "" && !particleBreak.MatchString(body)
			if quoted {
				quotes[len(quotes)-1][1] = end
			}
		}
		offset = end
	}
	return quotes
}

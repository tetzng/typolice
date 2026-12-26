package typolice

import (
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

var quoteEnds = map[rune]rune{'"': '"', '\'': '\'', '“': '”', '‘': '’', '「': '」', '『': '』', '[': ']'}

func checkRepeatedWords(d *documentChecks, span string, offset int) {
	for line := range strings.SplitAfterSeq(span, "\n") {
		d.repeatQuote.begin(d.source, offset, len(line))
		if (offset == d.repeatQuote.start || d.source[offset-1] == '\n') && strings.HasPrefix(strings.TrimLeft(line, " \t"), ">") {
			d.repeatQuote.closer = '\n'
		}
		checkRepeatedLine(d, line, offset)
		offset += len(line)
	}
}

func checkRepeatedLine(d *documentChecks, line string, offset int) {
	var start, end int
	var repeated bool
	for pos := d.repeatQuote.skip(line, 0); pos < len(line); {
		i := pos
		if !isEnglishLetter(line[i]) {
			r, n := utf8.DecodeRuneInString(line[i:])
			pos += n
			if (r == '\'' || r == '"') && !prose.WordStart(d.source, offset+i) {
				continue // Apostrophe or measurement, e.g. don't or 2".
			}
			if closer := quoteEnds[r]; closer != 0 {
				d.repeatQuote.closer = closer
				pos = d.repeatQuote.skip(line, pos)
			}
			continue
		}
		for pos < len(line) && isEnglishLetter(line[pos]) {
			pos++
		}
		if !prose.WordStart(line, i) || !prose.WordEnd(line, pos) {
			continue
		}
		word := line[i:pos]
		same := word == line[start:end] && strings.Trim(line[end:i], " \t") == ""
		if same && !repeated {
			switch strings.ToLower(word) {
			case "had", "that", "very", "so", "no", "bye":
			default:
				d.suggest(RuleRepeatedWord, offset+start, line[start:pos], strings.Clone(word), "the same word appears twice")
			}
		}
		start, end, repeated = i, pos, same
	}
}

func isEnglishLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

// A quote can cross protected spans on the same line. Only line breaks
// matter in the gaps, so quotes in code, attributes and variables stay hidden.
type lineQuote struct {
	closer     rune
	start, end int
}

func (d *documentChecks) enterField(start int) func() {
	outer := d.repeatQuote
	d.repeatQuote = lineQuote{start: start}
	return func() { d.repeatQuote = outer }
}

func (q *lineQuote) begin(source string, offset, size int) {
	if q.closer != 0 && (offset < q.end || strings.ContainsAny(source[q.end:offset], "\r\n")) {
		q.closer = 0
	}
	q.end = offset + size
}

func (q *lineQuote) skip(span string, start int) int {
	if q.closer == 0 {
		return start
	}
	for i, r := range span[start:] {
		if r != '\n' && r != '\r' && r != q.closer {
			continue
		}
		end := start + i + utf8.RuneLen(r)
		if (r == '\'' || r == '’') && !prose.WordEnd(span, end) {
			continue
		}
		q.closer = 0
		return end
	}
	return len(span)
}

package typolice

import (
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

var quoteEnds = map[rune]rune{'"': '"', '\'': '\'', '“': '”', '‘': '’', '「': '」', '『': '』', '[': ']'}

func checkRepeatedWords(d *documentChecks, span string, offset int) {
	for line := range strings.SplitAfterSeq(span, "\n") {
		q := &d.repeatQuote
		if offset < q.end || strings.ContainsAny(d.source[q.end:offset], "\r\n") {
			d.flushRepeats()
		}
		q.end = offset + len(line)
		if (offset == q.start || d.source[offset-1] == '\n') && strings.HasPrefix(strings.TrimLeft(line, " \t"), ">") {
			q.closer = '\n'
		}
		if q.closer != '\n' {
			checkRepeatedLine(d, line, offset)
		}
		if strings.HasSuffix(line, "\n") {
			d.flushRepeats()
		}
		offset += len(line)
	}
}

func checkRepeatedLine(d *documentChecks, line string, offset int) {
	var start, end int
	var repeated bool
	q := &d.repeatQuote
	for pos := 0; pos < len(line); {
		i := pos
		if !isEnglishLetter(line[i]) {
			r, n := utf8.DecodeRuneInString(line[i:])
			pos += n
			switch {
			case r == '\r' || r == '\n':
				d.flushRepeats()
			case q.closer != 0:
				if r == q.closer && ((r != '\'' && r != '’') || prose.WordEnd(line, pos)) {
					q.closer = 0
					q.pending = nil
				}
			case (r == '\'' || r == '"') && !prose.WordStart(d.source, offset+i):
				// Apostrophe or measurement, e.g. don't or 2".
			default:
				q.closer = quoteEnds[r]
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
	pending    []review
}

func (d *documentChecks) enterField(start int) func() {
	outer := d.repeatQuote
	d.repeatQuote = lineQuote{start: start}
	return func() {
		d.flushRepeats()
		d.repeatQuote = outer
	}
}

// Only paired quotes suppress a finding. An unmatched mark (as in '90s)
// must not hide the remaining words on the line.
func (d *documentChecks) flushRepeats() {
	q := &d.repeatQuote
	d.extra = append(d.extra, q.pending...)
	q.pending = nil
	q.closer = 0
}

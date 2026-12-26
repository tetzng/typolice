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
			q.blocked = true
		}
		if !q.blocked {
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
			if r == '\r' || r == '\n' {
				d.flushRepeats()
			} else if quoteEnds[r] != 0 || len(q.open) > 0 {
				q.mark(r, d.source, offset+i, n)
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
	blocked    bool
	open       map[rune]int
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
	q.blocked = false
	clear(q.open)
}

// Track each quote type independently. An unpaired apostrophe must not
// prevent a later double-quoted phrase from getting its own boundaries.
func (q *lineQuote) mark(r rune, source string, at, size int) {
	if first, ok := q.open[r]; ok {
		if r != '\'' && r != '’' && r != '"' || prose.WordEnd(source, prose.MarkEnd(source, at, size)) {
			q.pending = q.pending[:first]
			delete(q.open, r)
			for mark, start := range q.open {
				if start > first {
					delete(q.open, mark)
				}
			}
			return
		}
	}
	closer := quoteEnds[r]
	if closer == 0 || (r == '\'' || r == '"') && !prose.WordStart(source, at) {
		return
	}
	if q.open == nil {
		q.open = make(map[rune]int)
	}
	q.open[closer] = len(q.pending)
}

package typolice

import (
	"strings"
	"unicode"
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
	first, _ := utf8.DecodeRuneInString(line)
	q.resolve(first)
	for pos := 0; pos < len(line); {
		i := pos
		if !isEnglishLetter(line[i]) {
			r, n := utf8.DecodeRuneInString(line[i:])
			pos += n
			if r == '\r' || r == '\n' {
				d.flushRepeats()
			} else if quoteEnds[r] != 0 || len(q.open[r]) > 0 {
				if i > 0 {
					q.previous, _ = utf8.DecodeLastRuneInString(line[:i])
				}
				q.mark = r
				if r == '\'' && abbreviatedDecade(d.source[prose.MarkEnd(d.source, offset+i, n):]) {
					q.mark = 0
				}
				if pos < len(line) {
					next, _ := utf8.DecodeRuneInString(line[pos:])
					q.resolve(next)
				}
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
	if q.mark == 0 {
		q.previous, _ = utf8.DecodeLastRuneInString(line)
	}
}

func isEnglishLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

// A quote can cross protected spans on the same line. Only line breaks
// matter in the gaps, so quotes in code, attributes and variables stay hidden.
type lineQuote struct {
	blocked        bool
	previous, mark rune
	open           map[rune][]int
	start, end     int
	pending        []review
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
	q.resolve(0)
	q.previous = 0
	d.extra = append(d.extra, q.pending...)
	q.pending = nil
	q.blocked = false
	clear(q.open)
}

// Track each quote type independently. An unpaired apostrophe must not
// prevent a later double-quoted phrase from getting its own boundaries.
func (q *lineQuote) resolve(after rune) {
	r := q.mark
	if r == 0 {
		return
	}
	before := q.previous
	q.previous, q.mark = r, 0
	if stack := q.open[r]; len(stack) != 0 && canCloseQuote(r, before, after) {
		top := len(stack) - 1
		q.pending = q.pending[:stack[top]]
		q.open[r] = stack[:top]
		for mark, starts := range q.open {
			// A closed pair also discards any unmatched inner range.
			for len(starts) != 0 && starts[len(starts)-1] > len(q.pending) {
				starts = starts[:len(starts)-1]
			}
			if len(starts) == 0 {
				delete(q.open, mark)
			} else {
				q.open[mark] = starts
			}
		}
		return
	}
	closer := quoteEnds[r]
	if closer == 0 || (r == '\'' || r == '"') && !prose.WordEnd(string(before), 0) {
		return
	}
	if q.open == nil {
		q.open = make(map[rune][]int)
	}
	starts := q.open[closer]
	if closer == r {
		starts = starts[:0]
	}
	q.open[closer] = append(starts, len(q.pending))
}

func canCloseQuote(r, before, after rune) bool {
	if r != '\'' && r != '’' && r != '"' {
		return true
	}
	if !prose.WordEnd(string(after), 0) {
		return false
	}
	// A straight mark after whitespace and before text opens a new
	// quotation, even if its first character is punctuation.
	return r == '’' || after == 0 || !unicode.IsSpace(before) || unicode.IsSpace(after)
}

func abbreviatedDecade(text string) bool {
	return len(text) >= 3 && '0' <= text[0] && text[0] <= '9' && text[1] == '0' &&
		(text[2] == 's' || text[2] == 'S') && prose.WordEnd(text, 3)
}

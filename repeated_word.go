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
	// A reference or an inline tag can split a word between two spans.
	if q.tail && !prose.WordEnd(line, 0) {
		q.pending = q.pending[:len(q.pending)-1]
	}
	q.tail = false
	q.resolve(line)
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
				q.mark, q.markAt = r, offset+i
				if r == '\'' && abbreviatedDecade(d.source[prose.MarkEnd(d.source, offset+i, n):]) {
					q.mark = 0
				}
				if pos < len(line) {
					q.resolve(line[pos:])
				}
			}
			continue
		}
		for pos < len(line) && isEnglishLetter(line[pos]) {
			pos++
		}
		if !prose.WordStart(line, i) || !prose.WordEnd(line, pos) || i == 0 && !prose.WordEnd(string(q.previous), 0) {
			continue
		}
		word := line[i:pos]
		same := word == line[start:end] && strings.Trim(line[end:i], " \t") == ""
		if same && !repeated {
			switch strings.ToLower(word) {
			case "had", "that", "very", "so", "no", "bye":
			default:
				count := len(q.pending)
				d.suggest(RuleRepeatedWord, offset+start, line[start:pos], strings.Clone(word), "the same word appears twice")
				q.tail = pos == len(line) && len(q.pending) > count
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
	quoteState[review]
	blocked, tail bool
	start, end    int
}

type quoteState[T any] struct {
	markAt         int
	previous, mark rune
	open           map[rune][]quoteStart
	pending        []T
}

// Opening marks can precede the same pending finding. Keep their
// source positions so closing an outer pair also ends its inner pairs.
type quoteStart struct {
	at, pending int
}

func (d *documentChecks) enterField(start int) func() {
	outer, usage, marks := d.repeatQuote, d.usageQuote, d.marks
	particles := d.particleQuote
	d.particleQuote = quoteState[review]{}
	d.marks = nil
	d.repeatQuote = lineQuote{start: start}
	d.usageQuote = usageSpan{}
	return func() {
		d.flushRepeats()
		d.flushUsage()
		d.flushParticles()
		d.particleQuote = particles
		if d.marks != nil {
			d.finishParagraph()
		}
		d.repeatQuote, d.usageQuote, d.marks = outer, usage, marks
	}
}

// Only paired quotes suppress a finding. An unmatched mark (as in '90s)
// must not hide the remaining words on the line.
func (d *documentChecks) flushRepeats() {
	q := &d.repeatQuote
	q.resolve("")
	q.previous = 0
	d.extra = append(d.extra, q.pending...)
	q.pending = nil
	q.blocked, q.tail = false, false
	clear(q.open)
}

// Track each quote type independently. An unpaired apostrophe must not
// prevent a later double-quoted phrase from getting its own boundaries.
func (q *lineQuote) resolve(after string) {
	q.quoteState.resolve(after, quoteEnds[q.mark])
}

func (q *quoteState[T]) resolve(after string, closer rune) {
	r := q.mark
	if r == 0 {
		return
	}
	before := q.previous
	q.previous, q.mark = r, 0
	if stack := q.open[r]; len(stack) != 0 && canCloseQuote(r, before, after) {
		top := len(stack) - 1
		first := stack[top]
		q.pending = q.pending[:first.pending]
		q.open[r] = stack[:top]
		for mark, starts := range q.open {
			// A closed pair also discards any unmatched inner range.
			for len(starts) != 0 && starts[len(starts)-1].at > first.at {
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
	if closer == 0 || (r == '\'' || r == '"') && !prose.WordEnd(string(before), 0) {
		return
	}
	if q.open == nil {
		q.open = make(map[rune][]quoteStart)
	}
	starts := q.open[closer]
	if closer == r {
		starts = starts[:0]
	}
	q.open[closer] = append(starts, quoteStart{q.markAt, len(q.pending)})
}

func canCloseQuote(r, before rune, after string) bool {
	if r != '\'' && r != '’' && r != '"' {
		return true
	}
	if !prose.WordEnd(after, 0) {
		return false
	}
	if r == '’' || after == "" || !unicode.IsSpace(before) {
		return true
	}
	next, n := utf8.DecodeRuneInString(after)
	if unicode.IsSpace(next) {
		return true
	}
	// Allow padding inside a quote followed by a sentence separator.
	// An ellipsis introducing the next phrase is not a separator.
	rest, _ := utf8.DecodeRuneInString(after[n:])
	return strings.ContainsRune(".,;:!?。、，．！？", next) && (n == len(after) || unicode.IsSpace(rest))
}

func abbreviatedDecade(text string) bool {
	return len(text) >= 3 && '0' <= text[0] && text[0] <= '9' && text[1] == '0' &&
		(text[2] == 's' || text[2] == 'S') && prose.WordEnd(text, 3)
}

package typolice

import (
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

var quoteEnds = map[rune]rune{'"': '"', '\'': '\'', '“': '”', '‘': '’', '「': '」', '『': '』', '[': ']'}

func checkRepeatedWords(d *documentChecks, span string, offset int) {
	for line := range strings.SplitAfterSeq(span, "\n") {
		if offset >= d.quotedUntil && strings.HasPrefix(strings.TrimLeft(line, " \t"), ">") {
			// Code and URLs can split a quoted line into multiple spans.
			quote, _, _ := strings.Cut(d.source[offset:], "\n")
			d.quotedUntil = offset + len(quote)
		}
		checkRepeatedLine(d, line, offset)
		offset += len(line)
	}
}

func checkRepeatedLine(d *documentChecks, line string, offset int) {
	var start, end int
	var repeated bool
	for pos := max(0, d.quotedUntil-offset); pos < len(line); {
		i := pos
		if !isEnglishLetter(line[i]) {
			r, n := utf8.DecodeRuneInString(line[i:])
			pos += n
			if closer := quoteEnds[r]; closer != 0 && (r != '\'' || prose.WordStart(line, i)) {
				d.quotedUntil = endOfQuote(d.source, offset+pos, closer)
				pos = d.quotedUntil - offset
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

func endOfQuote(source string, start int, closer rune) int {
	for i, r := range source[start:] {
		if r == '\n' || r == '\r' {
			return start + i
		}
		if r == closer {
			end := start + i + utf8.RuneLen(r)
			if (r == '\'' || r == '’') && !prose.WordEnd(source, end) {
				continue
			}
			return end
		}
	}
	return len(source)
}

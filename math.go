package typolice

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/tetzng/typolice/internal/prose"
)

// HTML labels and individual comments walk the same ranges with independent cursors.
func (d *documentChecks) mathSpans() [][2]int {
	if d.math != nil {
		return d.math
	}
	d.math = d.findMathSpans()
	if d.math == nil {
		d.math = [][2]int{}
	}
	return d.math
}

func (d *documentChecks) findMathSpans() [][2]int {
	source := d.source
	if !strings.ContainsAny(source, "$\\") && (d.scanSource == nil || d.message != nil || !strings.Contains(source, "&")) {
		return nil
	}
	var masked []byte
	var boundaries []int
	mask := func(i int) {
		if masked == nil {
			masked = []byte(source)
		}
		masked[i] = 0
	}
	var view prose.MathText
	pos := 0
	maskGap := func(end int) {
		for ; pos < end; pos++ {
			if source[pos] == '$' || source[pos] == '\\' {
				mask(pos)
			}
		}
	}
	boundary := func(at int) {
		at = view.Offset(at)
		if at > 0 && (len(boundaries) == 0 || at > boundaries[len(boundaries)-1]) {
			boundaries = append(boundaries, at)
		}
	}
	fieldStart := func(start int) func() {
		boundary(start)
		return func() { boundary(pos) }
	}
	reference := func(text string, offset int, field prose.Field) {
		if text == "\n\n" {
			boundary(offset)
		} else if field.End != 0 {
			maskGap(offset)
			view.Reference(source, offset, text)
			pos = prose.MarkEnd(source, offset, 1)
		}
	}
	scanner := new(prose.Matcher).WithMathDelimiters().WithSpan(func(span string, offset int, _ *prose.Message, field prose.Field) {
		if field.FenceBoundary > pos {
			boundary(field.FenceBoundary)
		}
		maskGap(offset)
		pos = offset + len(span)
	}, fieldStart, func() { boundary(pos) }, reference)
	switch {
	case d.message != nil:
		d.message.VisitText(scanner)
	case d.scanSource != nil:
		if _, _, err := d.scanSource(scanner, source); err != nil {
			return nil
		}
	default:
		scanner.ScanDocument(source)
	}
	maskGap(len(source))
	if masked != nil {
		source = string(masked)
	}
	source = view.Text(source)
	masked = nil
	slashes := 0
	for i := range len(source) {
		ch := source[i]
		if slashes%2 != 0 && (ch == '$' ||
			ch == '\\' && i+1 < len(source) && strings.ContainsRune("()[]", rune(source[i+1]))) {
			mask(i)
		}
		if ch == '\\' {
			slashes++
		} else {
			slashes = 0
		}
	}
	if masked != nil {
		source = string(masked)
	}
	var ranges [][2]int
	start := 0
	for _, end := range boundaries {
		ranges = appendMathSpans(ranges, source[start:end], start)
		start = end
	}
	ranges = appendMathSpans(ranges, source[start:], start)
	for i, span := range ranges {
		ranges[i][0] = view.Original(span[0])
		ranges[i][1] = view.Original(span[1])
	}
	return ranges
}

func appendMathSpans(spans [][2]int, text string, offset int) [][2]int {
	closers := map[string]string{"$$": "$$", `\(`: `\)`, `\[`: `\]`}
	for i := 0; i+1 < len(text); i++ {
		if text[i] != '$' && text[i] != '\\' {
			continue
		}
		var end int
		if text[i] == '$' && text[i+1] != '$' {
			n := strings.IndexAny(text[i+1:], "$\n")
			if n <= 0 || text[i+1+n] != '$' {
				continue
			}
			end = i + 1 + n + 1
			if !inlineMath(text, i, end) {
				continue
			}
		} else {
			open := text[i : i+2]
			closer, ok := closers[open]
			if !ok {
				continue
			}
			n := strings.Index(text[i+len(open):], closer)
			if n < 0 {
				// No later opener of this kind can close in this field.
				delete(closers, open)
				continue
			}
			end = i + len(open) + n + len(closer)
		}
		spans = append(spans, [2]int{offset + i, offset + end})
		i = end - 1
	}
	return spans
}

// Avoid consuming a price or the opening marker of another formula.
func inlineMath(text string, start, end int) bool {
	first, _ := utf8.DecodeRuneInString(text[start+1:])
	last, _ := utf8.DecodeLastRuneInString(text[:end-1])
	next, _ := utf8.DecodeRuneInString(text[end:])
	return !unicode.IsSpace(first) && !unicode.IsSpace(last) && next != '$' && !unicode.IsDigit(next)
}

func containsSpan[T []int | [2]int](spans *[]T, at int) bool {
	for len(*spans) > 0 && (*spans)[0][1] <= at {
		*spans = (*spans)[1:]
	}
	return len(*spans) > 0 && (*spans)[0][0] <= at
}

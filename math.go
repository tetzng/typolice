package typolice

import (
	"regexp"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

var mathSpan = regexp.MustCompile(`(?s)\$\$.*?\$\$|\$[^$\n]+\$|\\\(.*?\\\)|\\\[.*?\\\]`)

// HTML labels and individual comments walk the same ranges with independent cursors.
func (d *documentChecks) mathSpans() [][]int {
	if d.math != nil {
		return d.math
	}
	d.math = d.findMathSpans()
	if d.math == nil {
		d.math = [][]int{}
	}
	return d.math
}

func (d *documentChecks) findMathSpans() [][]int {
	source := d.source
	if !strings.ContainsAny(source, "$\\") {
		return nil
	}
	var masked []byte
	var boundaries []int
	mask := func(i int) {
		if masked == nil {
			masked = []byte(source)
		}
		masked[i] = ' '
	}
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
	if d.scanSource != nil || strings.ContainsAny(source, "\n`") || strings.Contains(source, "~~~") {
		pos := 0
		maskGap := func(end int) {
			for ; pos < end; pos++ {
				if source[pos] == '$' || source[pos] == '\\' {
					mask(pos)
				}
			}
		}
		boundary := func(at int) {
			if at > 0 && (len(boundaries) == 0 || at > boundaries[len(boundaries)-1]) {
				boundaries = append(boundaries, at)
			}
		}
		fieldStart := func(start int) func() {
			boundary(start)
			return func() { boundary(pos) }
		}
		reference := func(text string, offset int) {
			if text == "\n\n" {
				boundary(offset)
			}
		}
		scanner := new(prose.Matcher).WithMathDelimiters().WithSpan(func(span string, offset int, _ *prose.Message, field prose.Field) {
			if field.FenceBoundary > pos {
				boundary(field.FenceBoundary)
			}
			maskGap(offset)
			pos = offset + len(span)
		}, fieldStart, nil, reference)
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
	}
	if masked != nil {
		source = string(masked)
	}
	if len(boundaries) == 0 {
		return mathSpan.FindAllStringIndex(source, -1)
	}
	var ranges [][]int
	start := 0
	for _, end := range append(boundaries, len(source)) {
		for _, at := range mathSpan.FindAllStringIndex(source[start:end], -1) {
			at[0] += start
			at[1] += start
			ranges = append(ranges, at)
		}
		start = end
	}
	return ranges
}

func containsSpan(spans *[][]int, at int) bool {
	for len(*spans) > 0 && (*spans)[0][1] <= at {
		*spans = (*spans)[1:]
	}
	return len(*spans) > 0 && (*spans)[0][0] <= at
}

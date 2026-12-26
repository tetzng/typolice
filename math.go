package typolice

import (
	"regexp"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

var mathSpan = regexp.MustCompile(`(?s)\$\$.*?\$\$|\$[^$\n]+\$|\\\(.*?\\\)|\\\[.*?\\\]`)

func mathSpans(source string) [][]int {
	if !strings.ContainsAny(source, "$\\") {
		return nil
	}
	var masked []byte
	var fences []int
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
	if strings.ContainsRune(source, '`') || strings.Contains(source, "~~~") {
		// A literal backtick can appear inside math. Mask dollar signs in
		// protected Markdown, but keep the backslash forms that Markdown
		// also treats as escapes.
		pos := 0
		maskGap := func(end int) {
			for ; pos < end; pos++ {
				if source[pos] == '$' {
					mask(pos)
				}
			}
		}
		scanner := new(prose.Matcher).WithSpan(func(span string, offset int, _ *prose.Message, field prose.Field) {
			if field.FenceBoundary > pos {
				fences = append(fences, field.FenceBoundary)
			}
			maskGap(offset)
			pos = offset + len(span)
		}, nil, nil, nil)
		scanner.ScanDocument(source)
		maskGap(len(source))
	}
	if masked != nil {
		source = string(masked)
	}
	if len(fences) == 0 {
		return mathSpan.FindAllStringIndex(source, -1)
	}
	var ranges [][]int
	start := 0
	for _, end := range append(fences, len(source)) {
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

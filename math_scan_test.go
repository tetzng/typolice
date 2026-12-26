package typolice

import (
	"regexp"
	"strings"
	"testing"
)

var mathSpan = regexp.MustCompile(`(?s)\$\$.*?\$\$|\$[^$\n]+\$|\\\(.*?\\\)|\\\[.*?\\\]`)

func referenceMathSpans(spans [][]int, text string, offset int) [][]int {
	for i := 0; i < len(text); {
		match := mathSpan.FindStringIndex(text[i:])
		if match == nil {
			break
		}
		start, end := i+match[0], i+match[1]
		if text[start] == '$' && text[start+1] != '$' && !inlineMath(text, start, end) {
			i = start + 1
			continue
		}
		match[0], match[1] = offset+start, offset+end
		spans = append(spans, match)
		i = end
	}
	return spans
}

func FuzzMathSpans(f *testing.F) {
	for _, text := range []string{
		"$5 and $10", "$10 $x$", "$ y$", "$$x$", "$$$x$", "$$$$", "$$\nx$$$x$", "$a\nb$c$", "$$a$x$",
		`\(\[$x$\]\) $y$`, `\(\[x\]$$y$$`, "\\[あ\n\\]$\xff$",
		strings.Repeat(`\(\[`, 1024) + "$x$",
	} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		const offset = 7
		got := appendMathSpans(nil, text, offset)
		want := referenceMathSpans(nil, text, 0)
		if len(got) != len(want) {
			t.Fatalf("got %d math spans, want %d", len(got), len(want))
		}
		for i, pair := range want {
			if got[i] != [2]int{pair[0] + offset, pair[1] + offset} {
				t.Fatalf("span %d: got %v, want %v shifted by %d", i, got[i], pair, offset)
			}
		}
	})
}

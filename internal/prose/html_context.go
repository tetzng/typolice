package prose

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// HTMLContext supplies the text around a candidate across inline tags.
// It is built only for checks that need it, on their first candidate.
type HTMLContext struct {
	text string
	runs []textRun
}

type textRun struct {
	start, end int
	visible    int
}

func (c *HTMLContext) build(source string) {
	var text strings.Builder
	// Use the normal scanner so hidden content, explicit head tags and
	// independent image labels have exactly the same boundaries.
	m := Matcher{
		reference: func(mark string, _ int) { text.WriteString(mark) },
		resetHead: func() { text.Reset(); c.runs = nil },
		observeHTML: func(raw string, at int) {
			for len(raw) > 0 {
				part, _, found := strings.Cut(raw, "&")
				if len(part) > 0 {
					c.runs = append(c.runs, textRun{at, at + len(part), text.Len()})
					text.WriteString(part)
					raw = raw[len(part):]
					at += len(part)
				}
				if found {
					size := max(htmlText.referenceLength(raw), 1)
					text.WriteString(html.UnescapeString(raw[:size]))
					at += size
					raw = raw[size:]
				}
			}
		},
	}
	_, _, _ = m.ScanHTML(source)
	c.text = text.String()
}

// Around returns context only. A suggestion always uses original offsets.
func (c *HTMLContext) Around(source string, start, end int) (string, string) {
	if c.runs == nil {
		c.build(source)
	}
	i, ok := slices.BinarySearchFunc(c.runs, start, func(r textRun, pos int) int {
		switch {
		case r.end <= pos:
			return -1
		case r.start > pos:
			return 1
		default:
			return 0
		}
	})
	if !ok || end > c.runs[i].end {
		return "", ""
	}
	r := c.runs[i]
	return c.text[:r.visible+start-r.start], c.text[r.visible+end-r.start:]
}

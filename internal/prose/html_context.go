package prose

import (
	"slices"
	"strings"

	"golang.org/x/net/html"
)

// HTMLContext caches visible text for rules that need neighbors across tags.
// Image labels are independent fields, so only the current label is needed.
type HTMLContext struct {
	body, label *htmlIndex
	labelStart  int
}

type htmlIndex struct {
	text strings.Builder
	runs []textRun
}

type textRun struct {
	start, end int
	visible    int
}

func (c *htmlIndex) appendText(raw string, at int, context htmlContext) {
	for len(raw) > 0 {
		part := raw
		if context != htmlCDATA {
			part, _, _ = strings.Cut(raw, "&")
		}
		if len(part) > 0 {
			c.runs = append(c.runs, textRun{at, at + len(part), c.text.Len()})
			c.text.WriteString(part)
			raw = raw[len(part):]
			at += len(part)
		}
		if len(raw) > 0 {
			size := max(context.referenceLength(raw), 1)
			c.runs = append(c.runs, textRun{at, at + size, c.text.Len()})
			c.text.WriteString(html.UnescapeString(raw[:size]))
			at += size
			raw = raw[size:]
		}
	}
}

func (c *htmlIndex) build(source string) {
	// Reuse the scanner's visibility rules and field boundaries.
	m := Matcher{
		reference:   func(mark string, _ int, _ Field) { c.text.WriteString(mark) },
		resetHead:   func() { *c = htmlIndex{} },
		observeHTML: c.appendText,
	}
	_, _, _ = m.ScanHTML(source)
}

// Around returns neighboring text without changing original source offsets.
func (f Field) Around(source string, cache *HTMLContext, start, end int) (string, string) {
	var c *htmlIndex
	switch f.html {
	case htmlAttribute:
		if cache.label == nil || cache.labelStart != f.Start {
			cache.label = new(htmlIndex)
			cache.labelStart = f.Start
			cache.label.appendText(source[f.Start:f.End], f.Start, htmlAttribute)
		}
		c = cache.label
	case htmlText, htmlCDATA:
		if cache.body == nil {
			cache.body = new(htmlIndex)
			cache.body.build(source)
		}
		c = cache.body
	default:
		return source[f.Start:start], source[end:f.End]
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
	text := c.text.String()
	// A reference is a single source run whose decoded length can differ.
	if start == r.start && end == r.end && source[start] == '&' {
		return text[:r.visible], text[r.visible+len(html.UnescapeString(source[start:end])):]
	}
	return text[:r.visible+start-r.start], text[r.visible+end-r.start:]
}

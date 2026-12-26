package prose

import (
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// ScanJSON checks each string value independently. A colon after a string
// identifies an object key, even in nested arrays and objects.
func (m *Matcher) ScanJSON(source string) ([]Match, []Directive, error) {
	invalid := errors.New("invalid JSON source")
	if !utf8.ValidString(source) || !json.Valid([]byte(source)) {
		return nil, nil, invalid
	}
	dec := json.NewDecoder(strings.NewReader(source))
	dec.UseNumber()
	var hits []Match
	for {
		before := dec.InputOffset()
		token, err := dec.Token()
		if errors.Is(err, io.EOF) {
			return hits, nil, nil
		}
		if err != nil {
			return nil, nil, invalid
		}
		value, ok := token.(string)
		if !ok {
			continue
		}
		end := int(dec.InputOffset())
		quoted := strings.TrimLeft(source[before:end], " \t\r\n,:")
		raw := quoted[1 : len(quoted)-1]
		cursor := jsonCursor{raw: raw, value: value}
		var found []Match
		if !strings.HasPrefix(strings.TrimLeft(source[end:], " \t\r\n"), ":") {
			found = messageMatches(m.Scan(value), value)
		}
		start := end - len(raw) - 1
		for _, h := range found {
			left, right := cursor.original(h.Start), cursor.original(h.End)
			if left < 0 || right < 0 {
				continue
			}
			if raw[left:right] != value[h.Start:h.End] {
				h.decoded = value[h.Start:h.End]
			}
			h.Start, h.End = start+left, start+right
			hits = append(hits, h)
		}
		if cursor.original(len(value)) < 0 {
			return nil, nil, invalid
		}
	}
}

// Walk sorted match boundaries once, without allocating a map per escape.
type jsonCursor struct {
	raw, value  string
	offset, pos int
}

func (c *jsonCursor) original(pos int) int {
	if len(c.raw) == len(c.value) {
		return pos
	}
	for c.pos < pos {
		r, n := utf8.DecodeRuneInString(c.value[c.pos:])
		switch {
		case c.raw[c.offset] != '\\':
			c.offset += n
		case c.raw[c.offset+1] != 'u':
			c.offset += 2
		case r == utf8.RuneError && !strings.EqualFold(c.raw[c.offset+2:c.offset+6], "fffd"):
			// encoding/json substitutes U+FFFD for an unmatched surrogate.
			return -1
		case n == 4:
			c.offset += 12 // Two UTF-16 escapes encode a supplementary rune.
		default:
			c.offset += 6
		}
		c.pos += n
	}
	if c.pos > pos {
		return -1
	}
	return c.offset
}

var translationVariable = regexp.MustCompile(`\{[^{}]*\}|\$[\pL\pN_.]+|%\([^)]+\)|%<[^>]+>`)

// Filter after scanning so placeholders cannot split URLs or code spans.
func messageMatches(hits []Match, value string) []Match {
	kept := hits[:0]
	offset := 0
	for len(hits) > 0 {
		span := translationVariable.FindStringIndex(value[offset:])
		if span == nil {
			break
		}
		for len(hits) > 0 && hits[0].End <= offset+span[0] {
			kept = append(kept, hits[0])
			hits = hits[1:]
		}
		offset += span[1]
		for len(hits) > 0 && hits[0].Start < offset {
			hits = hits[1:]
		}
	}
	return append(kept, hits...)
}

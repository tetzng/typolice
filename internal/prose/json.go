package prose

import (
	"encoding/json"
	"errors"
	"io"
	"math"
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
		cursor := messageCursor{raw: raw, value: value, translation: true}
		start := end - len(raw) - 1
		if !strings.HasPrefix(strings.TrimLeft(source[end:], " \t\r\n"), ":") {
			hits = append(hits, m.scanMessage(&cursor, start)...)
		}
		if cursor.original(len(value)) < 0 {
			return nil, nil, invalid
		}
	}
}

func (m *Matcher) scanMessage(cursor *messageCursor, start int) []Match {
	matcher := m
	if m.visit != nil {
		matcher = m.forMessage(*cursor, start)
	}
	found := matcher.Scan(cursor.value)
	if cursor.translation {
		found = messageMatches(found, cursor.value)
	}
	hits := found[:0]
	for _, h := range found {
		left, right := cursor.original(h.Start), cursor.original(h.End)
		if left < 0 || right < 0 {
			continue
		}
		if cursor.raw[left:right] != cursor.value[h.Start:h.End] {
			h.decoded = cursor.value[h.Start:h.End]
		}
		h.Start, h.End = start+left, start+right
		hits = append(hits, h)
	}
	return hits
}

// Message maps decoded check offsets back to a JSON value or Go literal.
// Other formats pass nil and already use source offsets.
type Message struct {
	start            int
	cursor, previous messageCursor
}

// Text returns the decoded string whose offsets the checks receive.
func (msg *Message) Text() string { return msg.cursor.value }

// Original returns the byte offset in the input document.
func (msg *Message) Original(i int) int {
	if msg == nil {
		return i
	}
	if i < msg.cursor.pos {
		msg.cursor = msg.previous
		// A check can defer findings until a quote closes or the message ends.
		if i < msg.cursor.pos {
			msg.cursor.pos, msg.cursor.offset = 0, 0
		}
	}
	return msg.start + msg.cursor.original(i)
}

// End bounds the scope of a local definition.
func (msg *Message) End() int {
	if msg == nil {
		return math.MaxInt
	}
	return msg.start + len(msg.cursor.raw)
}

// VisitText repeats the decoded scan with the same placeholder exclusions.
func (msg *Message) VisitText(m *Matcher) {
	m.forMessage(msg.cursor, msg.start).Scan(msg.Text())
}

func (m *Matcher) forMessage(cursor messageCursor, start int) *Matcher {
	msg := &Message{start: start, cursor: cursor}
	var variables [][]int
	if cursor.translation {
		variables = translationVariable.FindAllStringIndex(cursor.value, -1)
		if m.mathDelimiters {
			mathVariables(cursor.value, variables)
		}
	}
	return m.WithSpan(func(span string, offset int, _ *Message, field Field) {
		// Most checks only revisit positions within this span.
		msg.previous = msg.cursor
		end := offset + len(span)
		for len(variables) > 0 && variables[0][0] < end {
			v := variables[0]
			if v[0] > offset {
				m.visit(cursor.value[offset:v[0]], offset, msg, field)
				msg.previous = msg.cursor
			}
			if v[1] > end {
				return
			}
			offset = max(offset, v[1])
			variables = variables[1:]
		}
		if offset < end {
			m.visit(cursor.value[offset:end], offset, msg, field)
		}
	}, nil, nil, nil)
}

// In "${name}", protect the leading dollar too. In "$x+1$", leave
// the opening marker visible when the next dollar can end the formula.
// A second variable, as in "$name and $other", cannot close it.
func mathVariables(text string, variables [][]int) {
	for i, v := range variables {
		if text[v[0]] == '{' && v[0] > 0 && text[v[0]-1] == '$' {
			v[0]--
		}
		// A double dollar delimits display math, including across newlines.
		if text[v[0]] == '$' && v[0] > 0 && text[v[0]-1] == '$' {
			v[0]++
			continue
		}
		if text[v[0]] != '$' || text[v[0]+1] == '{' {
			continue
		}
		stop := len(text)
		for _, next := range variables[i+1:] {
			if text[next[0]] == '$' {
				stop = next[0]
				break
			}
		}
		end := strings.IndexAny(text[v[1]:stop], "$\n")
		if end < 0 {
			continue
		}
		tail := text[v[1]+end:]
		if tail[0] == '$' && !strings.HasPrefix(tail, "${") && !strings.HasPrefix(tail, "$$") {
			v[0]++
		}
	}
}

// Walk sorted match boundaries once, without allocating a map per escape.
type messageCursor struct {
	raw, value  string
	offset, pos int
	translation bool
}

func (c *messageCursor) original(pos int) int {
	if len(c.raw) == len(c.value) {
		return pos
	}
	for c.pos < pos {
		r, n := utf8.DecodeRuneInString(c.value[c.pos:])
		switch {
		case c.raw[c.offset] != '\\':
			c.offset += n
		case c.raw[c.offset+1] == 'U':
			c.offset += 10
		case c.raw[c.offset+1] == 'x' || digit(c.raw[c.offset+1]):
			c.offset += 4
			n = 1 // Each Go hex or octal escape represents one byte.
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

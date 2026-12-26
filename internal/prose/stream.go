package prose

import "strings"

// Stream holds the unfinished Markdown paragraph and any open suppression
// range. Nested or unclosed ranges can invalidate an earlier suppression.
type Stream struct {
	fence        codeFence
	source       strings.Builder
	start, depth int
	hits         []Match
	directives   []Directive
}

// Push takes one line including its terminator, or the final fragment at EOF.
// It returns a complete block with block-relative matches and directives.
func (s *Stream) Push(m *Matcher, line string, eof bool) (string, []Match, []Directive) {
	kind := s.fence.line(m.comparison.Key(line))
	code := kind == codeLine || kind == fenceLine
	if code && s.source.Len() == 0 {
		return line, nil, nil
	}
	s.source.WriteString(line)
	if kind == proseLine && !eof {
		return "", nil, nil
	}
	end := s.source.Len()
	if code {
		end -= len(line)
	}
	if end > s.start {
		hits, directives := m.ScanDocument(s.source.String()[s.start:end])
		for _, h := range hits {
			h.Start += s.start
			h.End += s.start
			s.hits = append(s.hits, h)
		}
		for _, d := range directives {
			d.Start += s.start
			d.End += s.start
			s.directives = append(s.directives, d)
			switch d.Action {
			case StartRange:
				s.depth++
			case EndRange:
				s.depth = max(0, s.depth-1)
			}
		}
	}
	s.start = s.source.Len()
	if s.depth > 0 && !eof {
		return "", nil, nil
	}
	text, hits, directives := s.source.String(), s.hits, s.directives
	*s = Stream{fence: s.fence}
	return text, hits, directives
}

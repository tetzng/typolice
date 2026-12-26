package typolice

import (
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// SuppressionIssue identifies an invalid or unused directive by its one-based
// line number. Message never includes the author's reason.
type SuppressionIssue struct {
	Line    int
	Message string
}

func (c *document) suppress(text string, hits []prose.Match, directives []prose.Directive) ([]prose.Match, []SuppressionIssue) {
	if len(directives) == 0 {
		return hits, nil
	}
	var issues []SuppressionIssue
	line, offset := 1, 0
	out := hits[:0]
	for i := 0; i < len(directives); i++ {
		d := directives[i]
		line += strings.Count(text[offset:d.Start], "\n")
		offset = d.Start
		end := d.End
		switch d.Action {
		case prose.NextLine:
			next, _, _ := strings.Cut(text[d.End:], "\n")
			end += len(next)
		case prose.StartRange:
			closeAt := rangeEnd(directives, i)
			if closeAt != i+1 || closeAt == len(directives) || directives[closeAt].Rule != d.Rule {
				issues = append(issues, SuppressionIssue{line, "expected a matching ignore-end without nested directives"})
				i = closeAt
				continue
			}
			i = closeAt
			end = directives[i].Start
		default:
			issues = append(issues, SuppressionIssue{line, "unexpected suppression directive"})
			continue
		}
		if !RuleID(d.Rule).valid() {
			issues = append(issues, SuppressionIssue{line, "expected a rule ID and a nonblank reason"})
			continue
		}
		used := false
		for len(hits) > 0 && hits[0].Start < end {
			h := hits[0]
			hits = hits[1:]
			alias := c.aliasKey(text[h.Start:h.End])
			id := c.rules.ruleID(alias, h.Preferred, c.custom[alias])
			if r := c.reviewAt(h.Start); r != nil {
				id = r.id
			}
			if h.Start >= d.End && h.End <= end && id == RuleID(d.Rule) {
				used = true
				continue
			}
			out = append(out, h)
		}
		if !used {
			issues = append(issues, SuppressionIssue{line, "unused suppression"})
		}
	}
	return append(out, hits...), issues
}

// Consume a malformed block as a unit so an inner directive cannot hide findings.
func rangeEnd(directives []prose.Directive, start int) int {
	depth := 1
	for i := start + 1; i < len(directives); i++ {
		switch directives[i].Action {
		case prose.StartRange:
			depth++
		case prose.EndRange:
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return len(directives)
}

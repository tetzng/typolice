package prose

import "strings"

// Directive records a standalone comment outside code. Only keep its location
// and the requested scope and rule. An empty rule marks invalid syntax.
type Directive struct {
	Start, End   int
	Action, Rule string
}

// DirectivePrefix and the scope names define the directive syntax.
const (
	DirectivePrefix = "<!-- typolice:"
	NextLine        = "ignore-next-line"
	StartRange      = "ignore-start"
	EndRange        = "ignore-end"
)

// Read as part of inline scanning so multi-line code spans stay opaque.
func directive(text string, i int) (Directive, bool) {
	if !strings.HasPrefix(text[i:], DirectivePrefix) || !lineStart(text[:i]) {
		return Directive{}, false
	}
	line, _, _ := strings.Cut(text[i:], "\n")
	lineBody, tail, closed := strings.Cut(line[len(DirectivePrefix):], "-->")
	d := Directive{Start: i, End: min(i+len(line)+1, len(text))}
	if strings.TrimSpace(tail) != "" {
		d.End = i + len(line) - len(tail)
		return d, true
	}
	head, reason, hasReason := strings.Cut(lineBody, " -- ")
	action, rule, _ := strings.Cut(strings.TrimSpace(head), " ")
	d.Action = action
	if closed && (action == EndRange && !hasReason || action != EndRange && strings.TrimSpace(reason) != "") {
		d.Rule = strings.TrimSpace(rule)
	}
	return d, true
}

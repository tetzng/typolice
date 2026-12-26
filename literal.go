package typolice

import "slices"

// Each state represents an alias suffix read backward, byte by byte.
// The shorter link points to the next alias with the same start offset.
type literalNode struct {
	next    [256]*literalNode
	result  *CheckResult
	shorter *literalNode
}

func compileChecker(aws, general map[string][]string, overlays []map[string][]string) *Checker {
	root := new(literalNode)
	for _, dict := range append([]map[string][]string{aws, general}, overlays...) {
		for preferred, aliases := range dict {
			for _, alias := range aliases {
				root.insert(alias, preferred)
			}
		}
	}
	root.completeTransitions()
	return &Checker{matcher: root, custom: customAliases(overlays)}
}

func (root *literalNode) insert(alias, preferred string) {
	if alias == "" {
		return
	}
	n := root
	for i := len(alias) - 1; i >= 0; i-- {
		c := alias[i]
		if n.next[c] == nil {
			n.next[c] = new(literalNode)
		}
		n = n.next[c]
	}
	n.result = &CheckResult{Typo: alias, Preferred: preferred}
}

// Complete Aho-Corasick transitions breadth first so the fallback state's
// transitions are ready before a child needs them.
func (root *literalNode) completeTransitions() {
	type state struct{ node, fail *literalNode }
	queue := []state{{node: root}}
	for i := 0; i < len(queue); i++ {
		node, fail := queue[i].node, queue[i].fail
		for c, child := range &node.next {
			fallback := root
			if fail != nil {
				fallback = fail.next[c]
			}
			if child == nil {
				node.next[c] = fallback
				continue
			}
			if fallback.result != nil {
				child.shorter = fallback
			} else {
				child.shorter = fallback.shorter
			}
			queue = append(queue, state{child, fallback})
		}
	}
}

type occurrence struct {
	position int
	result   *CheckResult
}

func (c *Checker) occurrences(text string) []occurrence {
	if c.matcher == nil {
		c = builtInChecker()
	}
	var hits []occurrence
	n := c.matcher
	for i := len(text) - 1; i >= 0; i-- {
		n = n.next[text[i]]
		for match := n; match != nil; match = match.shorter {
			r := match.result
			if r != nil && !c.skip(r.Typo, r.Preferred) {
				hits = append(hits, occurrence{i, r})
			}
		}
	}
	// We saw later starts first, longest first at each start. Shorter
	// matches at the same start are prefixes, so reversing sorts ties too.
	slices.Reverse(hits)
	return hits
}

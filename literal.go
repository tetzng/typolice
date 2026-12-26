package typolice

import "slices"

// State zero is the root. Each row represents a suffix of an alias,
// read backward. Column zero is reserved for bytes outside the dictionary.
type literalIndex struct {
	column [256]int
	width  int
	next   []int
	states []literalState
}

type literalState struct {
	result  *CheckResult
	shorter int
}

// Keep only real edges until the number of distinct suffixes is known.
type trieNode struct {
	edges  []trieEdge
	result *CheckResult
}

type trieEdge struct {
	label byte
	child int
}

func compileChecker(aws, general map[string][]string, overlays []map[string][]string) *Checker {
	trie := []trieNode{{}}
	var maxAlias int
	for _, dict := range append([]map[string][]string{aws, general}, overlays...) {
		for preferred, aliases := range dict {
			for _, alias := range aliases {
				trie = insertAlias(trie, alias, preferred)
				maxAlias = max(maxAlias, len(alias))
			}
		}
	}
	return &Checker{matcher: compileIndex(trie), maxAlias: maxAlias, custom: customAliases(overlays)}
}

func insertAlias(trie []trieNode, alias, preferred string) []trieNode {
	if alias == "" {
		return trie
	}
	n := 0
	for i := len(alias) - 1; i >= 0; i-- {
		child := 0
		for _, e := range trie[n].edges {
			if e.label == alias[i] {
				child = e.child
				break
			}
		}
		if child == 0 {
			child = len(trie)
			trie[n].edges = append(trie[n].edges, trieEdge{alias[i], child})
			trie = append(trie, trieNode{})
		}
		n = child
	}
	trie[n].result = &CheckResult{Typo: alias, Preferred: preferred}
	return trie
}

func compileIndex(trie []trieNode) *literalIndex {
	idx := &literalIndex{width: 1, states: make([]literalState, len(trie))}
	for i, n := range trie {
		idx.states[i].result = n.result
		for _, e := range n.edges {
			if idx.column[e.label] == 0 {
				idx.column[e.label] = idx.width
				idx.width++
			}
		}
	}
	idx.next = make([]int, len(trie)*idx.width)

	// Build breadth first. Each row inherits the transitions of its
	// Aho-Corasick failure state, then replaces the edges present in the trie.
	type state struct{ node, fail int }
	queue := make([]state, 1, len(trie))
	for i := 0; i < len(queue); i++ {
		node, fail := queue[i].node, queue[i].fail
		row := idx.next[node*idx.width : (node+1)*idx.width]
		copy(row, idx.next[fail*idx.width:])
		for _, e := range trie[node].edges {
			col := idx.column[e.label]
			fallback := row[col]
			row[col] = e.child
			if trie[fallback].result != nil {
				idx.states[e.child].shorter = fallback
			} else {
				idx.states[e.child].shorter = idx.states[fallback].shorter
			}
			queue = append(queue, state{e.child, fallback})
		}
	}
	return idx
}

func (idx *literalIndex) advance(n int, b byte) int {
	col := idx.column[b]
	if col == 0 {
		return 0
	}
	return idx.next[n*idx.width+col]
}

type occurrence struct {
	position int
	result   *CheckResult
}

func (c *Checker) occurrences(text string) []occurrence {
	if c.matcher == nil {
		c = builtInChecker()
	}
	return c.literalHits(nil, []byte(text), len(text))
}

func (h occurrence) finding(offset int) Finding {
	start := offset + h.position
	return Finding{start, start + len(h.result.Typo), h.result.Typo, h.result.Preferred}
}

func (c *Checker) literalHits(hits []occurrence, text []byte, end int) []occurrence {
	idx := c.matcher
	n := 0
	for i := len(text) - 1; i >= end; i-- {
		n = idx.advance(n, text[i])
	}
	for i := end - 1; i >= 0; i-- {
		n = idx.advance(n, text[i])
		for match := n; match != 0; match = idx.states[match].shorter {
			r := idx.states[match].result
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

package matchbench

import (
	"cmp"
	"regexp"
	"slices"
	"strings"

	"github.com/tetzng/typolice"
)

type scan func(string) []typolice.Finding

type occurrence struct {
	start int
	rule  *typolice.CheckResult
}

func findings(hits []occurrence) []typolice.Finding {
	out := make([]typolice.Finding, len(hits))
	for i, h := range hits {
		out[i] = typolice.Finding{Start: h.start, End: h.start + len(h.rule.Typo), Typo: h.rule.Typo, Preferred: h.rule.Preferred}
	}
	return out
}

type node struct {
	next         [256]*node
	rule         *typolice.CheckResult
	fail, output *node
}

func tree(rules []typolice.CheckResult, backward bool) *node {
	root := new(node)
	for i, r := range rules {
		n := root
		for j := 0; j < len(r.Typo); j++ {
			k := j
			if backward {
				k = len(r.Typo) - 1 - j
			}
			c := r.Typo[k]
			if n.next[c] == nil {
				n.next[c] = new(node)
			}
			n = n.next[c]
		}
		n.rule = &rules[i]
	}
	return root
}

func trie(rules []typolice.CheckResult) scan {
	root := tree(rules, false)
	return func(text string) []typolice.Finding {
		var out []occurrence
		for i := 0; i < len(text); i++ {
			n := root
			for j := i; j < len(text); j++ {
				n = n.next[text[j]]
				if n == nil {
					break
				}
				if n.rule != nil {
					out = append(out, occurrence{i, n.rule})
				}
			}
		}
		return findings(out)
	}
}

func positional(rules []typolice.CheckResult) scan {
	root := tree(rules, true)
	queue := []*node{root}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for c, child := range &n.next {
			fallback := root
			if n != root {
				fallback = n.fail.next[c]
			}
			if child == nil {
				n.next[c] = fallback
				continue
			}
			child.fail = fallback
			child.output = child.fail
			if child.output.rule == nil {
				child.output = child.fail.output
			}
			queue = append(queue, child)
		}
	}
	return func(text string) []typolice.Finding {
		var out []occurrence
		n := root
		for i := len(text) - 1; i >= 0; i-- {
			n = n.next[text[i]]
			for it := n; it != nil; it = it.output {
				if it.rule != nil {
					out = append(out, occurrence{i, it.rule})
				}
			}
		}
		slices.Reverse(out)
		return findings(out)
	}
}

func words(rules []typolice.CheckResult) scan {
	index := make(map[string][]*typolice.CheckResult)
	var lengths [256][]int
	for i, r := range rules {
		word, _, _ := strings.Cut(r.Typo, " ")
		if word == "" {
			word = " "
		}
		index[word] = append(index[word], &rules[i])
		c := word[0]
		if !slices.Contains(lengths[c], len(word)) {
			lengths[c] = append(lengths[c], len(word))
		}
	}
	for _, sizes := range lengths {
		slices.Sort(sizes)
	}
	return func(text string) []typolice.Finding {
		var out []occurrence
		for i := 0; i < len(text); i++ {
			for _, size := range lengths[text[i]] {
				if size > len(text)-i {
					break
				}
				for _, r := range index[text[i:i+size]] {
					if strings.HasPrefix(text[i:], r.Typo) {
						out = append(out, occurrence{i, r})
					}
				}
			}
		}
		return findings(out)
	}
}

func limitedRegex(rules []typolice.CheckResult) scan {
	patterns := make(map[*regexp.Regexp]typolice.CheckResult)
	var rest []typolice.CheckResult
	for _, r := range rules {
		switch r.Typo {
		case "Chat GPT", "AWS S3", "Nest.js":
			patterns[regexp.MustCompile(regexp.QuoteMeta(r.Typo))] = r
		default:
			rest = append(rest, r)
		}
	}
	other := trie(rest)
	return func(text string) []typolice.Finding {
		out := other(text)
		before := len(out)
		for re, r := range patterns {
			for i := 0; i < len(text); {
				pos := re.FindStringIndex(text[i:])
				if pos == nil {
					break
				}
				i += pos[0]
				out = append(out, typolice.Finding{Start: i, End: i + len(r.Typo), Typo: r.Typo, Preferred: r.Preferred})
				i++
			}
		}
		if len(out) > before {
			slices.SortFunc(out, func(a, b typolice.Finding) int {
				return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.Typo, b.Typo))
			})
		}
		return out
	}
}

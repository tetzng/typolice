package typolice

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// ValidateOverlays checks the final alias mappings for chains and cycles.
// Later overlays take precedence. Each alias must occur only once per overlay.
// Errors identify preferred keys in sorted order without quoting dictionary text.
func ValidateOverlays(overlays ...map[string][]string) error {
	return validateDictionaries(append([]map[string][]string{baseAWSVariants, baseFormatVariants}, overlays...), nil, nil)
}

// ValidateProseOverlays also checks preferred forms that match a full built-in prose alias.
func ValidateProseOverlays(overlays ...map[string][]string) error {
	return validateDictionaries(append([]map[string][]string{baseAWSVariants, baseFormatVariants}, overlays...), nil, builtInProse())
}

func validateDictionaries(dictionaries []map[string][]string, rules *projectRules, matcher *prose.Matcher) error {
	resolved := make(map[string]*rule)
	var order []string
	for file, dict := range dictionaries {
		for key, preferred := range slices.Sorted(maps.Keys(dict)) {
			for i, alias := range dict[preferred] {
				r := &rule{preferred: preferred, file: file, key: key + 1, alias: i + 1}
				if prev := resolved[alias]; prev == nil {
					order = append(order, alias)
				} else if prev.file == file {
					return fmt.Errorf("duplicate alias: %s and %s", prev, r)
				}
				resolved[alias] = r
			}
		}
	}

	if matcher != nil {
		addProseRules(resolved, matcher)
	}
	comparing := rules != nil && (rules.comparison.FoldWidth || rules.comparison.NFC || len(rules.normalized) > 0)
	if rules != nil {
		// An allowance exempts one source spelling, not every spelling that
		// shares its key. Check it on the incoming edge below.
		for alias, r := range resolved {
			key, normalized := rules.comparisonKey(alias)
			active := *rules
			if normalized {
				active.allow = nil
			}
			if active.suppression(alias, key, r.preferred, r.file >= 2) != "" {
				delete(resolved, alias)
			}
		}
	}

	for _, r := range resolved {
		r.next = resolved[r.preferred]
		if comparing {
			key, _ := rules.comparisonKey(r.preferred)
			if target := resolved[key]; target != nil {
				r.next = target
			}
			// A normalized alias can equal its own preferred spelling.
			if r.next != nil && (r.next.preferred == r.preferred || rules.suppression(r.preferred, key, r.next.preferred, r.next.file >= 2) != "") {
				r.next = nil
			}
		}
	}

	var chain *rule
	for _, alias := range order {
		start := resolved[alias]
		if start == nil || start.visitedBy != nil || start.next == nil {
			continue
		}
		if chain == nil {
			chain = start
		}
		for r := start; r != nil; r = r.next {
			if r.visitedBy == start {
				path := []string{r.String()}
				for next := r.next; next != r; next = next.next {
					path = append(path, next.String())
				}
				return fmt.Errorf("dictionary cycle: %s -> %s", strings.Join(path, " -> "), r)
			}
			if r.visitedBy != nil {
				break
			}
			r.visitedBy = start
		}
	}
	if chain != nil {
		return fmt.Errorf("dictionary chain: %s -> %s", chain, chain.next)
	}
	return nil
}

// Keep incoming chains from active built-ins, but drop literal aliases that
// the required spaces exclude from prose (such as VSCode).
func (p Project) activeVariants(dict map[string][]string, matcher *prose.Matcher) map[string][]string {
	out := maps.Clone(dict)
	for name := range p.RequiredSpaces {
		if aliases, ok := dict[name]; ok {
			out[name] = slices.DeleteFunc(slices.Clone(aliases), func(alias string) bool {
				return proseTarget(matcher, alias) != name
			})
		}
	}
	return out
}

func proseTarget(matcher *prose.Matcher, alias string) string {
	hits := matcher.Scan(alias)
	if len(hits) == 1 && hits[0].Start == 0 && hits[0].End == len(alias) {
		return hits[0].Preferred
	}
	return ""
}

const proseRule = -1

func addProseRules(resolved map[string]*rule, matcher *prose.Matcher) {
	names := make(map[string]struct{})
	for _, r := range resolved {
		if r.file >= 2 && resolved[r.preferred] == nil {
			names[r.preferred] = struct{}{}
		}
	}
	for name := range names {
		if target := proseTarget(matcher, name); target != "" {
			resolved[name] = &rule{preferred: target, file: proseRule}
		}
	}
}

type rule struct {
	preferred        string
	file, key, alias int
	visitedBy, next  *rule
}

func (r *rule) String() string {
	var source string
	switch r.file {
	case proseRule:
		return "built-in prose rule"
	case 0:
		source = "data/aws_service_names.json"
	case 1:
		source = "data/format_variants.json"
	default:
		source = fmt.Sprintf("dictionary %d", r.file-1)
	}
	return fmt.Sprintf("%s, sorted key %d, alias %d", source, r.key, r.alias)
}

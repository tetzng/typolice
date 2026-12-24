package typolice

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ValidateOverlays checks the final alias mappings for chains and cycles.
// Later overlays take precedence. Each alias must occur only once per overlay.
// Errors identify preferred keys in sorted order without quoting dictionary text.
func ValidateOverlays(overlays ...map[string][]string) error {
	dictionaries := append([]map[string][]string{baseAWSVariants, baseFormatVariants}, overlays...)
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

	var chain *rule
	for _, alias := range order {
		start := resolved[alias]
		if start.visitedBy != nil || resolved[start.preferred] == nil {
			continue
		}
		if chain == nil {
			chain = start
		}
		for r := start; r != nil; r = resolved[r.preferred] {
			if r.visitedBy == start {
				path := []string{r.String()}
				for next := resolved[r.preferred]; next != r; next = resolved[next.preferred] {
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
		return fmt.Errorf("dictionary chain: %s -> %s", chain, resolved[chain.preferred])
	}
	return nil
}

type rule struct {
	preferred        string
	file, key, alias int
	visitedBy        *rule
}

func (r *rule) String() string {
	var source string
	switch r.file {
	case 0:
		source = "data/aws_service_names.json"
	case 1:
		source = "data/format_variants.json"
	default:
		source = fmt.Sprintf("dictionary %d", r.file-1)
	}
	return fmt.Sprintf("%s, sorted key %d, alias %d", source, r.key, r.alias)
}

package typolice

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// Project selects built-ins and project-specific rules. The zero value
// keeps the default built-ins. Allow maps each exact alias to its preferred form.
// Rules assigns "off", "review", or "high" to individual rule IDs.
type Project struct {
	SkipGeneral, SkipAWS bool
	FoldWidth, NFC       bool             // Compare fullwidth ASCII letters and digits or canonical equivalents in prose.
	CheckGlyphs          bool             // Review invisible and lookalike characters in built-in prose names.
	AllowTabs            bool             // Treat tabs inside built-in prose names as spaces for review only.
	RequiredSpaces       map[string][]int // One-based spaces to require in each preferred prose name.
	Glossary             string           // Optional "developer" glossary in prose mode.
	AsOf                 string           // Document date (YYYY-MM-DD) for Glossary. Defaults to the bundled snapshot.
	Dictionaries         []map[string][]string
	Normalize            map[string][]string // Per preferred custom name, compare aliases with "nfc", "fold-width", or both in prose.
	JAUsage              map[string][]string // Exact examples for the optional ja-usage prose check.
	Allow                map[string]string
	Rules                map[RuleID]string
}

type projectRules struct {
	allow      map[string]string
	levels     map[RuleID]string
	explicit   map[string]bool
	comparison prose.Comparison
	normalized map[prose.Comparison]map[string]bool
	usage      map[string][]string
}

// NewChecker validates and snapshots the project. Explicit dictionaries
// override project dictionaries and exemptions for matching aliases.
func (p Project) NewChecker(proseMode bool, explicit ...map[string][]string) (*Checker, error) {
	for id, level := range p.Rules {
		if !id.valid() {
			return nil, errors.New("unknown rule ID")
		}
		if level != "off" && level != string(HighConfidence) && level != string(NeedsReview) {
			return nil, errors.New("expected rule level off, review, or high")
		}
	}
	if (p.Glossary != "" || p.AsOf != "") && (!proseMode || p.Glossary != "developer") {
		return nil, errors.New("use --glossary developer and optional --as-of with --prose")
	}
	if p.CheckGlyphs && !proseMode {
		return nil, errors.New("glyph checks require prose mode")
	}
	if !proseMode && (p.AllowTabs || len(p.RequiredSpaces) > 0) {
		return nil, errors.New("allowTabs and requiredSpaces require prose mode")
	}
	comparison := prose.Comparison{FoldWidth: p.FoldWidth, NFC: p.NFC, CheckGlyphs: p.CheckGlyphs, AllowTabs: p.AllowTabs}
	overlays := explicit
	comparing := p.FoldWidth || p.NFC || len(p.Normalize) > 0
	if len(p.Dictionaries) > 0 || comparing {
		overlays = slices.Concat(p.Dictionaries, explicit)
	}
	var policies map[string]prose.Comparison
	var normalized map[prose.Comparison]map[string]bool
	if comparing {
		if len(p.Normalize) > 0 && (!proseMode || p.FoldWidth || p.NFC) {
			return nil, errors.New("normalize requires --prose without --nfc or --fold-width")
		}
		if !proseMode {
			return nil, errors.New("width folding and NFC require prose mode")
		}
		var err error
		policies, err = p.aliasPolicies(overlays)
		if err != nil {
			return nil, err
		}
		normalized, err = normalizeAliases(overlays, comparison, policies)
		if err != nil {
			return nil, err
		}
	}
	var rules *projectRules
	if len(policies) > 0 || len(p.Allow) > 0 || len(p.Rules) > 0 || len(p.JAUsage) > 0 || comparison != (prose.Comparison{}) {
		rules = &projectRules{
			allow: maps.Clone(p.Allow), levels: maps.Clone(p.Rules),
			explicit: customAliases(overlays[len(p.Dictionaries):]), comparison: comparison, normalized: normalized,
		}
	}
	aws, general := baseAWSVariants, baseFormatVariants
	if p.SkipAWS {
		aws = nil
	}
	if p.SkipGeneral {
		general = nil
	}
	var m *prose.Matcher
	if proseMode {
		if p.SkipAWS || p.SkipGeneral || p.Glossary != "" || len(p.RequiredSpaces) > 0 {
			var err error
			m, err = p.compileProse()
			if err != nil {
				return nil, err
			}
		} else {
			m = builtInProse()
		}
		if comparison != (prose.Comparison{}) {
			m = m.WithComparison(comparison)
		}
	}
	if len(p.RequiredSpaces) > 0 && (len(overlays) > 0 || len(p.JAUsage) > 0) {
		aws = p.activeVariants(aws, m)
		general = p.activeVariants(general, m)
	}
	if len(overlays) > 0 {
		dicts := append([]map[string][]string{aws, general}, overlays...)
		if err := validateDictionaries(dicts, rules, m); err != nil {
			return nil, err
		}
	}
	if len(p.JAUsage) > 0 {
		if err := validateDictionaries([]map[string][]string{aws, general, p.JAUsage}, nil, m); err != nil {
			return nil, err
		}
		rules.usage = make(map[string][]string, len(p.JAUsage))
		for name, examples := range p.JAUsage {
			if strings.TrimSpace(name) == "" || len(examples) == 0 {
				return nil, errors.New("jaUsage requires a preferred form and examples")
			}
			for _, example := range examples {
				if !strings.ContainsFunc(example, japanese) || example == "下さい" || example == "ください" {
					return nil, errors.New("jaUsage requires a Japanese example with context")
				}
			}
			rules.usage[name] = slices.Clone(examples)
		}
	}
	if proseMode {
		if len(overlays) > 0 {
			m = m.WithNormalizedOverlays(policies, overlays...)
		}
		return &Checker{prose: m, custom: customAliases(overlays), rules: rules}, nil
	}
	if rules == nil && !p.SkipAWS && !p.SkipGeneral {
		return NewChecker(overlays...), nil
	}
	c := compileChecker(aws, general, overlays)
	c.rules = rules
	return c, nil
}

func (r *projectRules) suppression(alias, key, preferred string, custom bool) string {
	if r == nil || r.explicit[key] {
		return ""
	}
	if r.allow[alias] == preferred {
		return "project allow"
	}
	if r.levels[r.ruleID(key, preferred, custom)] == "off" {
		return "rule off"
	}
	return ""
}

func (p Project) aliasPolicies(overlays []map[string][]string) (map[string]prose.Comparison, error) {
	policies := make(map[string]prose.Comparison, len(p.Normalize))
	for _, name := range slices.Sorted(maps.Keys(p.Normalize)) {
		if strings.TrimSpace(name) == "" || !slices.ContainsFunc(overlays, func(dict map[string][]string) bool { return len(dict[name]) > 0 }) {
			return nil, errors.New("normalize expects a preferred name from a custom dictionary")
		}
		c, err := prose.ParseNormalization(p.Normalize[name])
		if err != nil {
			return nil, err
		}
		policies[name] = c
	}
	return policies, nil
}

func normalizeAliases(overlays []map[string][]string, global prose.Comparison, policies map[string]prose.Comparison) (map[prose.Comparison]map[string]bool, error) {
	var groups map[prose.Comparison]map[string]bool
	if len(policies) > 0 {
		groups = make(map[prose.Comparison]map[string]bool)
	}
	for i, dict := range overlays {
		keys := make(map[string][]string, len(dict))
		for name, aliases := range dict {
			c := global
			if groups != nil {
				c = policies[name]
				if groups[c] == nil {
					groups[c] = make(map[string]bool)
				}
			}
			for _, alias := range aliases {
				if alias == name {
					return nil, errors.New("dictionary cycle: alias matches its preferred form")
				}
				key := c.Key(alias)
				keys[name] = append(keys[name], key)
				if groups != nil {
					groups[c][key] = true
				}
			}
		}
		overlays[i] = keys
	}
	if err := validateComparisons(groups); err != nil {
		return nil, err
	}
	delete(groups, prose.Comparison{})
	return groups, nil
}

func (r *projectRules) comparisonKey(alias string) (key string, normalized bool) {
	if r == nil {
		return alias, false
	}
	for comparison, keys := range r.normalized {
		if key := comparison.Key(alias); keys[key] {
			return key, true
		}
	}
	return r.comparison.Key(alias), r.comparison.NFC || r.comparison.FoldWidth
}

// Reject ambiguous keys across different policies. Compare each pair under
// their combined options, leaving unrelated literal spellings distinct.
func validateComparisons(groups map[prose.Comparison]map[string]bool) error {
	modes := slices.Collect(maps.Keys(groups))
	for i, a := range modes {
		for _, b := range modes[:i] {
			both := prose.Comparison{FoldWidth: a.FoldWidth || b.FoldWidth, NFC: a.NFC || b.NFC}
			keys := make(map[string]bool, len(groups[a]))
			for alias := range groups[a] {
				keys[both.Key(alias)] = true
			}
			for alias := range groups[b] {
				if keys[both.Key(alias)] {
					return errors.New("conflicting custom aliases with different normalize settings")
				}
			}
		}
	}
	return nil
}

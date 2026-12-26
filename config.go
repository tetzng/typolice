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
	JAUsage              map[string][]string // Exact examples for the optional ja-usage prose check.
	Allow                map[string]string
	Rules                map[RuleID]string
}

type projectRules struct {
	allow      map[string]string
	levels     map[RuleID]string
	explicit   map[string]bool
	comparison prose.Comparison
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
	if len(p.Dictionaries) > 0 || p.FoldWidth || p.NFC {
		overlays = slices.Concat(p.Dictionaries, explicit)
	}
	if p.FoldWidth || p.NFC {
		if !proseMode {
			return nil, errors.New("width folding and NFC require prose mode")
		}
		for i, dict := range overlays {
			keys := make(map[string][]string, len(dict))
			for preferred, aliases := range dict {
				for _, alias := range aliases {
					if alias == preferred {
						return nil, errors.New("dictionary cycle: alias matches its preferred form")
					}
					keys[preferred] = append(keys[preferred], comparison.Key(alias))
				}
			}
			overlays[i] = keys
		}
	}
	var rules *projectRules
	if len(p.Allow) > 0 || len(p.Rules) > 0 || len(p.JAUsage) > 0 || comparison != (prose.Comparison{}) {
		rules = &projectRules{
			allow: maps.Clone(p.Allow), levels: maps.Clone(p.Rules),
			explicit: customAliases(overlays[len(p.Dictionaries):]), comparison: comparison,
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
			m = m.WithOverlays(overlays...)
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

package typolice

import (
	"errors"
	"maps"
	"slices"

	"github.com/tetzng/typolice/internal/prose"
)

// Project selects built-ins and project-specific rules. The zero value
// keeps all built-ins. Allow maps each exact alias to its preferred form.
// Rules assigns "off", "review", or "high" to individual rule IDs.
type Project struct {
	SkipGeneral, SkipAWS bool
	Dictionaries         []map[string][]string
	Allow                map[string]string
	Rules                map[RuleID]string
}

type projectRules struct {
	allow    map[string]string
	levels   map[RuleID]string
	explicit map[string]bool
}

// NewChecker validates and snapshots the project. Explicit dictionaries
// override project dictionaries and exemptions for their exact aliases.
func (p Project) NewChecker(proseMode bool, explicit ...map[string][]string) (*Checker, error) {
	for id, level := range p.Rules {
		switch id {
		case RuleSpelling, RuleAWSPrefix, RuleAbbreviation, RuleRename, RuleAmbiguous, RuleCustom:
		default:
			return nil, errors.New("unknown rule ID")
		}
		if level != "off" && level != string(HighConfidence) && level != string(NeedsReview) {
			return nil, errors.New("expected rule level off, review, or high")
		}
	}
	rules := &projectRules{maps.Clone(p.Allow), maps.Clone(p.Rules), customAliases(explicit)}
	overlays := slices.Concat(p.Dictionaries, explicit)
	aws, general := baseAWSVariants, baseFormatVariants
	if p.SkipAWS {
		aws = nil
	}
	if p.SkipGeneral {
		general = nil
	}
	dicts := append([]map[string][]string{aws, general}, overlays...)
	var m *prose.Matcher
	if proseMode {
		if p.SkipAWS || p.SkipGeneral {
			m = compileProse(p.SkipAWS, p.SkipGeneral)
		} else {
			m = builtInProse()
		}
	}
	if len(overlays) > 0 {
		if err := validateDictionaries(dicts, rules, m); err != nil {
			return nil, err
		}
	}
	if proseMode {
		return &Checker{prose: m.WithOverlays(overlays...), custom: customAliases(overlays), rules: rules}, nil
	}
	c := compileChecker(aws, general, overlays)
	c.rules = rules
	return c, nil
}

func (r *projectRules) skip(alias, preferred string, custom bool) bool {
	if r == nil || r.explicit[alias] {
		return false
	}
	if r.allow[alias] == preferred {
		return true
	}
	return r.levels[ruleID(alias, preferred, custom)] == "off"
}

package typolice

import (
	"slices"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// RuleID identifies the rule independently of its human-readable reason.
type RuleID string

// Rule IDs stay the same across spelling variants and input modes.
const (
	RuleSpelling     RuleID = "spelling"
	RuleAWSPrefix    RuleID = "aws-prefix"
	RuleAbbreviation RuleID = "abbreviation"
	RuleRename       RuleID = "rename"
	RuleAmbiguous    RuleID = "ambiguous"
	RuleCustom       RuleID = "custom"
)

// Confidence distinguishes likely errors from suggestions that need review.
type Confidence string

// Suggestions that need review are never eligible for automatic fixes.
const (
	HighConfidence Confidence = "high"
	NeedsReview    Confidence = "review"
)

// Diagnostic explains one finding. SafeToFix marks high-confidence built-in
// corrections in prose mode. Literal matches can overlap or split identifiers.
type Diagnostic struct {
	Finding
	RuleID     RuleID
	Confidence Confidence
	SafeToFix  bool
	Reason     string
}

// WithoutAbbreviations returns a checker that accepts built-in abbreviations
// such as GCP. Explicit custom aliases still take precedence.
func (c *Checker) WithoutAbbreviations() *Checker {
	if c.matcher == nil && c.prose == nil {
		c = builtInChecker()
	}
	out := *c
	out.skipAbbreviations = true
	return &out
}

func (c *Checker) abbreviation(alias string) bool {
	return alias == "GCP" && !c.custom[alias]
}

func (c *Checker) proseMatches(text string) []prose.Match {
	hits := c.prose.Scan(text)
	if c.skipAbbreviations {
		hits = slices.DeleteFunc(hits, func(h prose.Match) bool {
			return c.abbreviation(text[h.Start:h.End])
		})
	}
	return hits
}

func customAliases(overlays []map[string][]string) map[string]bool {
	if len(overlays) == 0 {
		return nil
	}
	custom := make(map[string]bool)
	for _, overlay := range overlays {
		for _, aliases := range overlay {
			for _, alias := range aliases {
				custom[alias] = true
			}
		}
	}
	return custom
}

// Diagnostics returns one explanation per finding, in the same order as Findings.
func (c *Checker) Diagnostics(text string) []Diagnostic {
	findings := c.Findings(text)
	out := make([]Diagnostic, len(findings))
	for i, f := range findings {
		id, confidence, reason := c.explain(f)
		out[i] = Diagnostic{
			Finding: f, RuleID: id, Confidence: confidence, Reason: reason,
			SafeToFix: c.prose != nil && confidence == HighConfidence,
		}
	}
	return out
}

func (c *Checker) explain(f Finding) (RuleID, Confidence, string) {
	switch {
	case c.custom[f.Typo]:
		return RuleCustom, NeedsReview, "custom dictionary entry"
	case c.abbreviation(f.Typo):
		return RuleAbbreviation, NeedsReview, "expand the abbreviation if your style guide requires it"
	case f.Typo == "Google Cloud Platform":
		return RuleRename, NeedsReview, "keep the former name in historical references"
	case f.Preferred == "OpenAI" && strings.ContainsAny(f.Typo, " \u00a0\u3000"):
		return RuleAmbiguous, NeedsReview, "check whether this refers to the company"
	}
	prefix, service, _ := strings.Cut(f.Preferred, " ")
	if (prefix == "Amazon" || prefix == "AWS") &&
		!strings.EqualFold(f.Typo[:min(len(f.Typo), len(prefix))], prefix) {
		return RuleAWSPrefix, HighConfidence, service + " uses the " + prefix + " prefix"
	}
	return RuleSpelling, HighConfidence, spellingReason(f.Typo, f.Preferred)
}

func spellingReason(raw, preferred string) string {
	if strings.EqualFold(raw, preferred) {
		return "letter case"
	}
	a := strings.Join(strings.Fields(raw), "")
	b := strings.Join(strings.Fields(preferred), "")
	if !strings.EqualFold(a, b) {
		return "dictionary spelling"
	}
	spacing := "spacing"
	switch {
	case len(b) == len(preferred):
		spacing = "extra space"
	case len(a) == len(raw):
		spacing = "missing space"
	}
	if a != b {
		return "letter case and " + spacing
	}
	return spacing
}

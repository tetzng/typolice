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
	RuleSpelling          RuleID = "spelling"
	RuleAWSPrefix         RuleID = "aws-prefix"
	RuleAbbreviation      RuleID = "abbreviation"
	RuleRename            RuleID = "rename"
	RuleAmbiguous         RuleID = "ambiguous"
	RuleCustom            RuleID = "custom"
	RuleGlyph             RuleID = "glyph"
	RuleNearSpelling      RuleID = "near-spelling"
	RuleAcronym           RuleID = "acronym"
	RuleAcronymRedundancy RuleID = "acronym-redundancy"
	RuleConsistency       RuleID = "consistency"
	RuleKatakana          RuleID = "katakana"
	RuleRepeatedWord      RuleID = "repeated-word"
	RuleProtocol          RuleID = "protocol"
	RuleReleaseVersion    RuleID = "release-version"
	RuleUnitCase          RuleID = "unit-case"
	RuleUnitSpace         RuleID = "unit-space"
	RuleUnitCompact       RuleID = "unit-compact"
	RuleJASpace           RuleID = "ja-space"
	RuleJACompact         RuleID = "ja-compact"
	RuleJAPunctuation     RuleID = "ja-punctuation"
	RuleJAUsage           RuleID = "ja-usage"
	RuleJAParticle        RuleID = "ja-particle"
	RuleCounterSpace      RuleID = "counter-space"
	RuleCounterCompact    RuleID = "counter-compact"

	RuleJAPunctuationStyle RuleID = "ja-punctuation-style"
	RuleBrackets           RuleID = "brackets"
)

func (id RuleID) valid() bool {
	switch id {
	case RuleSpelling, RuleAWSPrefix, RuleAbbreviation, RuleRename, RuleAmbiguous, RuleCustom, RuleGlyph, RuleAcronymRedundancy:
		return true
	}
	return spanChecks[id] != nil
}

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

func (c *Checker) aliasKey(alias string) string {
	key, _ := c.rules.comparisonKey(alias)
	return key
}

func (c *Checker) acceptsAbbreviation(alias string) bool {
	return c.skipAbbreviations && alias == "GCP" && !c.custom[alias]
}

func (c *Checker) skip(alias, preferred string) bool {
	if !c.skipAbbreviations && c.rules == nil {
		return false
	}
	return c.acceptsAbbreviation(alias) || c.rules.suppression(alias, alias, preferred, c.custom[alias]) != ""
}

const utf8BOM = "\ufeff"

func (doc *document) proseMatches(text string) ([]prose.Match, []SuppressionIssue, error) {
	c := doc.Checker
	bomLen := 0
	if c.scanSource == nil && strings.HasPrefix(text, utf8BOM) {
		bomLen = len(utf8BOM)
		text = text[bomLen:]
	}
	m := c.proseMatcher()
	var checks *documentChecks
	if len(c.checks) > 0 {
		checks = &documentChecks{Checker: c, source: text}
		m = m.WithSpan(checks.visit, checks.enterField, checks.resetHead, checks.htmlReference)
	}
	var hits []prose.Match
	var directives []prose.Directive
	if c.scanSource == nil {
		hits, directives = m.ScanDocument(text)
	} else {
		var err error
		hits, directives, err = c.scanSource(m, text)
		if err != nil {
			return nil, nil, err
		}
	}
	hits = c.filterAbbreviations(text, hits)
	if checks != nil {
		hits, doc.reviews = checks.merge(text, hits)
	}
	hits, issues := doc.suppress(text, hits, directives)
	if bomLen != 0 {
		for i := range hits {
			hits[i].Start += bomLen
			hits[i].End += bomLen
		}
		for i := range doc.reviews {
			doc.reviews[i].Start += bomLen
			doc.reviews[i].End += bomLen
		}
	}
	return hits, issues, nil
}

func (c *Checker) proseMatcher() *prose.Matcher {
	m := c.prose
	if c.rules != nil {
		m = m.WithFilter(func(alias, key, preferred string, literal bool) bool {
			if !literal && len(c.rules.normalized) > 0 {
				key = c.aliasKey(alias)
			}
			if c.acceptsAbbreviation(key) {
				return false
			}
			custom := c.custom[key]
			return !literal && custom || c.rules.suppression(alias, key, preferred, custom) != ""
		})
	}
	return m
}

func (c *Checker) filterAbbreviations(text string, hits []prose.Match) []prose.Match {
	if c.skipAbbreviations {
		hits = slices.DeleteFunc(hits, func(h prose.Match) bool {
			return c.acceptsAbbreviation(c.aliasKey(h.Alias(text)))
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

// InspectAlias reports the dictionary correction that spans the entire alias.
// It ignores input formats and optional document checks. A missing match,
// including a disabled dictionary or protected text, returns zero values.
// A suppressed match returns its finding and rule ID with a nonempty reason
// and is never safe to fix. An active match returns the diagnostic and "".
func (c *Checker) InspectAlias(alias string) (Diagnostic, string) {
	// Reuse the compiled dictionaries before project exemptions can expose
	// a shorter match in place of the whole alias.
	probe := *c
	probe.scanSource, probe.checks = nil, nil
	probe.skipAbbreviations = false
	probe.rules = nil
	for _, f := range probe.Findings(alias) {
		if f.Start != 0 || f.End != len(alias) {
			continue
		}
		key := c.aliasKey(alias)
		custom := c.custom[key]
		reason := c.rules.suppression(alias, key, f.Preferred, custom)
		if c.acceptsAbbreviation(key) {
			reason = "abbreviations disabled"
		}
		if reason != "" {
			return Diagnostic{Finding: f, RuleID: c.rules.ruleID(key, f.Preferred, custom)}, reason
		}
		var review string
		if c.prose != nil {
			line, _, _ := strings.Cut(alias, "\n")
			review = prose.ReviewReason(line)
		}
		return c.diagnose(f, alias, review), ""
	}
	return Diagnostic{}, ""
}

// Diagnostics returns one explanation per finding, in the same order as Findings.
func (c *Checker) Diagnostics(text string) []Diagnostic {
	out, _ := c.CheckDocument(text)
	return out
}

// CheckDocument returns diagnostics and any invalid or unused prose directives.
// Use [Checker.CheckSource] to distinguish invalid input from a clean document.
func (c *Checker) CheckDocument(text string) ([]Diagnostic, []SuppressionIssue) {
	out, issues, _ := c.CheckSource(text)
	return out, issues
}

// CheckSource checks a complete document and reports structured input errors.
// No partial diagnostics are returned when Go or JSON parsing fails.
// To stop at the first failure from a reader or a callback, use [Checker.Scan].
func (c *Checker) CheckSource(text string) ([]Diagnostic, []SuppressionIssue, error) {
	if c.prose == nil {
		findings := c.Findings(text)
		out := make([]Diagnostic, len(findings))
		for i, f := range findings {
			out[i] = c.diagnose(f, f.Typo, "")
		}
		return out, nil, nil
	}
	doc := document{Checker: c}
	hits, issues, err := doc.proseMatches(text)
	return doc.diagnostics(text, hits, true), issues, err
}

func (doc *document) diagnostics(text string, hits []prose.Match, first bool) []Diagnostic {
	c := doc.Checker
	out := make([]Diagnostic, len(hits))
	var lineEnd int
	var review string
	for i, h := range hits {
		f := proseFinding(text, h)
		if r := doc.reviewAt(f.Start); r != nil {
			out[i] = Diagnostic{Finding: f, RuleID: r.id, Confidence: NeedsReview, Reason: r.reason}
			continue
		}
		if c.scanSource == nil && f.Start >= lineEnd {
			start := lineEnd + strings.LastIndexByte(text[lineEnd:f.Start], '\n') + 1
			line, _, _ := strings.Cut(text[start:], "\n")
			lineEnd = start + len(line) + 1
			if first && start == 0 {
				line = strings.TrimPrefix(line, utf8BOM)
			}
			review = prose.ReviewReason(line)
		}
		out[i] = c.diagnose(f, h.Alias(text), review)
	}
	return out
}

func (c *Checker) diagnose(f Finding, alias, review string) Diagnostic {
	key := c.aliasKey(alias)
	id := c.rules.ruleID(key, f.Preferred, c.custom[key])
	if c.rules != nil && c.rules.comparison.AllowTabs && strings.Contains(alias, "\t") {
		return Diagnostic{Finding: f, RuleID: id, Confidence: NeedsReview, Reason: "preserve tabs"}
	}
	if id == RuleGlyph {
		return Diagnostic{
			Finding: f, RuleID: id, Confidence: NeedsReview,
			Reason: c.rules.comparison.GlyphReason(alias, f.Typo, f.Preferred),
		}
	}
	if id == RuleSpelling && prose.ReviewToolName(f.Preferred) {
		return Diagnostic{Finding: f, RuleID: id, Confidence: NeedsReview, Reason: "check the tool name in context"}
	}
	if (id == RuleSpelling || id == RuleAWSPrefix) && f.Preferred == "Amazon WorkSpaces Secure Browser" {
		plain := strings.TrimRight(key, "*")
		if strings.HasSuffix(plain, "e") || strings.HasSuffix(plain, "E") {
			return Diagnostic{Finding: f, RuleID: id, Confidence: NeedsReview, Reason: "previous dictionary spelling"}
		}
	}
	confidence, reason := explain(id, key, f.Preferred)
	if c.prose != nil {
		switch {
		case key != alias:
			confidence, reason = NeedsReview, "Unicode spelling"
		case id != RuleCustom && strings.Contains(alias, "*"):
			confidence, reason = NeedsReview, "preserve Markdown emphasis"
		case review != "":
			confidence, reason = NeedsReview, review
		}
	}
	safe := c.prose != nil && c.scanSource == nil && confidence == HighConfidence
	if c.rules != nil && !c.rules.explicit[key] {
		if level := c.rules.levels[id]; level != "" {
			confidence = Confidence(level)
		}
	}
	return Diagnostic{
		Finding: f, RuleID: id, Confidence: confidence, Reason: reason,
		SafeToFix: safe && confidence == HighConfidence,
	}
}

func (r *projectRules) ruleID(alias, preferred string, custom bool) RuleID {
	if custom {
		return RuleCustom
	}
	if r != nil && r.comparison.CheckGlyphs {
		if _, kind := prose.Glyph(alias, preferred); kind != "" {
			return RuleGlyph
		}
	}
	switch {
	case alias == "GCP":
		return RuleAbbreviation
	case alias == "Google Cloud Platform":
		return RuleRename
	case preferred == "OpenAI" && strings.ContainsAny(alias, " \t\u00a0\u3000"):
		return RuleAmbiguous
	}
	prefix, _, _ := strings.Cut(preferred, " ")
	if prefix == "Amazon" || prefix == "AWS" {
		alias = strings.ReplaceAll(alias, "*", "")
		if !strings.EqualFold(alias[:min(len(alias), len(prefix))], prefix) {
			return RuleAWSPrefix
		}
	}
	return RuleSpelling
}

func explain(id RuleID, alias, preferred string) (Confidence, string) {
	switch id {
	case RuleSpelling:
		if preferred == "MySQL" && alias == "mysql" ||
			preferred == "Docker Compose" && strings.Join(strings.Fields(alias), " ") == "docker compose" {
			return NeedsReview, "keep lowercase in commands"
		}
	case RuleCustom:
		return NeedsReview, "custom dictionary entry"
	case RuleAbbreviation:
		return NeedsReview, "expand the abbreviation if your style guide requires it"
	case RuleRename:
		return NeedsReview, "keep the former name in historical references"
	case RuleAmbiguous:
		return NeedsReview, "check whether this refers to the company"
	case RuleAWSPrefix:
		prefix, service, _ := strings.Cut(preferred, " ")
		return HighConfidence, service + " uses the " + prefix + " prefix"
	}
	return HighConfidence, spellingReason(alias, preferred)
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

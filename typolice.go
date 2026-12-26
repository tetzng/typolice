// Package typolice finds spelling variants and suggests their preferred forms.
package typolice

import (
	_ "embed"
	"errors"
	"strings"
	"sync"

	"github.com/tetzng/typolice/internal/dictionary"
	"github.com/tetzng/typolice/internal/prose"
)

//go:embed data/format_variants.json
var formatVariantsJSON []byte

//go:embed data/aws_service_names.json
var awsServiceNamesJSON []byte

var (
	baseFormatVariants map[string][]string
	baseAWSVariants    map[string][]string
)

func init() {
	baseFormatVariants = mustLoadMap("data/format_variants.json", formatVariantsJSON)
	baseAWSVariants = mustLoadMap("data/aws_service_names.json", awsServiceNamesJSON)
}

// Run checks literal spellings in the built-in dictionaries. It returns
// each occurrence in source order, including repeated and overlapping matches.
// Use [NewProseChecker] for word boundaries and flexible case and spacing.
func Run(text string) []CheckResult {
	return RunWithOverlays(text)
}

// RunWithOverlays checks text with additional dictionaries mapping preferred
// forms to variants. Later dictionaries override earlier ones for each variant.
func RunWithOverlays(text string, overlays ...map[string][]string) []CheckResult {
	return NewChecker(overlays...).Check(text)
}

// CheckResult pairs one occurrence of a spelling variant with its preferred form.
// Reviews without a specific replacement leave Preferred empty.
type CheckResult struct {
	Typo      string
	Preferred string
}

// Finding describes one spelling variant in the original text. Start and End
// are zero-based byte offsets. End is exclusive, so text[Start:End] equals Typo.
// Reviews without a specific replacement leave Preferred empty.
type Finding struct {
	Start     int
	End       int
	Typo      string
	Preferred string
}

// Checker checks text against a fixed set of dictionaries. Its zero value uses
// the built-in dictionaries. Multiple goroutines may use a Checker concurrently.
type Checker struct {
	matcher           *literalIndex
	maxAlias          int
	prose             *prose.Matcher
	scanSource        func(*prose.Matcher, string) ([]prose.Match, []prose.Directive, error)
	custom            map[string]bool
	skipAbbreviations bool
	rules             *projectRules
	checks            []RuleID
	near              map[string]string
	katakanaNames     map[string]bool
	usage             *prose.Matcher
	particleNames     *prose.Matcher
}

var builtInChecker = sync.OnceValue(func() *Checker { return compileChecker(baseAWSVariants, baseFormatVariants, nil) })

// NewChecker snapshots the supplied overlays on top of the built-in dictionaries.
// Later overlays take precedence for each variant.
func NewChecker(overlays ...map[string][]string) *Checker {
	if len(overlays) == 0 {
		return &Checker{}
	}
	return compileChecker(baseAWSVariants, baseFormatVariants, overlays)
}

//go:embed data/preferred.json
var preferredJSON []byte

var builtInProse = sync.OnceValue(func() *prose.Matcher {
	m, err := (Project{}).compileProse()
	if err != nil {
		panic(err)
	}
	return m
})

func (p Project) compileProse() (*prose.Matcher, error) {
	names, err := prose.DecodeNames(preferredJSON)
	if err != nil {
		return nil, err
	}
	if p.SkipAWS {
		names.Services = nil
	}
	if p.SkipGeneral {
		names.General = nil
	}
	if p.Glossary != "" {
		extra, err := prose.DeveloperNames(p.AsOf)
		if err != nil {
			return nil, err
		}
		names.General = append(names.General, extra...)
	}
	return prose.NewWithRequiredSpaces(names, p.RequiredSpaces)
}

// NewProseChecker matches built-in names at word boundaries with flexible ASCII
// case and spacing. It keeps the longest match at the first available position.
// Overlays match literal substrings. Later overlays win ties on the same range.
func NewProseChecker(overlays ...map[string][]string) *Checker {
	m := builtInProse()
	if len(overlays) > 0 {
		m = m.WithOverlays(overlays...)
	}
	return &Checker{prose: m, custom: customAliases(overlays)}
}

// WithFormat returns a prose checker for the specified input format.
// HTML ("html") checks text and alternative labels at their source offsets.
// Go checks comments ("go") or string literals ("go-strings") separately.
// "line-comments" checks comments starting with "// " in Go-tokenized fragments.
// JSON ("json") checks translation string values.
// [Checker.CheckSource], [Checker.Scan] and [Checker.ScanLocated] return
// parse errors. The convenience methods that omit errors return no findings
// on parse or tokenization errors.
// Structured inputs never qualify for automatic fixes.
func (c *Checker) WithFormat(format string) (*Checker, error) {
	if c.prose == nil {
		return nil, errors.New("input formats require prose mode")
	}
	out := *c
	switch format {
	case "go":
		out.scanSource = (*prose.Matcher).ScanGo
	case "line-comments":
		out.scanSource = (*prose.Matcher).ScanLineComments
	case "go-strings":
		out.scanSource = (*prose.Matcher).ScanGoStrings
	case "json":
		out.scanSource = (*prose.Matcher).ScanJSON
	case "html":
		out.scanSource = (*prose.Matcher).ScanHTML
	default:
		return nil, errors.New("unknown input format")
	}
	return &out, nil
}

// Check reports spelling variants in the order they appear in text.
func (c *Checker) Check(text string) []CheckResult {
	if c.prose != nil {
		doc := document{Checker: c}
		hits, _, _ := doc.proseMatches(text)
		results := make([]CheckResult, len(hits))
		for i, h := range hits {
			results[i] = CheckResult{strings.Clone(text[h.Start:h.End]), h.Preferred}
		}
		return results
	}
	occurrences := c.occurrences(text)
	results := make([]CheckResult, len(occurrences))
	for i, occ := range occurrences {
		results[i] = *occ.result
	}
	return results
}

// Findings reports the same matches as Check with their byte ranges in text.
// The default mode includes overlaps and sorts by start offset, then by typo.
// Prose mode returns non-overlapping matches in reading order.
func (c *Checker) Findings(text string) []Finding {
	if c.prose != nil {
		doc := document{Checker: c}
		hits, _, _ := doc.proseMatches(text)
		findings := make([]Finding, len(hits))
		for i, h := range hits {
			findings[i] = proseFinding(text, h)
		}
		return findings
	}
	occurrences := c.occurrences(text)
	findings := make([]Finding, len(occurrences))
	for i, occ := range occurrences {
		findings[i] = occ.finding(0)
	}
	return findings
}

func proseFinding(text string, h prose.Match) Finding {
	return Finding{h.Start, h.End, strings.Clone(text[h.Start:h.End]), h.Preferred}
}

func mustLoadMap(name string, data []byte) map[string][]string {
	m, err := dictionary.Decode(data)
	if err != nil {
		panic("typolice: failed to load " + name + ": " + err.Error())
	}
	return m
}

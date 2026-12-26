// Package typolice finds spelling variants and suggests their preferred forms.
package typolice

import (
	_ "embed"
	"sort"
	"strings"
	"sync"

	"github.com/cloudflare/ahocorasick"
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

// Run checks text against the built-in dictionaries.
func Run(text string) []CheckResult {
	return RunWithOverlays(text)
}

// RunWithOverlays checks text with additional dictionaries mapping preferred
// forms to variants. Later dictionaries override earlier ones for each variant.
func RunWithOverlays(text string, overlays ...map[string][]string) []CheckResult {
	return NewChecker(overlays...).Check(text)
}

// CheckResult pairs one occurrence of a spelling variant with its preferred form.
type CheckResult struct {
	Typo      string
	Preferred string
}

// Finding describes one spelling variant in the original text. Start and End
// are zero-based byte offsets. End is exclusive, so text[Start:End] equals Typo.
type Finding struct {
	Start     int
	End       int
	Typo      string
	Preferred string
}

// Checker checks text against a fixed set of dictionaries. Its zero value uses
// the built-in dictionaries. Multiple goroutines may use a Checker concurrently.
type Checker struct {
	matcher           *ahocorasick.Matcher
	corrections       []CheckResult
	prose             *prose.Matcher
	custom            map[string]bool
	skipAbbreviations bool
	rules             *projectRules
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

var builtInProse = sync.OnceValue(func() *prose.Matcher { return compileProse(false, false) })

func compileProse(skipAWS, skipGeneral bool) *prose.Matcher {
	names, err := prose.DecodeNames(preferredJSON)
	if err != nil {
		panic(err)
	}
	if skipAWS {
		names.Services = nil
	}
	if skipGeneral {
		names.General = nil
	}
	m, err := prose.New(names)
	if err != nil {
		panic(err)
	}
	return m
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

func compileChecker(aws, general map[string][]string, overlays []map[string][]string) *Checker {
	dictionaries := append([]map[string][]string{aws, general}, overlays...)
	index := make(map[string]int)
	var patterns []string
	var corrections []CheckResult
	for _, dict := range dictionaries {
		for preferred, typos := range dict {
			for _, typo := range typos {
				if i, seen := index[typo]; seen {
					corrections[i].Preferred = preferred
					continue
				}
				index[typo] = len(patterns)
				patterns = append(patterns, typo)
				corrections = append(corrections, CheckResult{Typo: typo, Preferred: preferred})
			}
		}
	}
	return &Checker{matcher: ahocorasick.NewStringMatcher(patterns), corrections: corrections, custom: customAliases(overlays)}
}

// Check reports spelling variants in the order they appear in text.
func (c *Checker) Check(text string) []CheckResult {
	if c.prose != nil {
		hits, _ := c.proseMatches(text)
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
	findings, _ := c.findings(text)
	return findings
}

func (c *Checker) findings(text string) ([]Finding, []SuppressionIssue) {
	if c.prose != nil {
		hits, issues := c.proseMatches(text)
		findings := make([]Finding, len(hits))
		for i, h := range hits {
			findings[i] = Finding{h.Start, h.End, strings.Clone(text[h.Start:h.End]), h.Preferred}
		}
		return findings, issues
	}
	occurrences := c.occurrences(text)
	findings := make([]Finding, len(occurrences))
	for i, occ := range occurrences {
		findings[i] = Finding{
			Start:     occ.position,
			End:       occ.position + len(occ.result.Typo),
			Typo:      occ.result.Typo,
			Preferred: occ.result.Preferred,
		}
	}
	return findings, nil
}

type occurrence struct {
	position int
	result   *CheckResult
}

func (c *Checker) occurrences(text string) []occurrence {
	if c.matcher == nil {
		c = builtInChecker()
	}
	matches := c.matcher.MatchThreadSafe([]byte(text))

	var occurrences []occurrence
	for _, matchIdx := range matches {
		correction := &c.corrections[matchIdx]
		if c.skip(correction.Typo, correction.Preferred) {
			continue
		}
		for _, pos := range findAllOccurrences(text, correction.Typo) {
			occurrences = append(occurrences, occurrence{
				position: pos,
				result:   correction,
			})
		}
	}

	sort.SliceStable(occurrences, func(i, j int) bool {
		if occurrences[i].position == occurrences[j].position {
			return occurrences[i].result.Typo < occurrences[j].result.Typo
		}

		return occurrences[i].position < occurrences[j].position
	})

	return occurrences
}

func mustLoadMap(name string, data []byte) map[string][]string {
	m, err := dictionary.Decode(data)
	if err != nil {
		panic("typolice: failed to load " + name + ": " + err.Error())
	}
	return m
}

func findAllOccurrences(text, substr string) []int {
	if substr == "" {
		return nil
	}

	var positions []int
	searchStart := 0
	for {
		idx := strings.Index(text[searchStart:], substr)
		if idx == -1 {
			break
		}

		actualIdx := searchStart + idx
		positions = append(positions, actualIdx)
		searchStart = actualIdx + 1
	}

	return positions
}

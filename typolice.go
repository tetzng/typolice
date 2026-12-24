// Package typolice finds spelling variants and suggests their preferred forms.
package typolice

import (
	_ "embed"
	"encoding/json"
	"sort"
	"strings"

	"github.com/cloudflare/ahocorasick"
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
	dictionaries := make([]map[string][]string, 0, 2+len(overlays))
	dictionaries = append(dictionaries, baseAWSVariants, baseFormatVariants)
	dictionaries = append(dictionaries, overlays...)

	return reportPreferredCorrections(dictionaries, text)
}

// CheckResult pairs one occurrence of a spelling variant with its preferred form.
type CheckResult struct {
	Typo      string
	Preferred string
}

func reportPreferredCorrections(dictionaries []map[string][]string, text string) []CheckResult {
	typosToPreferred := make(map[string]string)
	var invalidPatterns []string

	for _, dict := range dictionaries {
		for preferred, typos := range dict {
			for _, t := range typos {
				if _, seen := typosToPreferred[t]; !seen {
					invalidPatterns = append(invalidPatterns, t)
				}
				typosToPreferred[t] = preferred
			}
		}
	}

	matcher := ahocorasick.NewStringMatcher(invalidPatterns)
	matches := matcher.Match([]byte(text))

	type occurrence struct {
		position int
		result   CheckResult
	}

	var occurrences []occurrence
	for _, matchIdx := range matches {
		typo := invalidPatterns[matchIdx]
		preferred := typosToPreferred[typo]
		for _, pos := range findAllOccurrences(text, typo) {
			occurrences = append(occurrences, occurrence{
				position: pos,
				result:   CheckResult{Typo: typo, Preferred: preferred},
			})
		}
	}

	sort.SliceStable(occurrences, func(i, j int) bool {
		if occurrences[i].position == occurrences[j].position {
			return occurrences[i].result.Typo < occurrences[j].result.Typo
		}

		return occurrences[i].position < occurrences[j].position
	})

	results := make([]CheckResult, 0, len(occurrences))
	for _, occ := range occurrences {
		results = append(results, occ.result)
	}

	return results
}

func mustLoadMap(name string, data []byte) map[string][]string {
	var m map[string][]string
	if err := json.Unmarshal(data, &m); err != nil {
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

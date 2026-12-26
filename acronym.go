package typolice

import (
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/tetzng/typolice/internal/prose"
)

var expansions = map[string]string{
	"Amazon Simple Storage Service":     "S3",
	"Amazon Simple Queue Service":       "SQS",
	"Google Cloud Platform":             "GCP",
	"Application Programming Interface": "API",
	"Personal Identification Number":    "PIN",
}

var acronymPattern = sync.OnceValue(func() *regexp.Regexp {
	names := slices.Sorted(maps.Keys(expansions))
	for i, name := range names {
		names[i] = regexp.QuoteMeta(name)
	}
	return regexp.MustCompile(`\b(?:(` + strings.Join(names, "|") + `)[ \t]+\(([A-Z][A-Z0-9]+)\)|API[ \t]+interface\b|PIN[ \t]+number\b)`)
})

func checkAcronyms(d *documentChecks, span string, offset int) {
	for _, loc := range acronymPattern().FindAllStringSubmatchIndex(span, -1) {
		if !prose.WordStart(span, loc[0]) {
			continue
		}
		if loc[2] < 0 {
			if !prose.WordEnd(span, loc[1]) {
				continue
			}
			raw := span[loc[0]:loc[1]]
			word := raw[:strings.IndexAny(raw, " \t")]
			d.suggest(RuleAcronymRedundancy, offset+loc[0], raw, word, "the last word repeats part of the acronym")
			continue
		}
		name := span[loc[2]:loc[3]]
		want := expansions[name]
		got := span[loc[4]:loc[5]]
		start := offset + loc[4]
		if got != want {
			d.suggest(RuleAcronym, start, got, want, name+" is abbreviated as "+want)
			continue
		}
		d.defined = append(d.defined, definition{want, d.message.Original(start), d.message.End()})
	}
}

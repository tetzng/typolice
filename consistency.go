package typolice

import (
	"fmt"
	"regexp"

	"github.com/tetzng/typolice/internal/prose"
)

type termPair struct{ first, second string }
type termRange struct{ start, end int }
type spacedTerm struct {
	pair termPair
	at   termRange
}
type termUses struct {
	locations []termRange
	joined    int
}

// A capitalized word can stand alone, start a pair or contain both parts.
// The second part can also be an acronym, as in OpenAI.
var termWord = regexp.MustCompile(`\b(?:([A-Z][a-z]+)([A-Z][a-z]+|[A-Z]+)?|[A-Z]+)\b`)

func checkConsistency(d *documentChecks, span string, offset int) {
	if d.rules != nil && d.rules.levels[RuleConsistency] == "off" {
		return
	}
	var previous string
	var start, end int
	for pos := 0; pos < len(span); {
		loc := termWord.FindStringSubmatchIndex(span[pos:])
		if loc == nil {
			break
		}
		i, j, split := pos+loc[0], pos+loc[1], pos+loc[4]
		pos = j
		before, after := d.field.Around(d.source, &d.html, offset+i, offset+j)
		if !prose.WordStart(before, len(before)) || !prose.WordEnd(after, 0) {
			continue
		}
		// Translate each word in order, even for overlapping pairs in JSON.
		at := termRange{d.message.Original(offset + i), d.message.Original(offset + j)}
		switch {
		case loc[4] >= 0:
			uses := d.recordTerm(termPair{span[i:split], span[split:j]}, at)
			uses.joined++
		case previous != "" && span[end:i] == " ":
			d.pairs = append(d.pairs, spacedTerm{termPair{previous, span[i:j]}, termRange{start, at.end}})
		}
		previous = ""
		if loc[2] >= 0 && loc[4] < 0 {
			previous, start, end = span[i:j], at.start, j
		}
	}
}

func (d *documentChecks) recordTerm(pair termPair, at termRange) *termUses {
	if d.terms == nil {
		d.terms = make(map[termPair]*termUses)
	}
	uses := d.terms[pair]
	if uses == nil {
		uses = new(termUses)
		d.terms[pair] = uses
	}
	uses.locations = append(uses.locations, at)
	return uses
}

func (d *documentChecks) finishConsistency() {
	// In "Foo Bar Baz", only one pair can occupy "Bar". Wait until
	// both joined spellings are known before choosing in reading order.
	end := 0
	for _, candidate := range d.pairs {
		pair, at := candidate.pair, candidate.at
		uses := d.terms[pair]
		if at.start < end || uses == nil {
			continue
		}
		joined, spaced := pair.first+pair.second, pair.first+" "+pair.second
		if d.rules != nil && (d.rules.allow[joined] == spaced || d.rules.allow[spaced] == joined) {
			continue
		}
		uses.locations = append(uses.locations, at)
		end = at.end
	}
	d.pairs = nil
	for pair, uses := range d.terms {
		spacedCount := len(uses.locations) - uses.joined
		if uses.joined == 0 || spacedCount == 0 {
			continue
		}
		joined, spaced := pair.first+pair.second, pair.first+" "+pair.second
		reason := fmt.Sprintf("consider %s (%d) or %s (%d) for your dictionary", joined, uses.joined, spaced, spacedCount)
		for _, at := range uses.locations {
			hit := prose.Match{Start: at.start, End: at.end}
			d.extra = append(d.extra, review{hit, RuleConsistency, reason})
		}
	}
	d.terms = nil
}

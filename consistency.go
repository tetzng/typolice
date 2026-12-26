package typolice

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/tetzng/typolice/internal/prose"
)

type termKey struct {
	id     RuleID
	joined string
}
type termRange struct{ start, end int }
type spacedTerm struct {
	key termKey
	raw string
	at  termRange
}
type termUses map[string][]termRange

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
		i, j := pos+loc[0], pos+loc[1]
		pos = j
		before, after := d.field.Around(d.source, &d.html, offset+i, offset+j)
		if !prose.WordStart(before, len(before)) || !prose.WordEnd(after, 0) {
			continue
		}
		// Translate each word in order, even for overlapping pairs in JSON.
		at := termRange{d.message.Original(offset + i), d.message.Original(offset + j)}
		switch {
		case loc[4] >= 0:
			d.recordTerm(termKey{RuleConsistency, span[i:j]}, span[i:j], at)
		case previous != "" && span[end:i] == " ":
			d.pairs = append(d.pairs, spacedTerm{termKey{RuleConsistency, previous + span[i:j]}, span[end-len(previous) : j], termRange{start, at.end}})
		}
		previous = ""
		if loc[2] >= 0 && loc[4] < 0 {
			previous, start, end = span[i:j], at.start, j
		}
	}
}

func (d *documentChecks) recordTerm(key termKey, raw string, at termRange) {
	if d.terms == nil {
		d.terms = make(map[termKey]termUses)
	}
	forms := d.terms[key]
	if forms == nil {
		forms = make(termUses)
		d.terms[key] = forms
	}
	forms[raw] = append(forms[raw], at)
}

func (d *documentChecks) finishConsistency() {
	d.flushUsage()
	// In "Foo Bar Baz", only one pair can occupy "Bar". Wait until
	// both joined spellings are known before choosing in reading order.
	end := 0
	for _, candidate := range d.pairs {
		key, raw, at := candidate.key, candidate.raw, candidate.at
		if at.start < end || d.terms[key] == nil {
			continue
		}
		if d.rules != nil && (d.rules.allow[key.joined] == raw || d.rules.allow[raw] == key.joined) {
			continue
		}
		d.recordTerm(key, raw, at)
		end = at.end
	}
	d.pairs = nil
	for key, forms := range d.terms {
		if len(forms) < 2 {
			continue
		}
		names := slices.Sorted(maps.Keys(forms))
		if d.rules != nil {
			names = slices.DeleteFunc(names, func(raw string) bool {
				preferred := d.rules.allow[raw]
				return preferred != raw && len(forms[preferred]) > 0
			})
		}
		if len(names) < 2 {
			continue
		}
		var reason string
		if len(names) == 2 {
			first, second := names[0], names[1]
			if key.id == RuleConsistency {
				first, second = second, first // Show the joined spelling first.
			}
			reason = fmt.Sprintf("consider %s (%d) or %s (%d) for your dictionary", first, len(forms[first]), second, len(forms[second]))
		}
		for _, raw := range names {
			locations := forms[raw]
			// Bound each explanation even if many width combinations occur.
			if len(names) > 2 {
				reason = fmt.Sprintf("%s (%d) is one of %d spellings in this document", raw, len(locations), len(names))
			}
			for _, at := range locations {
				hit := prose.Match{Start: at.start, End: at.end}
				d.extra = append(d.extra, review{hit, key.id, reason})
			}
		}
	}
	d.terms = nil
}

package typolice

import (
	"cmp"
	"errors"
	"maps"
	"slices"

	"github.com/tetzng/typolice/internal/prose"
)

// ProseChecks returns the optional check names accepted by [Checker.WithChecks]
// in alphabetical order. The caller may modify the returned slice.
func ProseChecks() []RuleID {
	return slices.Sorted(maps.Keys(spanChecks))
}

// WithChecks enables named prose checks. Each scan starts a new document.
// Repeating a name has no effect. Explicit dictionaries take precedence.
func (c *Checker) WithChecks(ids ...RuleID) (*Checker, error) {
	if c.prose == nil {
		return nil, errors.New("optional checks require prose mode")
	}
	out := *c
	out.checks = slices.Clone(c.checks)
	for _, id := range ids {
		if spanChecks[id] == nil {
			return nil, errors.New("unknown prose check")
		}
		if !slices.Contains(out.checks, id) {
			out.checks = append(out.checks, id)
			if id == RuleNearSpelling {
				out.near = c.prose.NearSpellings()
			}
			if id == RuleJAParticle {
				out.particleNames = c.particleNameMatcher()
			}
			if id == RuleJAUsage {
				out.usage = c.usageMatcher()
			}
			if id == RuleKatakana {
				out.katakanaNames = make(map[string]bool)
				for name := range c.prose.CustomNames() {
					for _, word := range katakanaWord.FindAllString(name, -1) {
						out.katakanaNames[word] = true
					}
				}
			}
		}
	}
	for _, pair := range [][2]RuleID{
		{RuleUnitSpace, RuleUnitCompact},
		{RuleJASpace, RuleJACompact},
		{RuleCounterSpace, RuleCounterCompact},
	} {
		if slices.Contains(out.checks, pair[0]) && slices.Contains(out.checks, pair[1]) {
			return nil, errors.New("choose either " + string(pair[0]) + " or " + string(pair[1]))
		}
	}
	return &out, nil
}

var spanChecks = map[RuleID]func(*documentChecks, string, int){
	RuleAcronym:        checkAcronyms,
	RuleConsistency:    checkConsistency,
	RuleKatakana:       checkKatakana,
	RuleNearSpelling:   checkNearSpelling,
	RuleRepeatedWord:   checkRepeatedWords,
	RuleProtocol:       checkProtocol,
	RuleReleaseVersion: checkReleaseVersion,
	RuleUnitCase:       unitCheck(RuleUnitCase),
	RuleUnitSpace:      unitCheck(RuleUnitSpace),
	RuleUnitCompact:    unitCheck(RuleUnitCompact),
	RuleJASpace:        japaneseSpacing(RuleJASpace),
	RuleJACompact:      japaneseSpacing(RuleJACompact),
	RuleJAPunctuation:  checkJapanesePunctuation,
	RuleJAUsage:        checkJapaneseUsage,
	RuleJAParticle:     checkJapaneseParticles,
	RuleCounterSpace:   counterSpacing(RuleCounterSpace),
	RuleCounterCompact: counterSpacing(RuleCounterCompact),

	RuleJAPunctuationStyle: checkMarks,
	RuleBrackets:           checkMarks,
}

type document struct {
	*Checker
	reviews []review
}

func (d *document) reviewAt(start int) *review {
	if len(d.reviews) > 0 {
		i, found := slices.BinarySearchFunc(d.reviews, start, func(r review, pos int) int { return cmp.Compare(r.Start, pos) })
		if found {
			return &d.reviews[i]
		}
	}
	return nil
}

type review struct {
	prose.Match
	id     RuleID
	reason string
}

type documentChecks struct {
	math  [][2]int
	html  prose.HTMLContext
	field prose.Field
	*Checker
	pairs         []spacedTerm
	message       *prose.Message
	source        string
	repeatQuote   lineQuote
	usageQuote    usageSpan
	marks         *paragraphMarks
	particles     *particleContext
	particleQuote quoteState[review]
	defined       []definition
	terms         map[termKey]termUses
	extra         []review
}

func (d *documentChecks) htmlReference(text string, offset int, field prose.Field) {
	if field.End != 0 && (slices.Contains(d.checks, RuleBrackets) || slices.Contains(d.checks, RuleJAPunctuationStyle)) {
		d.field = field
		checkMarks(d, text, offset)
	}
	if text == "\n\n" {
		if d.marks != nil {
			d.finishParagraph()
		}
		d.flushParticles()
	} else if slices.Contains(d.checks, RuleJAParticle) {
		d.field = field
		checkJapaneseParticles(d, text, offset)
	}
	if slices.Contains(d.checks, RuleRepeatedWord) {
		checkRepeatedWords(d, text, offset)
	}
	if slices.Contains(d.checks, RuleJAUsage) {
		d.usageSpan(text, offset, true)
	}
}

func (d *documentChecks) resetHead() {
	*d = documentChecks{Checker: d.Checker, source: d.source}
}

type definition struct {
	name       string
	start, end int
}

func (d *documentChecks) visit(span string, offset int, message *prose.Message, field prose.Field) {
	d.field = field
	if message != d.message {
		d.flushRepeats()
		d.finishMessage()
		d.message = message
		d.source = message.Text()
		d.repeatQuote = lineQuote{}
		d.usageQuote = usageSpan{}
		d.particles = nil
	}
	for _, id := range d.checks {
		spanChecks[id](d, span, offset)
	}
}

func (d *documentChecks) finishMessage() {
	d.math = nil
	d.flushParticles()
	d.finishConsistency()
	if d.marks != nil {
		d.finishParagraph()
		d.marks = nil
	}
}

func (d *documentChecks) suggest(id RuleID, start int, raw, preferred, reason string) {
	// A review must not introduce an alias that the project would correct.
	if len(d.custom) != 0 && (d.custom[d.aliasKey(raw)] || d.custom[d.aliasKey(preferred)]) {
		return
	}
	if d.rules != nil && (d.rules.levels[id] == "off" || d.rules.allow[raw] == preferred) {
		return
	}
	hit := prose.Match{Start: d.message.Original(start), End: d.message.Original(start + len(raw)), Preferred: preferred}
	item := review{hit, id, reason}
	if id == RuleRepeatedWord {
		d.repeatQuote.pending = append(d.repeatQuote.pending, item)
		return
	}
	d.extra = append(d.extra, item)
}

func (d *documentChecks) merge(text string, hits []prose.Match) ([]prose.Match, []review) {
	d.flushRepeats()
	d.finishMessage()
	if len(d.defined) > 0 {
		validUntil := make(map[string]int)
		hits = slices.DeleteFunc(hits, func(h prose.Match) bool {
			for len(d.defined) > 0 && d.defined[0].start <= h.Start {
				first := d.defined[0]
				validUntil[first.name] = first.end
				d.defined = d.defined[1:]
			}
			raw := h.Alias(text)
			return h.End <= validUntil[raw] && !d.custom[raw] && d.rules.ruleID(raw, h.Preferred, false) == RuleAbbreviation
		})
	}
	if len(d.extra) == 0 {
		return hits, nil
	}
	// Prefer each misspelling over a repeated pair at the same offset.
	slices.SortStableFunc(d.extra, func(a, b review) int {
		return cmp.Or(cmp.Compare(a.Start, b.Start), cmp.Compare(a.End, b.End))
	})
	reviews := d.extra[:0]
	out := make([]prose.Match, 0, len(hits)+len(d.extra))
	for _, r := range d.extra {
		for len(hits) > 0 && hits[0].End <= r.Start {
			out = append(out, hits[0])
			hits = hits[1:]
		}
		if len(out) > 0 && out[len(out)-1].End > r.Start {
			continue
		}
		if len(hits) > 0 && hits[0].Start < r.End {
			// A mismatched definition explains more than a generic expansion.
			h := hits[0]
			raw := h.Alias(text)
			if r.id != RuleAcronym || h.Start != r.Start || h.End != r.End ||
				d.rules.ruleID(raw, h.Preferred, d.custom[raw]) != RuleAbbreviation {
				continue
			}
			hits = hits[1:]
		}
		reviews = append(reviews, r)
		out = append(out, r.Match)
	}
	return append(out, hits...), reviews
}

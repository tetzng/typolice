package typolice

// Overlap pairs a selected prose correction with a candidate that starts
// inside it and extends beyond its end. Skipped is never an additional edit.
type Overlap struct {
	Selected, Skipped Finding
}

// InspectOverlaps reports partial overlaps in source order. It considers the
// longest active match at each start and omits pairs if either side is
// suppressed. Literal and structured checkers return nil. Optional document
// checks do not participate in dictionary selection.
func (c *Checker) InspectOverlaps(text string) []Overlap {
	if c.prose == nil || c.scanSource != nil {
		return nil
	}
	probe := *c
	probe.checks = nil
	selected := probe.Findings(text)
	if len(selected) == 0 {
		return nil
	}

	// Apply the same directives and abbreviation policy to both sets without
	// letting a suppressed winner promote a skipped match.
	probe.prose = c.prose.SkippedOverlaps()
	var pairs []Overlap
	for _, skipped := range probe.Findings(text) {
		for len(selected) > 0 && selected[0].End <= skipped.Start {
			selected = selected[1:]
		}
		if len(selected) == 0 {
			break
		}
		if selected[0].Start < skipped.Start {
			pairs = append(pairs, Overlap{Selected: selected[0], Skipped: skipped})
		}
	}
	return pairs
}

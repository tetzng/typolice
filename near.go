package typolice

import "github.com/tetzng/typolice/internal/prose"

func checkNearSpelling(d *documentChecks, span string, offset int) {
	for i := 0; i < len(span); {
		start := i
		for i < len(span) && ('a' <= span[i] && span[i] <= 'z' || 'A' <= span[i] && span[i] <= 'Z') {
			i++
		}
		if i == start {
			i++
			continue
		}
		raw := span[start:i]
		name := d.near[raw]
		if name == "" || !prose.WordStart(span, start) || !prose.WordEnd(span, i) ||
			!prose.ToolContext(name, span[:start], span[i:]) {
			continue
		}
		reason := "adjacent letters swapped"
		switch {
		case len(raw) < len(name):
			reason = "missing letter"
		case len(raw) > len(name):
			reason = "doubled letter"
		}
		d.suggest(RuleNearSpelling, offset+start, raw, name, reason)
	}
}

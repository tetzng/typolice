package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/tetzng/typolice"
	prosematch "github.com/tetzng/typolice/internal/prose"
)

func wholeAlias(c *typolice.Checker, alias string) (typolice.Diagnostic, bool) {
	for _, d := range c.Diagnostics(alias) {
		if d.Start == 0 && d.End == len(alias) {
			return d, true
		}
	}
	return typolice.Diagnostic{}, false
}

func (output outputMode) inspectAlias(out io.Writer, alias string, checker *typolice.Checker,
	project typolice.Project, explicit []map[string][]string, prose, abbreviations bool,
) error {
	var sources []string
	var disabled string
	var winner typolice.Diagnostic
	for _, group := range []struct {
		name string
		only typolice.Project
		skip bool
	}{
		{"aws", typolice.Project{SkipGeneral: true}, project.SkipAWS},
		{"general", typolice.Project{SkipAWS: true}, project.SkipGeneral},
		{project.Glossary, typolice.Project{SkipAWS: true, SkipGeneral: true, Glossary: project.Glossary, AsOf: project.AsOf}, false},
	} {
		if group.name == "" {
			continue
		}
		group.only.FoldWidth, group.only.NFC = project.FoldWidth, project.NFC
		group.only.CheckGlyphs = project.CheckGlyphs
		builtin, err := group.only.NewChecker(prose)
		if err != nil {
			return err
		}
		if d, found := wholeAlias(builtin, alias); found {
			if group.skip {
				disabled = group.name
			} else {
				winner = d
				sources = append(sources, group.name)
			}
		}
	}
	comparison := prosematch.Comparison{FoldWidth: project.FoldWidth, NFC: project.NFC}
	key := comparison.Key(alias)
	add := func(label string, dictionaries []map[string][]string) {
		for i, dict := range dictionaries {
			for preferred, aliases := range dict {
				if slices.ContainsFunc(aliases, func(a string) bool { return comparison.Key(a) == key }) {
					winner = typolice.Diagnostic{Finding: typolice.Finding{Preferred: preferred}, RuleID: typolice.RuleCustom}
					sources = append(sources, fmt.Sprintf("%s %d", label, i+1))
					break
				}
			}
		}
	}
	add("project", project.Dictionaries)
	add("--dictionary", explicit)

	mode := "literal"
	if prose {
		mode = "prose"
	}
	if len(sources) == 0 {
		if disabled != "" {
			_, err := fmt.Fprintf(out, "%s: %s dictionary disabled\n", mode, disabled)
			return err
		}
		_, err := fmt.Fprintf(out, "%s: no whole-alias match\n", mode)
		return err
	}
	if len(sources) > 1 {
		mode += " (last wins)"
	}
	if _, err := fmt.Fprintf(out, "%s: %s\n", mode, strings.Join(sources, " < ")); err != nil {
		return err
	}
	if d, found := wholeAlias(checker, alias); found {
		if output == redacted {
			return printRedacted(out, &d, 1)
		}
		return printDiagnostic(out, &d)
	}

	d := winner
	found := d.Preferred != alias
	if found && prose && d.RuleID == typolice.RuleCustom {
		// A dictionary entry can be inside a protected path or code span.
		probe := typolice.Project{SkipAWS: true, SkipGeneral: true, FoldWidth: project.FoldWidth, NFC: project.NFC}
		raw, err := probe.NewChecker(true, map[string][]string{d.Preferred: {alias}})
		if err != nil {
			return err
		}
		_, found = wholeAlias(raw, alias)
	}
	var reason string
	switch {
	case found && !abbreviations && d.RuleID == typolice.RuleAbbreviation:
		reason = "--abbreviations=false"
	case found && project.Allow[alias] == d.Preferred:
		reason = "project allow"
	case found && project.Rules[d.RuleID] == "off":
		reason = "rule off"
	default:
		_, err := fmt.Fprintln(out, "No whole-alias match.")
		return err
	}
	if output == redacted {
		_, err := fmt.Fprintf(out, "[suppressed %s] (%s)\n", d.RuleID, reason)
		return err
	}
	_, err := fmt.Fprintf(out, "[suppressed %s] %q (%s)\n", d.RuleID, alias, reason)
	return err
}

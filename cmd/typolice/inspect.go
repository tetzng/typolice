package main

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/tetzng/typolice"
	prosematch "github.com/tetzng/typolice/internal/prose"
)

func (output outputMode) inspectAlias(out io.Writer, alias string, loaded *loadedChecker, prose bool) error {
	project := loaded.config.project
	var sources []string
	var disabled string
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
		group.only.CheckGlyphs, group.only.AllowTabs = project.CheckGlyphs, project.AllowTabs
		builtin, err := group.only.NewChecker(prose)
		if err != nil {
			return err
		}
		d, _ := builtin.InspectAlias(alias)
		if d.RuleID == "" {
			continue
		}
		// Each probe can validate positions only for its own dictionary.
		if positions := project.RequiredSpaces[d.Preferred]; len(positions) > 0 {
			group.only.RequiredSpaces = map[string][]int{d.Preferred: positions}
			constrained, err := group.only.NewChecker(prose)
			if err != nil {
				return err
			}
			if match, _ := constrained.InspectAlias(alias); match.RuleID == "" {
				continue
			}
		}
		if group.skip {
			disabled = group.name
		} else {
			sources = append(sources, group.name)
		}
	}
	comparison := prosematch.Comparison{FoldWidth: project.FoldWidth, NFC: project.NFC}
	keys := map[prosematch.Comparison]string{comparison: comparison.Key(alias)}
	add := func(label string, dictionaries []map[string][]string) {
		for i, dict := range dictionaries {
			for name, aliases := range dict {
				c := comparison
				if options, ok := project.Normalize[name]; ok {
					c, _ = prosematch.ParseNormalization(options) // NewChecker validated the options.
					if _, ok := keys[c]; !ok {
						keys[c] = c.Key(alias)
					}
				}
				if slices.ContainsFunc(aliases, func(a string) bool { return c.Key(a) == keys[c] }) {
					sources = append(sources, fmt.Sprintf("%s %d", label, i+1))
					break
				}
			}
		}
	}
	add("project", project.Dictionaries)
	add("--dictionary", loaded.overlays)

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
	d, reason := loaded.checker.InspectAlias(alias)
	if d.RuleID == "" {
		_, err := fmt.Fprintln(out, "No whole-alias match.")
		return err
	}
	if reason == "" {
		if output == redacted {
			return printRedacted(out, &d, 1)
		}
		return printDiagnostic(out, &d)
	}
	if reason == "abbreviations disabled" {
		reason = "--abbreviations=false"
	}
	if output == redacted {
		_, err := fmt.Fprintf(out, "[suppressed %s] (%s)\n", d.RuleID, reason)
		return err
	}
	_, err := fmt.Fprintf(out, "[suppressed %s] %q (%s)\n", d.RuleID, alias, reason)
	return err
}

func (output outputMode) printOverlaps(out io.Writer, pairs []typolice.Overlap) error {
	if len(pairs) == 0 {
		_, err := fmt.Fprintln(out, "No partial overlaps.")
		return err
	}
	printMatch := func(label string, match typolice.Finding) error {
		if output.redacts() {
			_, err := fmt.Fprintf(out, "[%s] byte %d\n", label, match.Start+1)
			return err
		}
		_, err := fmt.Fprintf(out, "[%s] byte %d %q (preferred %q)\n", label, match.Start+1, match.Typo, match.Preferred)
		return err
	}
	for _, pair := range pairs {
		if err := printMatch("selected", pair.Selected); err != nil {
			return err
		}
		if err := printMatch("skipped", pair.Skipped); err != nil {
			return err
		}
	}
	return nil
}

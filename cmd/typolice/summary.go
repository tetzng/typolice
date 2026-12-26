package main

import (
	"fmt"
	"io"

	"github.com/tetzng/typolice"
)

type scanSummary struct {
	selected, files, excluded int
	redact                    bool
	groups                    []suggestionGroup
	index                     map[typolice.Diagnostic]int
	limited                   bool
}

type suggestionGroup struct {
	diagnostic typolice.Diagnostic
	source     string
	position   typolice.Position
	start      int
	count      int
}

func (s *scanSummary) add(d typolice.Diagnostic, source string, pos typolice.Position, maxGroups int) {
	start := d.Start
	d.Start, d.End = 0, 0
	if s.redact {
		d = typolice.Diagnostic{RuleID: d.RuleID, Confidence: d.Confidence}
	}
	if i, ok := s.index[d]; ok {
		s.groups[i].count++
		return
	}
	if maxGroups > 0 && len(s.groups) >= maxGroups {
		s.limited = true
		return
	}
	s.index[d] = len(s.groups)
	s.groups = append(s.groups, suggestionGroup{d, source, pos, start, 1})
}

func (s *scanSummary) coverage(w io.Writer, reports []report, failed int) error {
	checked := len(reports)
	if checked > 0 && reports[checked-1].incomplete {
		checked--
	}
	_, err := fmt.Fprintf(w, "Inputs: %d checked (files: %d), %d excluded, %d failed, %d incomplete\n",
		checked, s.files, s.excluded, failed, s.selected-checked-failed)
	return err
}

func (s *scanSummary) write(w io.Writer, reports []report) error {
	total := 0
	for _, r := range reports {
		total += r.total
		note := ""
		if r.incomplete {
			note = " (incomplete)"
		}
		if _, err := fmt.Fprintf(w, "%s: %d%s\n", r.label, r.total, note); err != nil {
			return err
		}
		for _, issue := range r.issues {
			if _, err := fmt.Fprintf(w, "Line %d: %s\n", issue.Line, issue.Message); err != nil {
				return err
			}
		}
	}
	for _, g := range s.groups {
		if _, err := fmt.Fprintf(w, "%dx ", g.count); err != nil {
			return err
		}
		if s.redact {
			if _, err := fmt.Fprintf(w, "%s: ", g.source); err != nil {
				return err
			}
			if err := printRedacted(w, &g.diagnostic, int64(g.start)+1); err != nil {
				return err
			}
		} else if err := printLocation(w, g.source, g.position, g.diagnostic); err != nil {
			return err
		}
	}
	note := ""
	if s.limited {
		note = fmt.Sprintf(" (groups shown: %d)", len(s.groups))
	}
	if _, err := fmt.Fprintf(w, "Total suggestions: %d%s\n", total, note); err != nil {
		return err
	}
	return s.coverage(w, reports, 0)
}

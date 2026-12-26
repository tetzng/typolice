package main

import "github.com/tetzng/typolice"

type jsonFinding struct {
	Source    string              `json:"source"`
	Start     int64               `json:"start_byte"`
	End       int64               `json:"end_byte,omitempty"`
	Line      int                 `json:"line,omitempty"`
	Column    int                 `json:"column,omitempty"`
	Typo      string              `json:"typo,omitempty"`
	Preferred string              `json:"preferred,omitempty"`
	Reason    string              `json:"reason,omitempty"`
	Rule      typolice.RuleID     `json:"rule"`
	Severity  typolice.Confidence `json:"severity"`
}

func (r report) record(d *typolice.Diagnostic, start int64, pos typolice.Position) jsonFinding {
	v := jsonFinding{Source: r.label, Start: start, Rule: d.RuleID, Severity: d.Confidence}
	if !r.mode.redacts() {
		v.End = start + int64(len(d.Typo))
		v.Line, v.Column = pos.Line, pos.Column
		v.Typo, v.Preferred = d.Typo, d.Preferred
		if d.RuleID == typolice.RuleConsistency {
			v.Reason = d.Reason
		}
	}
	return v
}

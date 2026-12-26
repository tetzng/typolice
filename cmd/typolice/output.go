package main

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"

	"github.com/tetzng/typolice"
)

type outputMode int

const (
	plain outputMode = iota
	explained
	located
	redacted
)

type resultLimits struct {
	maxResults, stopAfter, seen int
}

func (l resultLimits) stopped() bool { return l.stopAfter > 0 && l.seen >= l.stopAfter }

func (l resultLimits) show() bool { return l.maxResults == 0 || l.seen <= l.maxResults }

type report struct {
	total      int
	incomplete bool
	label      string
	mode       outputMode
	issues     []typolice.SuppressionIssue
	values     []typolice.Diagnostic
	order      []byte
}

func (mode outputMode) makeReport(checker *typolice.Checker, label string, r io.Reader, limits *resultLimits) (report, bool, error) {
	out := report{label: label, mode: mode}
	seen := make(map[typolice.Diagnostic]uint64)
	previous := 0
	store := func(d typolice.Diagnostic) {
		start := d.Start
		if mode == redacted {
			d = typolice.Diagnostic{RuleID: d.RuleID, Confidence: d.Confidence}
		} else {
			d.Start, d.End = 0, 0
		}
		id, ok := seen[d]
		if !ok {
			id = uint64(len(out.values))
			out.values = append(out.values, d)
			seen[d] = id
		}
		out.order = binary.AppendUvarint(out.order, id)
		if mode == redacted {
			out.order = binary.AppendVarint(out.order, int64(start-previous))
			previous = start
		}
	}
	stop := errors.New("reached suggestion limit")
	visit := func(d typolice.Diagnostic, pos typolice.Position) error {
		limits.seen++
		out.total++
		if limits.show() {
			store(d)
			if mode == located {
				out.order = binary.AppendVarint(out.order, int64(pos.Line))
				out.order = binary.AppendVarint(out.order, int64(pos.Column))
			}
		}
		if limits.stopped() {
			return stop
		}
		return nil
	}
	var nonBlank bool
	var err error
	if mode == located {
		nonBlank, out.issues, err = checker.ScanLocated(r, visit)
	} else {
		nonBlank, out.issues, err = checker.Scan(r, func(d typolice.Diagnostic) error {
			return visit(d, typolice.Position{})
		})
	}
	if errors.Is(err, stop) {
		out.incomplete = true
		return out, true, nil
	}
	return out, nonBlank, err
}

func (r report) write(w io.Writer) error {
	for _, issue := range r.issues {
		if _, err := fmt.Fprintf(w, "Line %d: %s\n", issue.Line, issue.Message); err != nil {
			return err
		}
	}
	count := 0
	position := int64(1)
	for remaining := r.order; len(remaining) > 0; count++ {
		id, n := binary.Uvarint(remaining)
		remaining = remaining[n:]
		d := &r.values[id]
		var err error
		switch r.mode {
		case redacted:
			delta, size := binary.Varint(remaining)
			remaining = remaining[size:]
			position += delta
			err = printRedacted(w, d, position)
		case located:
			line, size := binary.Varint(remaining)
			remaining = remaining[size:]
			column, size := binary.Varint(remaining)
			remaining = remaining[size:]
			err = printLocation(w, r.label, typolice.Position{Line: int(line), Column: int(column)}, *d)
		case explained:
			err = printDiagnostic(w, d)
		default:
			_, err = fmt.Fprintf(w, "Typo: %s, Preferred: %s\n", d.Typo, d.Preferred)
		}
		if err != nil {
			return err
		}
	}
	note := ""
	if count < r.total {
		note = fmt.Sprintf(" (showing %d)", count)
	}
	if r.incomplete {
		note += " (incomplete)"
	}
	if r.mode != plain {
		_, err := fmt.Fprintf(w, "Total suggestions: %d%s\n", r.total, note)
		return err
	}
	if r.total == 0 {
		_, err := fmt.Fprintln(w, "No typos found.")
		return err
	}
	_, err := fmt.Fprintf(w, "Total typos found:  %d%s\n", r.total, note)
	return err
}

func printRedacted(out io.Writer, d *typolice.Diagnostic, position int64) error {
	_, err := fmt.Fprintf(out, "[%s %s] byte %d\n", d.Confidence, d.RuleID, position)
	return err
}

func printDiagnostic(out io.Writer, d *typolice.Diagnostic) error {
	_, err := fmt.Fprintf(out, "[%s %s] %q -> %q (%s)\n",
		d.Confidence, d.RuleID, d.Typo, d.Preferred, d.Reason)
	return err
}

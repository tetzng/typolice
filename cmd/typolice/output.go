package main

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"

	"github.com/tetzng/typolice"
)

type outputMode int

const (
	plain outputMode = iota
	explained
	located
	redacted
	jsonLines
	redactedJSON
)

func (a *arguments) outputMode() outputMode {
	switch {
	case a.jsonl && a.redact:
		return redactedJSON
	case a.jsonl:
		return jsonLines
	case a.redact:
		return redacted
	case a.locations || a.summary:
		return located
	case a.explain:
		return explained
	}
	return plain
}

func (mode outputMode) redacts() bool { return mode == redacted || mode == redactedJSON }

func (mode outputMode) locations() bool { return mode == located || mode == jsonLines }

func (mode outputMode) offsets() bool { return mode.redacts() || mode == jsonLines }

type resultLimits struct {
	maxResults, stopAfter, seen int
}

func (l resultLimits) stopped() bool { return l.stopAfter > 0 && l.seen >= l.stopAfter }

func (l resultLimits) show() bool { return l.maxResults == 0 || l.seen <= l.maxResults }

type report struct {
	total      int
	emitted    int
	style      int
	incomplete bool
	high       bool
	label      string
	mode       outputMode
	issues     []typolice.SuppressionIssue
	values     []typolice.Diagnostic
	order      []byte
}

var errStreamWrite = errors.New("error writing output")

func (in *inputs) makeReport(checker *typolice.Checker, mode outputMode, label, path string, r io.Reader) (report, bool, error) {
	limits, summary, lines := &in.limits, in.summary, in.changes[path]
	out := report{label: label, mode: mode}
	seen := make(map[typolice.Diagnostic]uint64)
	previous := 0
	store := func(d typolice.Diagnostic) {
		start := d.Start
		if mode.redacts() {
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
		if mode.offsets() {
			out.order = binary.AppendVarint(out.order, int64(start-previous))
			previous = start
		}
	}
	stop := errors.New("reached suggestion limit")
	var stream *json.Encoder
	if in.stream != nil {
		stream = json.NewEncoder(in.stream)
	}
	visit := func(d typolice.Diagnostic, pos typolice.Position) error {
		if lines != nil && !lines.Overlaps(pos.Line, d.Typo) {
			return nil
		}
		limits.seen++
		out.total++
		if d.RuleID == typolice.RuleAcronymRedundancy || d.Preferred == "" {
			out.style++
		}
		out.high = out.high || d.Confidence == typolice.HighConfidence
		switch {
		case summary != nil:
			summary.add(d, label, pos, limits.maxResults)
		case stream != nil && limits.show():
			if err := stream.Encode(out.record(&d, int64(d.Start), pos)); err != nil {
				return errStreamWrite
			}
			out.emitted++
		case limits.show():
			store(d)
			if mode.locations() {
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
	switch {
	case stream != nil:
		nonBlank, out.issues, err = checker.ScanStreamWithLimit(r, in.maxPendingBytes, visit)
	case in.baseline != nil:
		nonBlank, out.issues, err = in.baseline.scan(checker, path, r, visit)
	case mode.locations() || lines != nil:
		nonBlank, out.issues, err = checker.ScanLocated(r, visit)
		if lines != nil {
			out.issues = slices.DeleteFunc(out.issues, func(issue typolice.SuppressionIssue) bool { return !lines.Overlaps(issue.Line, "") })
		}
	default:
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

func (r report) write(w, stderr io.Writer) error {
	var encoder *json.Encoder
	notices := w
	if r.mode == jsonLines || r.mode == redactedJSON {
		encoder = json.NewEncoder(w)
		notices = stderr
	}
	for _, issue := range r.issues {
		if _, err := fmt.Fprintf(notices, "Line %d: %s\n", issue.Line, issue.Message); err != nil {
			return err
		}
	}
	count := r.emitted
	var start int64
	for remaining := r.order; len(remaining) > 0; count++ {
		id, n := binary.Uvarint(remaining)
		remaining = remaining[n:]
		d := &r.values[id]
		if r.mode.offsets() {
			delta, size := binary.Varint(remaining)
			remaining = remaining[size:]
			start += delta
		}
		var pos typolice.Position
		if r.mode.locations() {
			line, size := binary.Varint(remaining)
			remaining = remaining[size:]
			column, size := binary.Varint(remaining)
			remaining = remaining[size:]
			pos = typolice.Position{Line: int(line), Column: int(column)}
		}
		var err error
		switch r.mode {
		case jsonLines, redactedJSON:
			err = encoder.Encode(r.record(d, start, pos))
		case redacted:
			err = printRedacted(w, d, start+1)
		case located:
			err = printLocation(w, r.label, pos, *d)
		case explained:
			err = printDiagnostic(w, d)
		default:
			if d.Preferred == "" {
				err = printDiagnostic(w, d)
				break
			}
			format := "Typo: %s, Preferred: %s\n"
			if d.RuleID == typolice.RuleAcronymRedundancy {
				format = "Style: %s, Preferred: %s\n"
			}
			_, err = fmt.Fprintf(w, format, d.Typo, d.Preferred)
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
	if encoder != nil && note == "" {
		return nil
	}
	if r.mode != plain {
		_, err := fmt.Fprintf(notices, "Total suggestions: %d%s\n", r.total, note)
		return err
	}
	if r.style > 0 {
		_, err := fmt.Fprintf(w, "Total suggestions: %d (typos: %d, style: %d)%s\n", r.total, r.total-r.style, r.style, note)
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
	if d.Preferred == "" {
		_, err := fmt.Fprintf(out, "[%s %s] %q (%s)\n", d.Confidence, d.RuleID, d.Typo, d.Reason)
		return err
	}
	_, err := fmt.Fprintf(out, "[%s %s] %q -> %q (%s)\n",
		d.Confidence, d.RuleID, d.Typo, d.Preferred, d.Reason)
	return err
}

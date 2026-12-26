package main

import (
	"encoding/binary"
	"fmt"
	"io"
	"iter"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/prose"
)

type outputMode int

const (
	plain outputMode = iota
	explained
	redacted
)

type report struct {
	label string
	write func(io.Writer) error
}

func (mode outputMode) makeReport(checker *typolice.Checker, label, text string) report {
	if mode == plain && !strings.Contains(text, prose.DirectivePrefix) {
		results := compact(checker.Check(text))
		return report{label, func(w io.Writer) error { return printResults(w, results) }}
	}
	matches, issues := checker.CheckDocument(text)
	var write func(io.Writer) error
	switch mode {
	case redacted:
		write = redactDiagnostics(matches)
	case explained:
		for i := range matches {
			// The printed explanation does not include the match location.
			matches[i].Start, matches[i].End = 0, 0
		}
		diagnostics := compact(matches)
		write = func(w io.Writer) error { return printDiagnostics(w, diagnostics) }
	default:
		results := make([]typolice.CheckResult, len(matches))
		for i, d := range matches {
			results[i] = typolice.CheckResult{Typo: d.Typo, Preferred: d.Preferred}
		}
		plain := compact(results)
		write = func(w io.Writer) error { return printResults(w, plain) }
	}
	return report{label, func(w io.Writer) error {
		for _, issue := range issues {
			if _, err := fmt.Fprintf(w, "Line %d: %s\n", issue.Line, issue.Message); err != nil {
				return err
			}
		}
		return write(w)
	}}
}

// Store each correction once per input. The first 128 distinct corrections
// cost one byte per occurrence, even when different aliases alternate.
func compact[T comparable](matches []T) iter.Seq[T] {
	seen := make(map[T]uint64)
	var values []T
	order := make([]byte, 0, len(matches))
	for _, match := range matches {
		id, ok := seen[match]
		if !ok {
			id = uint64(len(values))
			values = append(values, match)
			seen[match] = id
		}
		order = binary.AppendUvarint(order, id)
	}
	return func(yield func(T) bool) {
		for remaining := order; len(remaining) > 0; {
			id, n := binary.Uvarint(remaining)
			if !yield(values[id]) {
				return
			}
			remaining = remaining[n:]
		}
	}
}

func printResults(out io.Writer, results iter.Seq[typolice.CheckResult]) error {
	count := 0
	for result := range results {
		count++
		if _, err := fmt.Fprintf(out, "Typo: %s, Preferred: %s\n", result.Typo, result.Preferred); err != nil {
			return err
		}
	}
	if count == 0 {
		_, err := fmt.Fprintln(out, "No typos found.")
		return err
	}
	_, err := fmt.Fprintf(out, "Total typos found:  %d\n", count)
	return err
}

func printRedacted(out io.Writer, d *typolice.Diagnostic, position int64) error {
	_, err := fmt.Fprintf(out, "[%s %s] byte %d\n", d.Confidence, d.RuleID, position)
	return err
}

func redactDiagnostics(matches []typolice.Diagnostic) func(io.Writer) error {
	// Store byte deltas separately so repeated findings share one entry.
	count := len(matches)
	deltas := make([]byte, 0, count)
	previous := 0
	for i, d := range matches {
		deltas = binary.AppendVarint(deltas, int64(d.Start-previous))
		previous = d.Start
		matches[i] = typolice.Diagnostic{RuleID: d.RuleID, Confidence: d.Confidence}
	}
	diagnostics := compact(matches)
	return func(w io.Writer) error {
		remaining, position := deltas, int64(1)
		for d := range diagnostics {
			delta, n := binary.Varint(remaining)
			remaining = remaining[n:]
			position += delta
			if err := printRedacted(w, &d, position); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintf(w, "Total suggestions: %d\n", count)
		return err
	}
}

func printDiagnostic(out io.Writer, d *typolice.Diagnostic) error {
	_, err := fmt.Fprintf(out, "[%s %s] %q -> %q (%s)\n",
		d.Confidence, d.RuleID, d.Typo, d.Preferred, d.Reason)
	return err
}

func printDiagnostics(out io.Writer, diagnostics iter.Seq[typolice.Diagnostic]) error {
	count := 0
	for d := range diagnostics {
		count++
		if err := printDiagnostic(out, &d); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "Total suggestions: %d\n", count)
	return err
}

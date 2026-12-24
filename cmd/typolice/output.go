package main

import (
	"fmt"
	"io"

	"github.com/tetzng/typolice"
)

type report struct {
	label string
	write func(io.Writer) error
}

func makeReport(checker *typolice.Checker, explain bool, label, text string) report {
	if explain {
		matches := checker.Diagnostics(text)
		for i := range matches {
			// The printed explanation does not include the match location.
			matches[i].Start, matches[i].End = 0, 0
		}
		diagnostics := compact(matches)
		return report{label, func(w io.Writer) error { return printDiagnostics(w, diagnostics) }}
	}
	results := compact(checker.Check(text))
	return report{label, func(w io.Writer) error { return printResults(w, results) }}
}

// Keep one pointer per occurrence while later files are still being read.
// Rendering here could duplicate a large dictionary replacement for every hit.
func compact[T comparable](matches []T) []*T {
	seen := make(map[T]*T)
	out := make([]*T, len(matches))
	for i, match := range matches {
		value, ok := seen[match]
		if !ok {
			value = new(T)
			*value = match
			seen[match] = value
		}
		out[i] = value
	}
	return out
}

func printResults(out io.Writer, results []*typolice.CheckResult) error {
	for _, result := range results {
		if _, err := fmt.Fprintf(out, "Typo: %s, Preferred: %s\n", result.Typo, result.Preferred); err != nil {
			return err
		}
	}
	if len(results) == 0 {
		_, err := fmt.Fprintln(out, "No typos found.")
		return err
	}
	_, err := fmt.Fprintf(out, "Total typos found:  %d\n", len(results))
	return err
}

func printDiagnostics(out io.Writer, diagnostics []*typolice.Diagnostic) error {
	for _, d := range diagnostics {
		if _, err := fmt.Fprintf(out, "[%s %s] %q -> %q (%s)\n",
			d.Confidence, d.RuleID, d.Typo, d.Preferred, d.Reason); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "Total suggestions: %d\n", len(diagnostics))
	return err
}

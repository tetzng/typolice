package main

import (
	"fmt"
	"io"

	"github.com/tetzng/typolice"
)

func printResults(out io.Writer, checker *typolice.Checker, text string) error {
	results := checker.Check(text)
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

func printDiagnostics(out io.Writer, checker *typolice.Checker, text string) error {
	diagnostics := checker.Diagnostics(text)
	for _, d := range diagnostics {
		if _, err := fmt.Fprintf(out, "[%s %s] %q -> %q (%s)\n",
			d.Confidence, d.RuleID, d.Typo, d.Preferred, d.Reason); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintf(out, "Total suggestions: %d\n", len(diagnostics))
	return err
}

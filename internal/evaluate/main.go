// Command evaluate scores the built-in prose checker against labeled JSON Lines.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
)

type options struct {
	nearSpelling, developer, details bool
}

func main() {
	var opts options
	flags := flag.NewFlagSet("evaluate", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.BoolVar(&opts.nearSpelling, "near-spelling", false, "check near spellings")
	flags.BoolVar(&opts.developer, "developer", false, "include the bundled developer glossary")
	flags.BoolVar(&opts.details, "details", false, "report counts by example ID")
	if flags.Parse(os.Args[1:]) != nil || flags.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: evaluate [-near-spelling] [-developer] [-details] < labels.jsonl")
		os.Exit(2)
	}
	if err := run(os.Stdin, os.Stdout, opts); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type example struct {
	id, category, text, format string
	jaUsage                    json.RawMessage
	expected                   map[typolice.Finding]int
}

// Decode fields by exact name, rejecting duplicate keys before they can overwrite labels.
func object(data []byte, fields map[string]any) bool {
	d := json.NewDecoder(bytes.NewReader(data))
	if token, err := d.Token(); err != nil || token != json.Delim('{') {
		return false
	}
	for d.More() {
		token, err := d.Token()
		name, ok := token.(string)
		if err != nil || !ok || fields[name] == nil || d.Decode(fields[name]) != nil {
			return false
		}
		delete(fields, name)
	}
	return true
}

func parse(line []byte) (example, error) {
	var ex example
	var labels []json.RawMessage
	format := new("markdown")
	if !utf8.Valid(line) || !json.Valid(line) || !object(line, map[string]any{
		"id": &ex.id, "category": &ex.category, "text": &ex.text,
		"format": &format, "expected": &labels, "jaUsage": &ex.jaUsage,
	}) || strings.TrimSpace(ex.id) == "" || strings.TrimSpace(ex.category) == "" ||
		strings.TrimSpace(ex.text) == "" || labels == nil || format == nil || (*format != "markdown" && *format != "go" && *format != "line-comments") {
		return example{}, errors.New("invalid example")
	}
	ex.format = *format
	ex.expected = make(map[typolice.Finding]int)
	for i, raw := range labels {
		f := typolice.Finding{Start: -1, End: -1}
		if !object(raw, map[string]any{
			"start": &f.Start, "end": &f.End, "typo": &f.Typo, "preferred": &f.Preferred,
		}) || f.Start < 0 || f.End <= f.Start || f.End > len(ex.text) || ex.text[f.Start:f.End] != f.Typo ||
			strings.TrimSpace(f.Typo) == "" || strings.TrimSpace(f.Preferred) == "" || f.Typo == f.Preferred {
			return example{}, fmt.Errorf("invalid correction %d", i+1)
		}
		ex.expected[f]++
	}
	return ex, nil
}

type counts struct {
	TP int `json:"tp"`
	FP int `json:"fp"`
	FN int `json:"fn"`
}

type score struct {
	Examples int `json:"examples"`
	counts
	Precision *float64 `json:"precision"`
	Recall    *float64 `json:"recall"`
}

func ratio(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	return new(float64(n) / float64(d))
}

func (s *score) add(c counts) {
	s.Examples++
	s.TP += c.TP
	s.FP += c.FP
	s.FN += c.FN
	s.Precision = ratio(s.TP, s.TP+s.FP)
	s.Recall = ratio(s.TP, s.TP+s.FN)
}

func (o options) checker(raw json.RawMessage) (*typolice.Checker, error) {
	var project typolice.Project
	if o.developer {
		project.Glossary = "developer"
	}
	var checks []typolice.RuleID
	if raw != nil {
		usage, err := new(dictionary.Budget).Read(bytes.NewReader(raw))
		if err != nil || len(usage) == 0 {
			return nil, errors.New("invalid jaUsage")
		}
		project.JAUsage = usage
		checks = append(checks, typolice.RuleJAUsage)
	}
	if o.nearSpelling {
		checks = append(checks, typolice.RuleNearSpelling)
	}
	base, err := project.NewChecker(true)
	if err != nil {
		return nil, errors.New("invalid jaUsage")
	}
	return base.WithChecks(checks...)
}

func run(input io.Reader, output io.Writer, opts options) error {
	// Bound retained dictionaries and near-spelling indexes for streams with many policies.
	const maxCachedPolicies = 8
	checkers := make(map[string]*typolice.Checker)
	var total score
	categories := make(map[string]*score)
	examples := make(map[string]counts)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(nil, 16<<20)
	for scanner.Scan() {
		line := total.Examples + 1
		ex, err := parse(scanner.Bytes())
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		if _, seen := examples[ex.id]; seen {
			return fmt.Errorf("line %d: duplicate id", line)
		}
		checker := checkers[string(ex.jaUsage)]
		if checker == nil {
			checker, err = opts.checker(ex.jaUsage)
			if err != nil {
				return fmt.Errorf("line %d: %w", line, err)
			}
			if len(checkers) == maxCachedPolicies {
				clear(checkers)
			}
			checkers[string(ex.jaUsage)] = checker
		}
		if ex.format != "markdown" {
			checker, err = checker.WithFormat(ex.format)
			if err != nil {
				return fmt.Errorf("line %d: %w", line, err)
			}
		}
		got, issues, err := checker.CheckSource(ex.text)
		if err != nil || len(issues) != 0 {
			return fmt.Errorf("line %d: invalid source or suppression", line)
		}

		var tp, fn int
		for _, d := range got {
			if ex.expected[d.Finding] > 0 {
				ex.expected[d.Finding]--
				tp++
			}
		}
		for _, unmatched := range ex.expected {
			fn += unmatched
		}
		if categories[ex.category] == nil {
			categories[ex.category] = new(score)
		}
		result := counts{TP: tp, FP: len(got) - tp, FN: fn}
		examples[ex.id] = result
		categories[ex.category].add(result)
		total.add(result)
	}
	if scanner.Err() != nil {
		return fmt.Errorf("line %d: read failed or line too long", total.Examples+1)
	}
	if total.Examples == 0 {
		return errors.New("no examples")
	}
	if !opts.details {
		examples = nil
	}
	return json.NewEncoder(output).Encode(struct {
		Total      score             `json:"total"`
		Categories map[string]*score `json:"categories"`
		Examples   map[string]counts `json:"examples,omitempty"`
	}{total, categories, examples})
}

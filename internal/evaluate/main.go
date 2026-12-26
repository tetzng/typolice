// Command evaluate scores the built-in prose checker against labeled JSON Lines.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/tetzng/typolice"
)

func main() {
	if len(os.Args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: evaluate < labels.jsonl")
		os.Exit(2)
	}
	if err := run(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

type example struct {
	id, category, text, format string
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
		"id": &ex.id, "category": &ex.category, "text": &ex.text, "format": &format, "expected": &labels,
	}) || strings.TrimSpace(ex.id) == "" || strings.TrimSpace(ex.category) == "" ||
		strings.TrimSpace(ex.text) == "" || labels == nil || format == nil || (*format != "markdown" && *format != "go") {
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

type score struct {
	Examples  int      `json:"examples"`
	TP        int      `json:"tp"`
	FP        int      `json:"fp"`
	FN        int      `json:"fn"`
	Precision *float64 `json:"precision"`
	Recall    *float64 `json:"recall"`
}

func ratio(n, d int) *float64 {
	if d == 0 {
		return nil
	}
	return new(float64(n) / float64(d))
}

func (s *score) add(tp, fp, fn int) {
	s.Examples++
	s.TP += tp
	s.FP += fp
	s.FN += fn
	s.Precision = ratio(s.TP, s.TP+s.FP)
	s.Recall = ratio(s.TP, s.TP+s.FN)
}

func run(input io.Reader, output io.Writer) error {
	prose := typolice.NewProseChecker()
	goComments, err := prose.WithFormat("go")
	if err != nil {
		return err
	}
	var total score
	categories := make(map[string]*score)
	seen := make(map[string]bool)
	scanner := bufio.NewScanner(input)
	scanner.Buffer(nil, 16<<20)
	for scanner.Scan() {
		line := total.Examples + 1
		ex, err := parse(scanner.Bytes())
		if err != nil {
			return fmt.Errorf("line %d: %w", line, err)
		}
		if seen[ex.id] {
			return fmt.Errorf("line %d: duplicate id", line)
		}
		seen[ex.id] = true
		checker := prose
		if ex.format == "go" {
			checker = goComments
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
		categories[ex.category].add(tp, len(got)-tp, fn)
		total.add(tp, len(got)-tp, fn)
	}
	if scanner.Err() != nil {
		return fmt.Errorf("line %d: read failed or line too long", total.Examples+1)
	}
	if total.Examples == 0 {
		return errors.New("no examples")
	}
	return json.NewEncoder(output).Encode(struct {
		Total      score             `json:"total"`
		Categories map[string]*score `json:"categories"`
	}{total, categories})
}

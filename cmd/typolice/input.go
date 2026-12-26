package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tetzng/typolice"
)

type inputs struct {
	texts, args, files []string
	stdin              io.Reader
	stdinFilename      string
	limits             resultLimits
}

func (in inputs) check(checker *typolice.Checker, mode outputMode) ([]report, error) {
	var reports []report
	check := func(label string, r io.Reader, skipBlank bool) error {
		report, nonBlank, err := mode.makeReport(checker, label, r, &in.limits)
		if err == nil && (!skipBlank || nonBlank) {
			reports = append(reports, report)
		}
		return err
	}

	for i, text := range in.texts {
		if err := check(fmt.Sprintf("text[%d]", i+1), strings.NewReader(text), true); err != nil {
			return nil, err
		}
		if in.limits.stopped() {
			return reports, nil
		}
	}
	for i, arg := range in.args {
		if err := check(fmt.Sprintf("arg[%d]", i+1), strings.NewReader(arg), true); err != nil {
			return nil, err
		}
		if in.limits.stopped() {
			return reports, nil
		}
	}
	for i, path := range in.files {
		label := mode.pathLabel(fmt.Sprintf("file[%d]", i+1), path)
		file, err := os.Open(path) // #nosec G304 -- The caller selects the input file with --file.
		if err == nil {
			err = errors.Join(check(label, file, false), file.Close())
		}
		if err != nil {
			if mode.redacts() {
				return nil, fmt.Errorf("error reading file[%d]", i+1)
			}
			return nil, fmt.Errorf("error reading file %s: %w", path, err)
		}
		if in.limits.stopped() {
			return reports, nil
		}
	}
	if in.stdin != nil {
		label := "stdin"
		if in.stdinFilename != "" {
			label = mode.pathLabel(label, in.stdinFilename)
		}
		if err := check(label, in.stdin, len(reports) != 0); err != nil {
			if mode.redacts() {
				return nil, errors.New("error reading stdin")
			}
			return nil, fmt.Errorf("error reading stdin: %w", err)
		}
	}
	return reports, nil
}

func (mode outputMode) pathLabel(label, path string) string {
	switch mode {
	case redacted, redactedJSON:
		return label
	case jsonLines:
		return path
	case located:
		return displayPath(path)
	default:
		return label + ": " + path
	}
}

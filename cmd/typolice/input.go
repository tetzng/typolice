package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/diff"
	"github.com/tetzng/typolice/internal/files"
)

type inputs struct {
	texts, args, files []string
	selection          *files.Selection
	changes            map[string]diff.Lines
	stdin              io.Reader
	stream             io.Writer
	maxPendingBytes    int
	stdinFilename      string
	limits             resultLimits
	summary            *scanSummary
	baseline           *baseline
}

func (in inputs) check(checker *typolice.Checker, mode outputMode) ([]report, error) {
	var reports []report
	if in.summary != nil {
		in.summary.selected = len(in.texts) + len(in.args) + len(in.files)
		if in.stdin != nil {
			in.summary.selected++
		}
	}
	check := func(label, path string, r io.Reader, skipBlank bool) error {
		report, nonBlank, err := in.makeReport(checker, mode, label, path, r)
		if err == nil && (!skipBlank || nonBlank) {
			reports = append(reports, report)
		} else if err == nil && in.summary != nil {
			in.summary.selected--
			in.summary.excluded++
		}
		return err
	}

	for i, text := range in.texts {
		if err := check(fmt.Sprintf("text[%d]", i+1), "", strings.NewReader(text), true); err != nil {
			return reports, err
		}
		if in.limits.stopped() {
			return reports, nil
		}
	}
	for i, arg := range in.args {
		if err := check(fmt.Sprintf("arg[%d]", i+1), "", strings.NewReader(arg), true); err != nil {
			return reports, err
		}
		if in.limits.stopped() {
			return reports, nil
		}
	}
	index := 0
	for _, path := range in.files {
		before := len(reports)
		var file io.ReadCloser
		var err error
		if in.selection != nil {
			file, err = in.selection.Open(path)
			if err == nil && file == nil {
				if in.summary != nil {
					in.summary.selected--
					in.summary.excluded++
				}
				continue
			}
		} else {
			file, err = os.Open(path) // #nosec G304 -- The caller selects the input file with --file.
		}
		index++
		if err == nil {
			label := mode.pathLabel(fmt.Sprintf("file[%d]", index), path)
			err = errors.Join(check(label, path, file, false), file.Close())
		}
		if err != nil {
			if mode.redacts() {
				return reports[:before], fmt.Errorf("error reading file[%d]", index)
			}
			return reports[:before], fmt.Errorf("error reading file %s: %w", path, err)
		}
		if in.limits.stopped() {
			return reports, nil
		}
		if in.summary != nil {
			in.summary.files++
		}
	}
	if in.stdin != nil {
		label := "stdin"
		if in.stdinFilename != "" {
			label = mode.pathLabel(label, in.stdinFilename)
		}
		if err := check(label, "", in.stdin, len(reports) != 0); err != nil {
			if errors.Is(err, typolice.ErrStreamLimit) {
				return reports, errors.New("unfinished prose block exceeds --max-pending-bytes")
			}
			if errors.Is(err, errStreamWrite) {
				return reports, err
			}
			if mode.redacts() {
				return reports, errors.New("error reading stdin")
			}
			return reports, fmt.Errorf("error reading stdin: %w", err)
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

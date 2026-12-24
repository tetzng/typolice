package main

import (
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
}

// Keep only corrections until all reads succeed and we know which headers to print.
func (in inputs) check(checker *typolice.Checker, explain bool) ([]report, error) {
	var reports []report
	check := func(label, text string) {
		reports = append(reports, makeReport(checker, explain, label, text))
	}

	for i, text := range in.texts {
		if strings.TrimSpace(text) != "" {
			check(fmt.Sprintf("text[%d]", i+1), text)
		}
	}
	for i, arg := range in.args {
		if strings.TrimSpace(arg) != "" {
			check(fmt.Sprintf("arg[%d]", i+1), arg)
		}
	}
	for i, path := range in.files {
		text, err := readText(path)
		if err != nil {
			return nil, fmt.Errorf("error reading file %s: %w", path, err)
		}
		check(fmt.Sprintf("file[%d]: %s", i+1, path), text)
	}
	if in.stdin != nil {
		var b strings.Builder
		if _, err := io.Copy(&b, in.stdin); err != nil {
			return nil, fmt.Errorf("error reading stdin: %w", err)
		}
		if len(reports) == 0 || strings.TrimSpace(b.String()) != "" {
			label := "stdin"
			if in.stdinFilename != "" {
				label += ": " + in.stdinFilename
			}
			check(label, b.String())
		}
	}
	return reports, nil
}

func readText(path string) (string, error) {
	file, err := os.Open(path) // #nosec G304 -- The caller selects the input file with --file.
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()

	// Limit the allocation hint for sparse or changing files. Read through EOF.
	const maxPreallocate = 32 << 20
	var b strings.Builder
	if info, err := file.Stat(); err == nil && info.Size() > 0 {
		b.Grow(int(min(info.Size(), maxPreallocate)))
	}
	_, err = io.Copy(&b, file)
	return b.String(), err
}

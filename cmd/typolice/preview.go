package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/tetzng/typolice"
)

const correctionLimit = 32 << 20

func checkParents(path string) error {
	for i := len(filepath.VolumeName(path)); i < len(path); i++ {
		if i > 0 && os.IsPathSeparator(path[i]) {
			parent, err := os.Lstat(path[:i])
			if err != nil || !parent.IsDir() {
				return errors.New("expected directories without symbolic links")
			}
		}
	}
	return nil
}

func previewFile(out io.Writer, path string, checker *typolice.Checker) error {
	if err := checkParents(path); err != nil {
		return err
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > correctionLimit {
		return errors.New("expected a regular file up to 32 MiB without symbolic links")
	}
	f, err := os.Open(path) // #nosec G304 -- The caller selects the input file with --file.
	if err != nil {
		return errors.New("cannot open input file")
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return errors.New("input changed while opening file")
	}
	data, err := io.ReadAll(io.LimitReader(f, correctionLimit+1))
	if err != nil || len(data) > correctionLimit {
		return errors.New("cannot read input file within 32 MiB")
	}
	before := string(data)
	after, err := checker.Preview(before)
	if err != nil {
		return err
	}
	if before == after {
		return nil
	}
	if err := writePreview(out, displayPath(path), before, after); err != nil {
		return errors.New("cannot write preview")
	}
	return nil
}

// Corrections preserve line breaks, so both sides use the same line numbers.
// Include one line of context and merge hunks whose contexts overlap.
func writePreview(out io.Writer, path, before, after string) error {
	if _, err := fmt.Fprintf(out, "--- %s\n+++ %s\n", path, path); err != nil {
		return err
	}
	var hunk strings.Builder
	var context string
	start, line := 1, 0
	flush := func(end int) error {
		count := end - start + 1
		if _, err := fmt.Fprintf(out, "@@ -%d,%d +%d,%d @@\n", start, count, start, count); err != nil {
			return err
		}
		_, err := io.WriteString(out, hunk.String())
		hunk.Reset()
		return err
	}
	for old := range strings.Lines(before) {
		line++
		n := strings.IndexByte(after, '\n') + 1
		if n == 0 {
			n = len(after)
		}
		next := after[:n]
		after = after[n:]
		if !strings.HasSuffix(old, "\n") {
			const marker = "\n\\ No newline at end of file\n"
			old += marker
			next += marker
		}
		if old == next {
			if context != "" && hunk.Len() > 0 {
				hunk.WriteString(" " + context)
				if err := flush(line - 1); err != nil {
					return err
				}
			}
			context = old
			continue
		}
		if hunk.Len() == 0 {
			start = line
			if context != "" {
				start--
			}
		}
		if context != "" {
			hunk.WriteString(" " + context)
			context = ""
		}
		hunk.WriteString("-" + old)
		hunk.WriteString("+" + next)
	}
	if hunk.Len() > 0 {
		if context != "" {
			hunk.WriteString(" " + context)
		}
		return flush(line)
	}
	return nil
}

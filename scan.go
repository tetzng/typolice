package typolice

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"unicode/utf8"
)

// Scan visits the diagnostics from CheckDocument in order and returns any
// suppression issues. Nonblank input contains at least one non-space character
// or an invalid UTF-8 byte.
// A read or callback error stops the scan. Earlier callbacks may have run.
// Literal checks use bounded windows. Prose checks need the whole document.
func (c *Checker) Scan(r io.Reader, visit func(Diagnostic) error) (nonBlank bool, issues []SuppressionIssue, err error) {
	if c.prose != nil {
		return c.scanProse(r, visit)
	}
	if c.matcher == nil {
		c = builtInChecker()
	}

	// Each window owns the starts in its prefix. Leave enough lookahead
	// for the longest alias, even when it contains newlines.
	const chunk = 32 << 10
	size := chunk + max(c.maxAlias, utf8.UTFMax) - 1
	reader := bufio.NewReaderSize(r, size)
	var hits []occurrence
	seen := make(map[*CheckResult]Diagnostic)
	offset := 0
	for {
		window, err := reader.Peek(size)
		if err != nil && err != io.EOF {
			return false, nil, err
		}
		if len(window) > math.MaxInt-offset {
			return false, nil, errors.New("input exceeds byte offset range")
		}
		end := len(window)
		if err == nil {
			end = chunk
			// Keep split Unicode spaces together for the blank-input check.
			for end > chunk-utf8.UTFMax+1 && !utf8.RuneStart(window[end]) {
				end--
			}
		}
		nonBlank = nonBlank || len(bytes.TrimSpace(window[:end])) != 0
		hits = c.literalHits(hits[:0], window, end)
		for _, hit := range hits {
			d, ok := seen[hit.result]
			if !ok {
				d = c.diagnose(hit.finding(offset), "")
				seen[hit.result] = d
			}
			d.Start = offset + hit.position
			d.End = d.Start + len(d.Typo)
			if err := visit(d); err != nil {
				return false, nil, err
			}
		}
		if _, err := reader.Discard(end); err != nil {
			return false, nil, err
		}
		if err != nil {
			return nonBlank, nil, nil
		}
		offset += end
	}
}

func (c *Checker) scanProse(r io.Reader, visit func(Diagnostic) error) (bool, []SuppressionIssue, error) {
	var b strings.Builder
	if file, ok := r.(*os.File); ok {
		// Cap the hint for sparse or changing files. Always read through EOF.
		if info, err := file.Stat(); err == nil && info.Size() > 0 {
			b.Grow(int(min(info.Size(), 32<<20)))
		}
	}
	if _, err := io.Copy(&b, r); err != nil {
		return false, nil, err
	}
	text := b.String()
	diagnostics, issues := c.CheckDocument(text)
	for _, d := range diagnostics {
		if err := visit(d); err != nil {
			return false, issues, err
		}
	}
	return strings.TrimSpace(text) != "", issues, nil
}

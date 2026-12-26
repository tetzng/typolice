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
// A read, parse, or callback error stops the scan. Earlier callbacks may have run.
// Literal checks use bounded windows. Prose checks need the whole document.
func (c *Checker) Scan(r io.Reader, visit func(Diagnostic) error) (nonBlank bool, issues []SuppressionIssue, err error) {
	return c.scan(r, visit, nil)
}

// ScanLocated works like Scan and includes the position of each match's first
// byte. It advances through the input once, even when matches overlap.
func (c *Checker) ScanLocated(r io.Reader, visit func(Diagnostic, Position) error) (bool, []SuppressionIssue, error) {
	pos := Position{Line: 1, Column: 1}
	return c.scan(r, func(d Diagnostic) error { return visit(d, pos) }, &pos)
}

func (c *Checker) scan(r io.Reader, visit func(Diagnostic) error, pos *Position) (nonBlank bool, issues []SuppressionIssue, err error) {
	if c.prose != nil {
		return c.scanProse(r, visit, pos)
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
			end = runeStart(window, chunk)
		}
		nonBlank = nonBlank || len(bytes.TrimSpace(window[:end])) != 0
		hits = c.literalHits(hits[:0], window, end)
		previous := 0
		for _, hit := range hits {
			if pos != nil {
				start := runeStart(window, hit.position)
				pos.advance(window[previous:start])
				previous = start
			}
			d, ok := seen[hit.result]
			if !ok {
				d = c.diagnose(hit.finding(offset), hit.result.Typo, "")
				seen[hit.result] = d
			}
			d.Start = offset + hit.position
			d.End = d.Start + len(d.Typo)
			if err := visit(d); err != nil {
				return false, nil, err
			}
		}
		if pos != nil && err == nil {
			pos.advance(window[previous:end])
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

func (c *Checker) scanProse(r io.Reader, visit func(Diagnostic) error, pos *Position) (bool, []SuppressionIssue, error) {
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
	diagnostics, issues, err := c.checkDocument(text)
	if err != nil {
		return false, nil, err
	}
	previous := 0
	var data []byte
	if pos != nil {
		data = []byte(text)
	}
	for _, d := range diagnostics {
		if pos != nil {
			start := runeStart(data, d.Start)
			pos.advance(data[previous:start])
			previous = start
		}
		if err := visit(d); err != nil {
			return false, issues, err
		}
	}
	return strings.TrimSpace(text) != "", issues, nil
}

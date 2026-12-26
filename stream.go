package typolice

import (
	"bufio"
	"errors"
	"io"
	"math"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// ScanStream works like [Checker.ScanLocated] and can report prose diagnostics
// before EOF. A blank line or code block ends a paragraph. A suppression range
// delays output until its closing paragraph or EOF. Memory use grows with the
// largest unfinished paragraph or range and the returned suppression issues.
// Literal mode uses the same bounded windows as ScanLocated.
//
// Structured formats and optional document checks require ScanLocated.
// A read or callback error stops the scan. Earlier callbacks may have run.
func (c *Checker) ScanStream(r io.Reader, visit func(Diagnostic, Position) error) (bool, []SuppressionIssue, error) {
	if c.scanSource != nil || len(c.checks) != 0 {
		return false, nil, errors.New("streaming does not support structured formats or optional document checks")
	}
	if c.prose == nil {
		return c.ScanLocated(r, visit)
	}
	reader := bufio.NewReader(r)
	m := c.proseMatcher()
	doc := document{Checker: c}
	var stream prose.Stream
	var nonBlank bool
	var issues []SuppressionIssue
	pos := Position{Line: 1, Column: 1}
	offset, total := 0, 0
	for {
		line, err := reader.ReadString('\n')
		if err != nil && err != io.EOF {
			return false, issues, err
		}
		if len(line) > math.MaxInt-total {
			return false, issues, errors.New("input exceeds byte offset range")
		}
		nonBlank = nonBlank || strings.TrimSpace(line) != ""
		if total == 0 && strings.HasPrefix(line, utf8BOM) {
			line = line[len(utf8BOM):]
			offset = len(utf8BOM)
			total = offset
			pos.Column++
		}
		total += len(line)
		text, hits, directives := stream.Push(m, line, err == io.EOF)
		if text != "" {
			hits, problems := doc.suppress(text, c.filterAbbreviations(text, hits), directives)
			for _, issue := range problems {
				issue.Line += pos.Line - 1
				issues = append(issues, issue)
			}
			data := []byte(text)
			previous := 0
			for _, d := range doc.diagnostics(text, hits, false) {
				start := runeStart(data, d.Start)
				pos.advance(data[previous:start])
				previous = start
				d.Start += offset
				d.End += offset
				if err := visit(d, pos); err != nil {
					return false, issues, err
				}
			}
			pos.advance(data[previous:])
			offset = total
		}
		if err == io.EOF {
			return nonBlank, issues, nil
		}
	}
}

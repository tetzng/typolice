package typolice

import (
	"bufio"
	"errors"
	"io"
	"math"
	"strings"

	"github.com/tetzng/typolice/internal/prose"
)

// ErrStreamLimit reports a prose block larger than the pending byte limit.
var ErrStreamLimit = errors.New("pending stream byte limit exceeded")

// ScanStream works like [Checker.ScanLocated] and can report prose diagnostics
// before EOF. A blank line or code block ends a paragraph. A suppression range
// delays output until its closing paragraph or EOF. Memory use grows with the
// largest unfinished paragraph or range and the returned suppression issues.
// Use [Checker.ScanStreamWithLimit] to cap pending prose input.
// Literal mode uses the same bounded windows as ScanLocated.
//
// Structured formats and optional document checks require ScanLocated.
// A read or callback error stops the scan. Earlier callbacks may have run.
func (c *Checker) ScanStream(r io.Reader, visit func(Diagnostic, Position) error) (bool, []SuppressionIssue, error) {
	return c.ScanStreamWithLimit(r, 0, visit)
}

// ScanStreamWithLimit works like [Checker.ScanStream]. In prose mode, it
// returns [ErrStreamLimit] on the first byte beyond maxPendingBytes in an
// unfinished block, including the initial BOM and terminating lines. Earlier
// blocks may have produced diagnostics. Zero disables the limit. A negative
// limit or a positive limit in literal mode fails before reading.
func (c *Checker) ScanStreamWithLimit(r io.Reader, maxPendingBytes int, visit func(Diagnostic, Position) error) (bool, []SuppressionIssue, error) {
	if maxPendingBytes < 0 || maxPendingBytes > 0 && c.prose == nil {
		return false, nil, errors.New("a pending byte limit requires prose mode and a nonnegative size")
	}
	if c.scanSource != nil || len(c.checks) != 0 {
		return false, nil, errors.New("streaming does not support structured formats or optional document checks")
	}
	if c.prose == nil {
		return c.ScanLocated(r, visit)
	}
	// Bound ReadString itself, including a line with no newline. One extra
	// byte distinguishes overflow from EOF at the limit. MaxInt is already
	// enforced by the byte offset check below.
	var budget *io.LimitedReader
	if maxPendingBytes > 0 && maxPendingBytes < math.MaxInt {
		budget = &io.LimitedReader{R: r, N: int64(maxPendingBytes) + 1}
		r = budget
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
		if budget != nil && budget.N == 0 && reader.Buffered() == 0 {
			return false, issues, ErrStreamLimit
		}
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
			if budget != nil {
				// Read-ahead already belongs to the next block.
				budget.N = int64(maxPendingBytes) + 1 - int64(reader.Buffered())
			}
		}
		if err == io.EOF {
			return nonBlank, issues, nil
		}
	}
}

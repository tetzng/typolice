# Go API

In a Go module, run `go get github.com/tetzng/typolice@v0.2.0`.
The v0.0.2 release predates the checker API.
To try a complete example, save it as `example.go` outside the checkout.
Run `go run /path/to/example.go` from your module or a typolice checkout.

## Check several documents in Go

Create one checker and reuse it across documents. A checker takes a
snapshot of its dictionaries and supports concurrent calls. Each call
starts a new document.

```go
package main

import (
	"fmt"

	"github.com/tetzng/typolice"
)

func main() {
	checker := typolice.NewChecker(map[string][]string{"My Service": {"MyService"}})
	for _, document := range []string{"Try MyService", "Use Amazon S3"} {
		for _, result := range checker.Check(document) {
			fmt.Printf("%s -> %s\n", result.Typo, result.Preferred)
		}
	}
}
```

This prints `MyService -> My Service`. Use synthetic input for examples
that print the matched text. The library returns unredacted diagnostics.

## Choose a checker

| Entry point | Matching behavior |
| --- | --- |
| `typolice.Run(text)` | Check literal substrings once with the built-ins. Include repeated and overlapping matches. |
| `typolice.NewChecker(overlays...)` | Reuse a literal checker. Later dictionaries win for the same alias. |
| `typolice.NewProseChecker(overlays...)` | Check built-in names at word boundaries with flexible ASCII case and spacing. Custom aliases match literally. |
| `project.NewChecker(proseMode, explicit...)` | Validate a `typolice.Project` and return a checker or an error. Explicit dictionaries override project dictionaries and exemptions for matching aliases. |

The zero value of `typolice.Checker` and `typolice.Run` share a built-in
matcher after the first check. A checker with custom dictionaries holds
its own matcher.

Overlays map preferred spellings to lists of aliases. For caller-supplied
dictionaries, use `Project.NewChecker` or validate the maps before calling
a convenience constructor. `ValidateOverlays` checks duplicate aliases,
chains, and cycles. `ValidateProseOverlays` also checks preferred forms
against whole built-in prose aliases. Enforce [input limits](dictionaries.md#custom-dictionary-limits)
before building maps from untrusted files.

`checker.WithChecks(ids...)` returns a new prose checker or an error.
`typolice.ProseChecks()` lists the available [optional checks](rules.md).
Use `checker.InspectAlias(alias)` to see the dictionary match for one
whole alias and the reason for any suppression. It skips document checks.

Use `checker.InspectOverlaps(text)` on a prose checker
to inspect [partial overlaps](dictionaries.md#inspect-partial-overlaps).
Each `Overlap` pairs two findings, `Selected` and `Skipped`, with zero-based byte
offsets in the original text. Only `Selected` appears in ordinary dictionary results.
Literal and structured checkers return `nil`. Inspection skips optional document checks.

## Handle structured input errors

Use `WithFormat` on a prose checker for HTML text and alternative labels
(`"html"`), Go comments (`"go"`), or JSON translation values (`"json"`).
Since v0.2.0, you can also check [Go string literals](cli.md#check-go-string-literals)
with `WithFormat("go-strings")` and [line comments in fragments](cli.md#check-line-comments-in-fragments)
with `WithFormat("line-comments")`.
Call `CheckSource` so a parse failure cannot look like a clean check.

```go
package main

import (
	"fmt"
	"log"

	"github.com/tetzng/typolice"
)

func main() {
	checker, err := typolice.NewProseChecker().WithFormat("json")
	if err != nil {
		log.Fatal(err)
	}
	diagnostics, issues, err := checker.CheckSource(`{"title":"Try Chat GPT"}`)
	if err != nil {
		log.Fatal(err)
	}
	for _, issue := range issues {
		log.Printf("line %d: %s", issue.Line, issue.Message)
	}
	for _, d := range diagnostics {
		fmt.Printf("%d..%d %s\n", d.Start, d.End, d.RuleID)
	}
}
```

The example prints `14..22 spelling`. `Finding.Start` and `Finding.End`
are zero-based byte offsets in the original source. The end is exclusive.
Use `RuleID` for program logic. A review can have an empty `Preferred`
and a human-readable `Reason`.

`CheckSource` returns no partial findings on parse or tokenization errors.
`Check`, `Findings`, `Diagnostics`, and `CheckDocument` omit parse errors.
`CheckDocument` still reports unused or invalid suppression directives.

## Read diagnostics in source order

Use `Scan` with an `io.Reader`. This function prints the byte range and
reason for each suggestion and propagates read, parse, and write errors.

```go
func report(checker *typolice.Checker, r io.Reader, w io.Writer) error {
	_, issues, err := checker.Scan(r, func(d typolice.Diagnostic) error {
		_, err := fmt.Fprintf(w, "%d..%d %s\n", d.Start, d.End, d.Reason)
		return err
	})
	if err != nil {
		return err
	}
	for _, issue := range issues {
		if _, err := fmt.Fprintf(w, "line %d: %s\n", issue.Line, issue.Message); err != nil {
			return err
		}
	}
	return nil
}
```

The first return value reports whether the input contains a non-space
character. Invalid UTF-8 bytes count as non-space. An error stops the
scan. Earlier callbacks may have run. Literal scans use bounded windows.
In prose mode, `Scan` and `ScanLocated` hold the entire document in memory.

Use `ScanLocated` for a one-based `Position` with each diagnostic. LF
starts a new line. Each code point or invalid UTF-8 byte counts as one
column.

## Stream prose before EOF

Use `ScanStream` with the same callback as `ScanLocated` for plain text
or Markdown. Each blank line or code block ends a paragraph. An open
`ignore-start` range delays diagnostics until the closing paragraph ends
or the input ends. A later directive can invalidate the range.

Memory use depends on the longest unfinished paragraph or suppression
range and the number of suppression issues. A single paragraph or an
unclosed range can span the entire input. If a read or callback fails,
the scan stops. You may already have received some diagnostics.

In a development build, use
`checker.ScanStreamWithLimit(r, maxPendingBytes, visit)` to cap
[unfinished prose blocks](cli.md#stream-standard-input). The first byte
over the limit returns `typolice.ErrStreamLimit` before the checker
reports anything from that block. Earlier diagnostics and suppression
issues still apply. The limit counts source bytes. It does not bound
heap usage or the number of issues. Zero preserves `ScanStream` behavior.
Negative limits and positive limits in literal mode fail before reading.

Literal mode uses the same bounded windows as `ScanLocated`.
For structured formats or optional checks, use `ScanLocated`.
`ScanStream` rejects those modes before it reads the input.

## Preview corrections

Call `checker.Preview(text)` on plain UTF-8 prose. Check the error before
using the returned string. A high confidence level alone cannot authorize
a change. The checker verifies `SafeToFix` corrections with a second scan.
Structured formats never qualify. For one selection, use the
[editor integration](integrations.md#apply-one-suggestion-in-an-editor).

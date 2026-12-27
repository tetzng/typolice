# How typolice checks a document

The Go package owns matching and correction decisions. The CLI owns
files, flags, output, and exit status. Editors can use the same
[Go API](go-api.md) without running a command or writing a file.

## How a command becomes a checker

In `cmd/typolice`, `arguments.go` parses flags and `validation.go` rejects
incompatible options before the command opens an input. For a check,
`checker.go` loads the project and explicit dictionaries against a
shared budget. `Project.NewChecker` validates the merged rules and takes
a snapshot. The CLI applies format and optional checks to that checker.

Project dictionaries load in order. An explicit dictionary wins for
the same alias, even if a project exemption would hide it. The library
checks the resulting mappings for chains and cycles. See
[project settings](configuration.md) and [dictionaries](dictionaries.md).

`internal/files` selects paths for repository globs. `internal/diff`
reads changed line ranges. The CLI checks each selected document with
the same checker. It keeps counts for the failure threshold separately
from the suggestions it prints. A display limit can hide a finding that
still determines the exit status.

## Why the matchers differ

Literal mode preserves substring matches, including overlaps. The
[reverse Aho-Corasick index](performance.md) finds matches by scanning
backward. The checker returns them in source order. Reader scans keep
enough lookahead for the longest alias across a window boundary. Each
window reports only the matches that start in its own portion of the
input.

Prose mode selects the longest match at the first available position.
`internal/prose` identifies eligible spans and tracks their source
offsets. This lets the checker skip protected text and report a position
in the original document. `Scan` and `ScanLocated` read the complete
document in prose mode. [`ScanStream`](go-api.md#stream-prose-before-eof)
can emit completed paragraphs while keeping track of open code fences
and suppression ranges.

`checks.go` registers optional checks in `spanChecks`. The public
`ProseChecks` list and the CLI flag description use the same registry.
A scan creates fresh state for document checks so definitions and
earlier spellings cannot affect the next document. The diagnostic pairs
a source range with a rule ID, confidence, and correction eligibility.

## Why fixes require a second scan

A replacement can change a neighboring match. `Preview` checks the
original ranges, applies eligible edits in memory, and scans the result.
It rejects changes to other diagnostics, including unexpected offsets.
`EditorEdit` uses the same check for one selection and also checks the
buffer version. The editor must verify the buffer and version again
when it applies the edit.

Only the CLI writes a corrected file. On Linux and macOS, `--fix` takes
an advisory lock and prepares a temporary file in the same directory.
It rechecks identity, permissions, and contents before renaming the
replacement. A writer that ignores the lock can still race that rename.
Use a trusted directory and avoid concurrent writes. Review the
[file correction limits](cli.md#apply-corrections-to-one-file) before
using this path.

On Windows, use `--diff` to review corrections. The CLI refuses `--fix`
because [ReplaceFileW](https://learn.microsoft.com/en-us/windows/win32/api/winbase/nf-winbase-replacefilew)
can fail with the original missing from its path. Error 1176 can remove
the original without a backup, and error 1177 can leave it under a
different name.

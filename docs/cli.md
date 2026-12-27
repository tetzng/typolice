# Command-line reference

Use `typolice [flags] [--] [text ...]`. Without `--prose`, typolice matches
literal substrings, including overlapping aliases and parts of identifiers.
Use `--prose` for prose and Markdown. File extensions have no effect by default.

Use `typolice --help` to list the flags and available checks.
Run `typolice --version` alone to print the version set at build time.
If the build supplies no version, typolice uses the Go module version
or falls back to `dev`.

## Choose inputs

Pass one or more inputs. The CLI checks repeated `--text VALUE` arguments
first, then positional text, repeated `--file PATH` arguments, and finally
`--stdin`. Positional arguments are text, even if they look like paths.
Put flags before positional text. After the first positional argument,
typolice rejects double-dash options and known single-dash flags. Use
`--` to treat all remaining arguments as text.

```bash
typolice --text "VSCode" "Chat GPT"
typolice "Chat GPT" -- "--text"
printf 'Github' | typolice --prose --stdin-filename README.md
```

`--stdin-filename PATH` implies `--stdin`. The path labels the input and
participates in project exclusions. Typolice never opens that path.
For a set of files, choose [repository patterns](#check-files-in-a-repository).

Use `--prose=auto` with a single named standard input. For example, an
editor can pass the current buffer name without reading the file from disk.

```sh
printf 'git hub and `Github`' | typolice --prose=auto --stdin-filename draft.md
```

The final extension `.md` or `.markdown` selects prose mode regardless of
case. Other names select literal matching. Project exclusions still apply.
Use `--prose` or `--prose=false` to force a mode. Omit `--format` with
`--prose=auto`.

## Choose checks

| Flags | Effect |
| --- | --- |
| `--prose` | Use [word boundaries and Markdown protections](rules.md#check-plain-text). |
| `--check NAME` | Enable a [named check](rules.md) in prose mode. Repeat for each check. |
| `--format html`, `--format go`, `--format json` | Check one structured format in prose mode. See [HTML](#check-html), [Go comments](#check-go-comments), and [JSON](#check-json-translations). |
| `--format go-strings` | Check [Go string literals](#check-go-string-literals) in prose mode. Added in v0.2.0. |
| `--format line-comments` | Check [line comments in fragments](#check-line-comments-in-fragments) in prose mode. Added in v0.2.0. |
| `--fold-width`, `--nfc`, `--check-glyphs` | Compare Unicode variants or review lookalikes in prose mode. See [Unicode comparisons](rules.md#unicode-comparisons). |
| `--glossary developer`, `--as-of YYYY-MM-DD` | Add [developer names](rules.md#check-developer-names-for-a-document-date) in prose mode. The date requires the glossary. |
| `--abbreviations=false` | Keep built-in abbreviations. Explicit aliases still apply. |
| `--config PATH` | Load one [project configuration](configuration.md). |
| `--dictionary PATH`, `--dict PATH` | Add [custom aliases](dictionaries.md) in command-line order. |
| `--inspect ALIAS` | [Inspect one whole alias](dictionaries.md#inspect-one-alias) without input, `--format`, or `--check`. |
| `--inspect-overlaps TEXT` | [Inspect partial overlaps](dictionaries.md#inspect-partial-overlaps) in `--prose` with optional `--redact`. |
| `--import-glossary PATH` | [Convert a CSV file](dictionaries.md#import-a-project-glossary) to JSON. Use this flag alone. |

## Check files in a repository

Run typolice in the repository root. Quote each pattern so the shell leaves it intact.

```bash
typolice --prose --glob 'docs/**/*.md' --exclude 'docs/drafts'
```

Use `docs/*.md` for direct children only. A `**` component matches zero or
more levels. Within each component, use `*`, `?`, and character classes such
as `[a-z]`. Patterns are case-sensitive. Use forward slashes and omit
absolute paths, drive letters, `.`, and `..`.

Repeat `--glob` to combine patterns. Typolice checks each path once in
lexical order. Repeat `--exclude` to skip matching files or directories.
Project `exclude` entries still match exact paths. Typolice does not read `.gitignore`.

Typolice skips symbolic links, special files, `.git`, and directories named
`vendor`, `node_modules`, or `generated`. It skips names containing `.gen.`
or `.generated.`. A NUL byte or a `// Code generated ... DO NOT EDIT.` line
in the first 8 KiB also excludes a file. Use `--file` in a separate command to
check a literal path without these filters. Omit text, stdin, and
`--inspect` with `--glob`.

If no text files match, typolice exits with status 1 and writes a message
to standard error. With `--summary`, it reports zero checked files and
exits with status 0. Exclusion counts omit the contents of skipped directories.

## Check changed lines

Run both commands at the repository root. Pipe a Git patch for the current
working tree to `--changed-lines`. Use `--glob` to select the files to check.

```bash
set -o pipefail
git diff --no-ext-diff --no-textconv --no-color --find-renames HEAD -- | \
  typolice --changed-lines --prose --locations --glob 'docs/**/*.md'
```

Git includes staged and unstaged changes to tracked files. Keep the
standard `a/` and `b/` prefixes. Omit `--stdin` and `--stdin-filename`.
Typolice reads each selected file with additions from disk, so unchanged
fences and suppression directives still apply. It reports suggestions that
touch added lines, including replacements, and warnings on added directives.
Only these suggestions count toward limits and `--fail-on`.

Typolice uses the new path after a rename. It skips deletions, unselected
paths, and files without additions. If no files remain, it exits with status
0 and prints nothing unless you request `--summary`. Regenerate the patch
after edits. Typolice trusts line numbers and cannot detect stale patches.
Invalid hunk counts, unsafe paths, and more than 1,048,576 selected ranges
cause status 1. Patch paths never add files to the selection.
On macOS, Git may precompose accented filenames. Typolice compares paths
in NFC, keeps the original selected names and rejects ambiguous selections.
On other systems, paths must match byte for byte.

## Report new suggestions

Save known suggestions before editing files. Keep the baseline outside the
selected paths. Run both commands in the same directory with the same input
paths and checker options.

```bash
typolice --prose --glob 'docs/**/*.md' --emit-baseline > known.typolice
typolice --prose --glob 'docs/**/*.md' --baseline known.typolice --locations --fail-on=review
```

Both baseline commands check a repeated `--file` path once, in first-seen order.
Only new suggestions count toward summaries, limits, and `--fail-on`.
Each saved occurrence covers one match with the same path, spelling,
replacement, rule, and confidence. Typolice matches unchanged lines first,
even when line numbers shift. It applies leftover counts to edited lines
in file order. If two occurrences look identical, typolice reports the later
one. Removing a typo and adding it elsewhere in the same file can cancel
out. Refresh the baseline after fixes. Renaming a file makes its findings new.

Use `--file` or `--glob`. Omit stdin, inline text, `--inspect`, and
`--changed-lines`. When saving, omit `--baseline`, output formats, result
limits, and `--fail-on`. Suppression warnings go to standard error.
Both commands accept `--redact`. The baseline contains sorted SHA-256
fingerprints and counts. Keep it private because someone could guess
inputs and compare fingerprints.

Baseline mode reads each file into memory up to 32 MiB. It checks the same
snapshot twice when comparing, even with `--stop-after`. Each baseline can
hold up to 65,536 distinct rows and 1,048,576 suggestions. Invalid or
unsupported baselines and files over these limits cause status 1.

## Check large inputs

The default mode reads files and standard input in chunks. Matches can
cross chunk boundaries and line breaks. The checker preserves the original
bytes, including malformed UTF-8. There is no line length limit.

```console
$ printf 'AWS S3\r\nChat GPT' | typolice --stdin
Typo: AWS S3, Preferred: Amazon S3
Typo: Chat GPT, Preferred: ChatGPT
Total typos found:  2
```

By default, the CLI waits for the required reads to succeed before printing results. It stores
each distinct suggestion once per input and a variable-length ID per hit.
With `--redact`, it also stores the distance between consecutive hits.
Memory use still grows with the number of matches. With `--prose`, the
checker reads each document in full because Markdown can span lines.

### Stream standard input

Use `--stream --jsonl` with a single `--stdin`
or `--stdin-filename`. For example, pipe Markdown paragraphs into the CLI.

```sh
printf 'Github\n\nGitlab\n' | typolice --prose --jsonl --stream --stdin
```

The CLI writes each available suggestion without retaining earlier ones.
Literal matching reads ahead in chunks. Prose matching waits for a safe
break, such as a blank line outside a code fence or suppression range.
Omit `--format` and `--check` with this option.

In a development build, add `--max-pending-bytes N` to limit how much
prose input can wait for a safe break. Use a positive byte count.
For example, both blocks fit an eight-byte limit.

```sh
printf 'Github\n\nGitlab\n\n' | typolice --prose --stream --jsonl --stdin --max-pending-bytes 8
```

The count includes the initial byte order mark, line endings, and the
blank or code line that ends a paragraph. An open suppression range
keeps earlier paragraphs in the count. Each line inside a code block
must also fit. The first excess byte causes status 1, even if the pipe
stays open. Discard any partial output.

By default, pending input can grow to the entire stream. This option
leaves total input size unrestricted. The matcher needs additional
memory, and suppression warnings accumulate until the scan ends.

Check how the process ended before using the results. Discard partial
output if typolice reports a read or write error (status 1) or exits
on a signal. On Unix, closing the read end of the pipe can terminate
typolice with `SIGPIPE` before it can report an error. Warnings and
result limits still go to standard error. Use `--redact` to hide input
text and paths.

## Reports and exit status

Use `--explain` to show [rule IDs, confidence, and reasons](rules.md#explain-suggestions).
Use `--jsonl` to write one JSON object per suggestion to standard output.
A clean JSON Lines check prints nothing. Errors, suppression warnings, and
notices about result limits go to standard error.

```console
$ typolice --prose --jsonl "Github"
{"source":"arg[1]","start_byte":0,"end_byte":6,"line":1,"column":1,"typo":"Github","preferred":"GitHub","rule":"spelling","severity":"high"}
```

Byte offsets start at zero and exclude `end_byte`. Lines and columns use
the same units as `--locations`. With `--redact`, each object contains only
an input label, `start_byte`, `rule`, and `severity`.

| Status | Meaning |
| --- | --- |
| 0 | The check succeeded and no suggestion reached the selected threshold, or you omitted `--fail-on`. |
| 1 | The command failed, for example because of invalid options or unreadable input. |
| 2 | A high-confidence suggestion met `--fail-on=high`, or any suggestion met `--fail-on=review`. |

Both thresholds work with human-readable reports and JSON Lines.
Hidden results still count. With `--stop-after`, only findings before the
stop count. Omit `--fail-on` and `--jsonl` with `--inspect`.

## Find a suggestion in the source

Use `--locations` to show the source, line, and column with each explanation.

```console
$ printf 'Title\r\n🍎 Chat　GPT' | typolice --prose --locations --stdin-filename README.md
README.md:2:3: [high spelling] "Chat⟨U+3000⟩GPT" -> "ChatGPT" (extra space)
Total suggestions: 1
```

Lines and columns start at one. LF and CRLF each start a new line.
Columns count Unicode code points. Each tab, 🍎, or malformed UTF-8 byte counts as one.
Editors that count bytes, UTF-16 units, or display cells can show different columns.

The markers `⟨space⟩`, `⟨U+3000⟩`, and `⟨NBSP⟩` distinguish ordinary, full-width, and nonbreaking spaces.
Custom aliases can also contain `⟨tab⟩`, `⟨CR⟩`, and `⟨LF⟩`.
Only the display uses these markers. The original text and byte offsets stay intact.

## Keep text out of logs

Use `--redact` to hide matches, replacements, input paths, and raw I/O errors.
Each suggestion shows its confidence, rule ID, and starting byte position, counted from one.
Multiple inputs keep numbered labels such as `file[2]`.
Redaction takes precedence over `--locations` and `--explain`. It also applies to `--inspect`.

```console
$ printf 'Try Github' | typolice --redact --stdin
[high spelling] byte 5
Total suggestions: 1
```

Use standard input for sensitive text. Shell history and CI command traces can still record command arguments.

## Limit suggestions

Use `--max-results=N` to display the first N suggestions and count all
matches. Use `--stop-after=N` to stop at the Nth suggestion and skip later
inputs. Both flags take positive decimal integers. Omit them for no limit.

```console
$ typolice --max-results=1 "Github Gitlab AWS S3"
Typo: Github, Preferred: GitHub
Total typos found:  3 (showing 1)

$ typolice --stop-after=1 "Github Gitlab AWS S3"
Typo: Github, Preferred: GitHub
Total typos found:  1 (incomplete)
```

Both limits apply across all inputs in order, starting with `--text`,
then positional text, files, and standard input. Each input keeps its own
count. You can combine both limits, for example `--max-results=5 --stop-after=100`.
Suppression warnings do not count toward either limit. Omit both flags with `--inspect`.

When the count reaches `--stop-after`, typolice marks the last report
incomplete even if the last match ends at EOF. Literal mode can read ahead
by a window. By default, prose mode reads the current document before
reporting its first match. A read error before the stop discards buffered
reports. With [`--stream`](#stream-standard-input), the CLI can report
completed paragraphs and stop before EOF. A later read error leaves any
JSON Lines already written on standard output, even below the limit.

## Group repeated suggestions

Use `--summary` to see each input's count, then the count and first location of each distinct suggestion.
For example, if `a.md` contains `Github Github` and `b.md` contains `Github`, the report groups all three matches.

```console
$ typolice --summary --file a.md --file b.md
a.md: 2
b.md: 1
3x a.md:1:1: [high spelling] "Github" -> "GitHub" (letter case)
Total suggestions: 3
Inputs: 2 checked (files: 2), 0 excluded, 0 failed, 0 incomplete
```

Use `--locations` without `--summary` to see every occurrence.
With `--redact`, the summary groups suggestions by rule and confidence and shows only input labels and byte positions.
`--max-results=N` keeps the first N groups and counts every occurrence.
`--fail-on` includes hidden groups. Omit `--jsonl` and `--inspect` with `--summary`.

The checked count includes empty files. A summary with no inputs reports zero checked and exits with status 0.
Excluded inputs include paths skipped by the project and blank arguments or standard input skipped by the CLI.
The incomplete count includes an input interrupted by `--stop-after` and any inputs left unread.
On the first read failure, typolice writes coverage and the error to standard error.
It exits with status 1 and prints no suggestions.

## Preview corrections

Save the following text as `note.md` in a private working directory.

```text
Intro
Chat GPT and an open AI model
End
```

Run `--diff` on that file. The command leaves the file unchanged.

```console
$ typolice --prose --diff --file note.md
--- note.md
+++ note.md
@@ -1,3 +1,3 @@
 Intro
-Chat GPT and an open AI model
+ChatGPT and an open AI model
 End
```

Only suggestions marked `SafeToFix` qualify. The preview preserves the UTF-8
byte order mark, line endings, and final newline. It prints nothing when no
corrections qualify or the project excludes the file. Both cases exit with status 0.

The preview includes the path and one line of surrounding text on each side
when available. Keep it private. Omit `--inspect`, `--redact`, other report options, baselines,
result limits, `--fail-on`, and `--format`. Use a regular UTF-8 file up to 32 MiB
with no symbolic links in its path. Only tabs, LF, and CRLF are allowed as
control characters. Suppression warnings, conflicting edits, or changes to
other suggestions on a second scan cause status 1.

In Go, call `updated, err := checker.Preview(text)` on a prose checker.
Check the error before using the returned text.

## Apply corrections to one file

On Linux and macOS, run `typolice --prose --fix --file note.md` to apply
the same corrections as `--diff`. The command scans the current file on each
run. It prints nothing on success and skips the replacement if nothing changes.
An excluded file, an unsafe input, or a failed write causes status 1.

To reject edits since your preview, record the input SHA-256 before running
`--diff`. Review the preview before running the last command. Keep the same
typolice version, options, and dictionaries. The digest covers only the input bytes.

```bash
digest=$(shasum -a 256 < note.md | cut -d ' ' -f 1)
typolice --prose --diff --file note.md
typolice --prose --fix --file note.md --expect-sha256 "$digest"
```

The digest must contain 64 hexadecimal digits. A mismatch causes status 1,
even if the file needs no corrections.

Use a trusted local directory and a file you own with owner read and write
permission. The restrictions for `--diff` also apply. Typolice refuses hard
links and special mode bits. It preserves the owner, group, and Unix permission
bits or stops before replacement. A replacement gets a new inode and
timestamps. A no-op keeps the original inode and modification time.
Reading can update the access time in either case.

Before writing corrections, Typolice checks both files for access control
lists and extended attributes. It refuses replacement if it detects either
or cannot inspect them. On macOS, it also refuses files with BSD flags
such as `hidden`. It allows `com.apple.provenance` only when the value
matches on both files. The operating system can hide metadata from the
current user. The check does not cover Linux filesystem-specific inode
flags. Use `--diff` when metadata must be retained, or on platforms
without `--fix`.

Typolice takes an advisory lock and writes a temporary file in the same
directory. It syncs the temporary file, reads it back, and checks the
SHA-256 digest against the corrections before closing it. It rechecks
the directory and input bytes before one atomic rename. It also rechecks
both files for changes in identity, permissions, modification time, and
status change time.

Avoid concurrent edits. A writer that ignores the lock can still change
a file between the final checks and the rename. A crash or a failed
identity check can leave a `.typolice-*` temporary file. Typolice does not
sync the directory after the rename.

## Check HTML

Use `--prose --format html` to check body text and the first `alt` label on each
`img`, `area`, or `input type="image"`. The file extension never selects a format.

```console
$ typolice --prose --format html '<a href="Github">Github</a><img alt="Github"><script>Github</script>'
Typo: Github, Preferred: GitHub
Typo: Github, Preferred: GitHub
Total typos found:  2
```

Typolice skips other attributes, comments, the document head, scripts, styles,
templates, code, preformatted text, and elements with the `hidden` attribute.
It reads standalone suppression comments outside those elements.
Inline prose protections still apply to URLs, commands, and code spans.

Each match stays within one text token or label. Tags and character references
such as `&amp;` interrupt a name. Locations refer to the original HTML bytes.
Typolice treats CDATA inside SVG and MathML as text. In regular HTML it
skips character references, including legacy forms such as `&copy`.
Typolice recognizes common omitted end tags. For example, in
`<ul><li hidden>Github<li>Github</ul>`, it checks only the second item.
The tokenizer does not evaluate CSS or run scripts. A missing required end
tag on a protected element can hide the rest of the document.

In Go, call `checker, err := typolice.NewProseChecker().WithFormat("html")`.
HTML suggestions always have `SafeToFix` set to `false`.

## Check Go comments

Use `--prose --format go` with a complete Go file. Typolice checks each
`//` or `/* ... */` comment separately. It skips identifiers, import paths,
string literals, cgo preambles, and directives such as `//go:build`,
`//go:generate`, `//line`, and `//nolint`.

```console
$ printf 'package p\nvar Gitlab = "Gitlab" // Gitlab\n' | typolice --prose --format go --stdin
Typo: Gitlab, Preferred: GitLab
Total typos found:  1
```

Prose exclusions such as URLs and inline code apply inside each comment.
Locations refer to the original bytes and physical lines, even with CRLF or
`//line` directives. Typolice parses the file without loading imports or
checking types. If parsing fails, the CLI exits with status 1 and omits
suggestions and parser details.

In Go, call `checker, err := typolice.NewProseChecker().WithFormat("go")`.
Use `CheckSource`, `Scan`, or `ScanLocated` to receive parse errors.
`Check` and `Diagnostics` return no findings on parse errors. Go comments always have
`SafeToFix` set to `false`.

## Check line comments in fragments

Use `--prose --format line-comments` for a fragment
that starts outside a string or comment and contains complete Go tokens.
Use LF or CRLF line endings. Typolice checks each `//` comment with an
ASCII space after the slashes, including comments after code.

```console
$ printf '    "ExampleConfiguration", // Edit: Typescript\n' | typolice --prose --format line-comments --stdin
Typo: Typescript, Preferred: TypeScript
Total typos found:  1
```

Typolice skips strings, block comments, and Go directives. Markdown
protections apply within each comment, including URLs, inline code, and
indented code. A code fence cannot span separate comments.

This mode uses Go lexical rules. It does not validate syntax or recognize
other languages' constructs such as JavaScript regular expressions.
For complete Go files, use [Go comments](#check-go-comments) to skip cgo
preambles. Tokenization errors stop the check with status 1 and no
findings for that input. Automatic fixes are disabled.

## Check Go string literals

Use `--prose --format go-strings` with a complete
Go file. The v0.1.0 release only checks Go comments with `--format go`.

```console
$ printf 'package p\nvar s = "Try Github" // Gitlab\n' | typolice --prose --format go-strings --stdin
Typo: Github, Preferred: GitHub
Total typos found:  1
```

Typolice checks each literal separately, even in concatenations. It skips
comments, import paths, and struct tags. It reads raw strings as written,
including carriage returns. For double-quoted strings, it decodes escapes
before checking prose and skips values that contain invalid UTF-8.
Locations and typo text refer to the original source. For example,
`Git\u0068ub` spans 11 bytes and suggests `GitHub`.

Use `--redact` if matches could reveal sensitive text. The same parse
errors and restrictions on automatic fixes apply as for [Go comments](#check-go-comments).

## Check JSON translations

Use `--prose --format json` with one UTF-8 JSON document. Typolice checks
each string value, including those in nested objects and arrays. It skips
object keys, numbers, booleans, and null.

```console
$ typolice --prose --format json '{"Github":"Github {{Github}}"}'
Typo: Github, Preferred: GitHub
Total typos found:  1
```

Typolice decodes escapes before checking URLs, Markdown code, and spellings.
It skips placeholders such as `{name}`, `{{name}}`, `${name}`, `$name`, and
`%(name)s`. It treats text inside a pair of braces as a placeholder, so
it can skip prose inside plural forms. It does not evaluate templates.
Suppression comments in one string cannot hide findings in another.

Locations and typo text refer to the original JSON. For example,
`Git\u0068ub` spans 11 bytes and suggests `GitHub`. Invalid JSON, invalid
UTF-8, or an unmatched surrogate escape causes exit status 1 without findings.

In Go, call `checker, err := typolice.NewProseChecker().WithFormat("json")`.
Use `CheckSource`, `Scan`, or `ScanLocated` to receive parse errors.
`Check` and `Diagnostics` return no findings on invalid input.
JSON suggestions always have `SafeToFix` set to `false`.

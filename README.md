# typolice

typolice is a tool to find typos in text.

## Installation

The examples below use the development version. From a checkout with Go 1.26.0
or newer, install the command and check which build is on your path.

```bash
go install ./cmd/typolice
typolice --version
```

Release builds print the injected version. Other builds report the Go module
version when available, or `dev` when built without version information.

The last release checked with `go install github.com/tetzng/typolice/cmd/typolice@latest`
was v0.0.2. It reads only the first argument as text and does not support
these flags, including `--version`. Run `go version -m "$(command -v typolice)"`
to identify that installation.

## Usage
```bash
$ typolice --text "AWS S3 is an object storage service."
Typo: AWS S3, Preferred: Amazon S3
Total typos found:  1

$ echo "Chat GPT is mentioned." | typolice --stdin
Typo: Chat GPT, Preferred: ChatGPT
Total typos found:  1

$ cat custom.json
{
  "My Service": ["MyService"]
}
$ typolice --dictionary custom.json --text "MyService ships soon."
Typo: MyService, Preferred: My Service
Total typos found:  1
```

Put flags before positional text. You can repeat `--text` and `--file` to check several inputs.
For example, use `typolice --text "VSCode" "Chat GPT"`.
After the first positional argument, typolice rejects double-dash options and known single-dash flags.
Use `--` to treat all following arguments as text, as in `typolice "Chat GPT" -- "--text"`.

To check an unsaved document, pipe its contents to `typolice --prose --stdin-filename README.md`.
The virtual path labels standard input when you check multiple inputs.
Typolice never opens that path. You can omit `--stdin`.
Use `--prose` for Markdown even when the name ends in `.md`.

### Check files in a repository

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
in the first 8 KiB also excludes a file. Use `--file` separately to check a
literal path without these filters. Omit text, stdin, and `--inspect` with
`--glob`.

If no text files match, typolice exits with status 1 and writes a message
to standard error. With `--summary`, it reports zero checked files and
exits with status 0. Exclusion counts omit the contents of skipped directories.

### Preview corrections

Run `--diff` on one prose file. The command leaves the file unchanged.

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
when available. Keep it private. Omit `--redact`, other report options, baselines,
result limits, `--fail-on`, and `--format`. Use a regular UTF-8 file up to 32 MiB
with no symbolic links in its path. Only tabs, LF, and CRLF are allowed as
control characters. Suppression warnings, conflicting edits, or changes to
other suggestions on a second scan cause status 1.

In Go, call `updated, err := checker.Preview(text)` on a prose checker.
Check the error before using the returned text.

### Apply one suggestion in an editor

Capture the buffer ID, its version, and its UTF-8 text together. Call
`checker.Diagnostics(text)` on a prose checker. When the user picks a
suggestion, keep its `Finding` and the version from that list. Read the
current text and version from the same buffer.

```go
selection := typolice.EditorSelection{Version: listedVersion, Finding: picked.Finding}
edit, err := checker.EditorEdit(currentText, currentVersion, selection)
```

On error, discard the selection. The method requires the same version and
an exact match for a safe correction. It checks the effect on other
suggestions just like `Preview`. It returns a single edit without writing
to disk. The line and columns start at zero. Columns count UTF-16 code
units and the end is exclusive.

For example, use Neovim's `changedtick` as the version. Keep the original
buffer ID and pass the returned fields to this Lua function. It checks the
version again just before the edit. Use `u` to undo.

```lua
local function apply_typolice(buf, edit)
    local api = vim.api
    if not api.nvim_buf_is_loaded(buf) or api.nvim_buf_get_changedtick(buf) ~= edit.Version then
        return false
    end
    local row = edit.Line
    local line = api.nvim_buf_get_lines(buf, row, row + 1, true)[1]
    local first = vim.str_byteindex(line, "utf-16", edit.Start)
    local last = vim.str_byteindex(line, "utf-16", edit.End)
    api.nvim_buf_set_text(buf, row, first, row, last, { edit.NewText })
    return true
end
```

### Apply corrections to one file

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
bits or stops before replacement. The replacement gets a new inode and timestamps.
Use `--diff` if you need to retain ACLs or extended attributes, or if your
platform lacks support for `--fix`.

Typolice takes an advisory lock and writes a temporary file in the same
directory. It syncs and closes that file, then rechecks the directory,
input identity, permissions, modification time, and bytes before one atomic
rename. Avoid concurrent edits. A writer that ignores the lock can still
change the file between the final checks and the rename. A crash can leave
a `.typolice-*` temporary file. Typolice does not sync the directory after
the rename.

### Check changed lines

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

### Report new suggestions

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

### Check large inputs

The default mode reads files and standard input in chunks. Matches can
cross chunk boundaries and line breaks. The checker preserves the original
bytes, including malformed UTF-8. There is no line length limit.

```bash
$ printf 'AWS S3\r\nChat GPT' | typolice --stdin
Typo: AWS S3, Preferred: Amazon S3
Typo: Chat GPT, Preferred: ChatGPT
Total typos found:  2
```

The CLI waits for all reads to succeed before printing results. It stores
each distinct suggestion once per input and a variable-length ID per hit.
With `--redact`, it also stores the distance between consecutive hits.
Memory use still grows with the number of matches. With `--prose`, the
checker reads each document in full because Markdown can span lines.

### Limit suggestions

Use `--max-results=N` to display the first N suggestions and count all
matches. Use `--stop-after=N` to stop at the Nth suggestion and skip later
inputs. Both flags take positive decimal integers. Omit them for no limit.

```bash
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
by a window. Prose mode checks the entire current document before reporting
its first match. A read error before the stop still discards all reports.

### Group repeated suggestions

Use `--summary` to see each input's count, then the count and first location of each distinct suggestion.
For example, if `a.md` contains `Github Github` and `b.md` contains `Github`, the report groups all three matches.

```bash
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

### Find a suggestion in the source

Use `--locations` to show the source, line, and column with each explanation.

```bash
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

### Check text in CI

Use `--jsonl` to write one JSON object per suggestion to standard output.
A clean check prints nothing. Errors, suppression warnings, and notices about result limits go to standard error.

```bash
$ printf 'Title\r\n🍎 Chat　GPT' | typolice --prose --jsonl --stdin-filename README.md
{"source":"README.md","start_byte":12,"end_byte":22,"line":2,"column":3,"typo":"Chat　GPT","preferred":"ChatGPT","rule":"spelling","severity":"high"}
```

`source` gives the file path, virtual path, or input label.
The byte range starts at zero and excludes `end_byte`.
`line` and `column` use the same units as `--locations`.
`typo` keeps the original whitespace. `severity` uses the configured confidence level.
With `--redact`, each object contains only an input label, `start_byte`, `rule`, and `severity`.

Use `--fail-on=high` to fail on high-confidence suggestions.
Use `--fail-on=review` to fail on any suggestion.
Both flags work with human-readable output and JSON Lines.

| Status | Meaning |
| --- | --- |
| 0 | The check succeeded and no suggestion met the selected threshold, or you omitted `--fail-on`. |
| 1 | The command failed, for example because it could not read a file or dictionary. |
| 2 | At least one suggestion met the `--fail-on` threshold. |

`--max-results` hides suggestions without changing the exit status.
With `--stop-after`, only suggestions found before the scan stops affect the status.
You cannot combine `--inspect` with `--jsonl` or `--fail-on`.

### Keep text out of logs

Use `--redact` to hide matches, replacements, input paths, and raw I/O errors.
Each suggestion shows its confidence, rule ID, and starting byte position, counted from one.
Multiple inputs keep numbered labels such as `file[2]`.
Redaction takes precedence over `--locations` and `--explain`. It also applies to `--inspect`.

```bash
$ printf 'Try Github' | typolice --redact --stdin
[high spelling] byte 5
Total suggestions: 1
```

Use standard input for sensitive text. Shell history and CI command traces can still record command arguments.

### Check plain text

Use `--prose` before positional arguments to check built-in names at word boundaries.
The default mode still reports literal substrings and overlaps.

```bash
$ typolice --prose "myGithubClient、GithubでCHATGPTとAWS EC2 Auto Scalingを使う。"
Typo: Github, Preferred: GitHub
Typo: CHATGPT, Preferred: ChatGPT
Typo: AWS EC2 Auto Scaling, Preferred: Amazon EC2 Auto Scaling
Total typos found:  3
```

Prose mode accepts Japanese text next to a name. Latin letters, digits, and underscores block a match.
It ignores ASCII case for built-in names. The aliases `GCP` and `Google Cloud Platform` require exact spelling.
Spaces can repeat or disappear at allowed breaks, as in `Chat　GPT`, `Git Hub`, and `VSCode`.
Ordinary, nonbreaking, and full-width spaces count. Tabs and newlines separate names.
Only registered names accept punctuation variants or alternate AWS and Amazon prefixes.

The earliest match wins. At the same position, the longest name wins.
A correct name protects its entire range without a warning.
By default, custom aliases match exact substrings, even inside identifiers.
For the same range, the last matching dictionary overrides the built-in suggestion.

Two optional flags change how prose mode compares text and aliases.
Use either flag or both.

- `--fold-width` compares fullwidth ASCII letters and digits with their ASCII forms.
  It leaves halfwidth kana, punctuation, and keycap emoji alone.
- `--nfc` applies Unicode NFC. For example, a custom alias `Café` also matches
  `Cafe` followed by the combining acute accent U+0301.

```bash
$ typolice --prose --fold-width --explain "ＧｉｔＨｕｂ"
[review spelling] "ＧｉｔＨｕｂ" -> "GitHub" (Unicode spelling)
Total suggestions: 1
```

Typolice folds width before NFC. It never applies NFKC.
Dictionary precedence and rule IDs use the comparison spelling.
Two aliases in one dictionary cannot have the same comparison spelling.
Preferred forms, `allow` entries, suppression comments, and reported ranges keep their original spelling or bytes.
A match whose spelling changed during comparison defaults to `review` and cannot qualify for automatic fixes,
even if a project sets its confidence to `high`.

In Go, set `typolice.Project{FoldWidth: true, NFC: true}` and call `project.NewChecker(true, overlays...)`.
Both options require prose mode.

Use `--prose --check-glyphs` to review lookalikes and invisible characters in built-in names.
In Go, set `typolice.Project{CheckGlyphs: true}` and call `project.NewChecker(true)`.

```bash
$ typolice --prose --check-glyphs --explain "0penAI"
[review glyph] "0penAI" -> "OpenAI" (digit/letter lookalike U+0030 at byte 0 of match)
Total suggestions: 1
```

The `glyph` rule checks for these characters.

- Zero-width spaces and joiners, word joiners, soft hyphens, and U+FEFF inside a name.
- U+2010 through U+2014, U+2212, and U+FF0D in place of an ASCII hyphen, as in `AWS X‑Ray`.
- `0` in place of `O`, `O` in place of `0`, and `1` in place of `I` or `l` when the next letter is unambiguous.

The rest of the name must match a preferred spelling, including spaces, apart from ASCII case and any enabled Unicode comparisons.
Custom aliases keep their usual precedence. Use `--explain` to see the first suspect character
and its zero-based byte offset within the original match. Glyph suggestions always require review,
even if you set `"glyph": "high"`. They never qualify for automatic fixes.

For ordinary prose, use `typolice.NewProseChecker(overlays...)` with `Check` or `Findings`.
Offsets refer to the original bytes. Malformed UTF-8 interrupts a built-in name.
Prose mode skips ASCII URLs, email addresses, mentions, and paths with slashes or backslashes.
It also skips common host and file suffixes such as `github.com` and `github.md`.
Spaces and Japanese characters end these spans, even in quoted paths.
For single-line Markdown links, it checks the label and skips the parenthesized destination.
These exclusions apply to custom aliases too.

By default, prose mode skips Markdown code in all inputs. An open backtick or tilde fence
protects the rest of the document until a matching fence of at least the same length.
A tab or four leading spaces mark a code line. Inline code can span lines within a paragraph.
An unmatched inline backtick run leaves the following text visible.
The code scanner does not parse nested lists or block quotes.

With `--prose --explain`, `# GITHUB` and `> Gitlab` get `review`. In body text, `GITHUB` gets `high`.
This applies to lines marked with `>` and all-caps headings that start with one to six hashes and a space or tab.
Prose mode recognizes a single word fragment in `*` or `**`.
It reports `Git**hub**` for review and accepts `Git**Hub**`.
These suggestions keep the original byte ranges and never qualify for automatic fixes.

Prose mode skips commands such as `aws s3 cp local s3://bucket/` and
`npm install typescript`. It still checks `aws s3` on its own.
It recognizes common AWS CLI operations, `npm install`, and `npm i`.
A line that starts with a `$` or `%` prompt can use any command.
Pipelines can also start with `echo`, `cat`, or `printf`.
A comma, a semicolon, or a line break separates the command from the next sentence.
Use inline code for complex shell syntax or ambiguous arguments.

It also skips package references such as `@scope/typescript`, `typescript@5`,
`import ts from "typescript"`, `require("typescript")`, and `from openai import Client`.

### Check developer names for a document date

Use `--prose --glossary developer` to check product names. Add `--as-of YYYY-MM-DD`
for older documents. The default date is the bundled snapshot, 2026-12-26.

```bash
$ typolice --prose --glossary developer "Postgre SQL and dockercompose"
Typo: Postgre SQL, Preferred: PostgreSQL
Typo: dockercompose, Preferred: Docker Compose
Total typos found:  2

$ typolice --prose --glossary developer --as-of 1995-12-31 "postgres95 and postgresql"
Typo: postgres95, Preferred: Postgres95
Total typos found:  1
```

The [glossary](https://github.com/tetzng/typolice/blob/main/internal/prose/glossary.go) records each source, check date, and coverage period.
These dates define when typolice checks a spelling. They do not specify product launch dates.

- In 1995, check `Postgres95`. Skip the 1996 transition year.
- From 1997, check `PostgreSQL`. Typolice never suggests replacing `Postgres95` with `PostgreSQL`.
- From 2020, also check `MySQL`, `SQLite`, and `Docker Compose`.

The date affects only the glossary. Lowercase `mysql` and `docker compose` can be commands.
Their suggestions require review and never qualify for automatic fixes.
Use Markdown code spans to skip commands such as `docker compose up`.
The glossary uses the prose spelling rules even when the project disables the general dictionary.
Project exemptions and dictionaries still apply. Use `--inspect` to see which dictionary wins.

In Go, call `(typolice.Project{Glossary: "developer", AsOf: "1995-12-31"}).NewChecker(true)`.
Omit `AsOf` to use the snapshot date.

### Check acronyms in one document

Use `--prose --check acronym` to compare a name with the uppercase acronym in parentheses.
Repeat `--check` to enable more checks. Repeating the same name has no effect.

```bash
$ typolice --prose --check acronym --explain "Amazon Simple Storage Service (SQS) API interface"
[review acronym] "SQS" -> "S3" (Amazon Simple Storage Service is abbreviated as S3)
[review acronym-redundancy] "API interface" -> "API" (the last word repeats part of the acronym)
Total suggestions: 2
```

The check recognizes these exact names in a single prose span.

- Amazon Simple Storage Service (S3)
- Amazon Simple Queue Service (SQS)
- Google Cloud Platform (GCP)
- Application Programming Interface (API)
- Personal Identification Number (PIN)

A valid definition accepts the acronym there and later in the same input.
For example, `Google Cloud Platform (GCP)` keeps the historical name review
and stops expansion suggestions for subsequent `GCP` mentions.
Earlier mentions and other files keep their usual checks.
In JSON, each translation string starts a new scope.
Explicit dictionary aliases still win. `--abbreviations=false` only disables expansion suggestions.

Plain output counts `API interface` and `PIN number` separately as style suggestions.
Both acronym rules require review and never qualify for automatic fixes.
In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleAcronym)`.

### Check repeated words

Use `--prose --check repeated-word` to review adjacent words with identical spelling and case.

```bash
$ typolice --prose --check repeated-word --explain "Read the the GitHub GitHub guide."
[review repeated-word] "the the" -> "the" (the same word appears twice)
[review repeated-word] "GitHub GitHub" -> "GitHub" (the same word appears twice)
Total suggestions: 2
```

The check compares words made of ASCII letters separated by spaces or tabs.
It reports the first pair in each run. Punctuation, table cell boundaries, and line breaks end a run.
The check skips paired quotes on one line, lines marked with `>`, and bracketed text such as Markdown link labels.
Straight quotes after a digit or a Latin letter do not start a quote.
An apostrophe in a decade such as `'90s` also leaves the next words visible.
After whitespace, a straight quote before text or an ellipsis starts a new quote.
A single sentence separator followed by whitespace or the end of a span can also follow a closing quote.
In HTML, quotation marks such as `&quot;` also delimit quotes. Each image label has its own quote scope.
In JSON, quotes inside one decoded value have no effect on other values.
It also skips common deliberate repetitions of `had`, `that`, `very`, `so`, `no`, and `bye`.
Dictionary matches take precedence. For example, `Github Github` still produces two spelling suggestions.
When `near-spelling` is enabled, `GtiHub GtiHub` also produces two spelling suggestions.
Repeated words never qualify for automatic fixes.
In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleRepeatedWord)`.

### Check HTML

Use `--prose --format html` to check body text and the first `alt` label on each
`img`, `area`, or `input type="image"`. The file extension never selects a format.

```bash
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

### Check Go comments

Use `--prose --format go` with a complete Go file. Typolice checks each
`//` or `/* ... */` comment separately. It skips identifiers, import paths,
string literals, cgo preambles, and directives such as `//go:build`,
`//go:generate`, `//line`, and `//nolint`.

```bash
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
Use `Scan` or `ScanLocated` to receive parse errors. The methods that accept
a string return no findings on parse errors. Go comments always have
`SafeToFix` set to `false`.

### Check JSON translations

Use `--prose --format json` with one UTF-8 JSON document. Typolice checks
each string value, including those in nested objects and arrays. It skips
object keys, numbers, booleans, and null.

```bash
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
Use `Scan` or `ScanLocated` to receive parse errors. Other methods return
no findings on invalid input. JSON suggestions always have `SafeToFix` set
to `false`.

### Keep a spelling in an example

With `--prose`, put each directive on its own line outside Markdown code.
Name one [rule](#share-project-settings) and give a reason after ` -- `.

```markdown
<!-- typolice:ignore-next-line spelling -- show the original typo -->
Chat GPT

Chat GPT

<!-- typolice:ignore-start spelling -- quote the old guide -->
Github
Gitlab
<!-- typolice:ignore-end spelling -->
```

Typolice reports only the second `Chat GPT`. A blank line counts as the next line.
Use the same rule ID at both ends of a range. Other rules still apply.
An unknown rule, missing reason, nested directive, or missing or mismatched end
leaves the affected text open to checks.

After you correct the first example, the CLI prints `Line 1: unused suppression`.
It reports invalid and unused directives separately from suggestions and omits the reasons.
Literal mode treats comments as ordinary text.

In Go, `checker.CheckDocument(text)` returns the same diagnostics as `checker.Diagnostics(text)`
and a separate slice of `SuppressionIssue` values with one-based line numbers.

## Check several documents in Go

Create one checker and reuse it across documents. The CLI does this for every invocation.
The checker takes a snapshot of its dictionaries and supports concurrent calls.

```go
checker := typolice.NewChecker(map[string][]string{"My Service": {"MyService"}})
for _, document := range documents {
    results := checker.Check(document)
    fmt.Println(results)
}
```

The zero value and `typolice.Run` share a built-in matcher after the first check.
A checker with custom dictionaries holds its own matcher.

Use `checker.Scan` with an `io.Reader` to process diagnostics in byte order.
It reports whether the input contains a non-space character and returns
any suppression issues. Invalid UTF-8 counts as non-space.
A read or callback error stops the scan. Previous callbacks may have run.

```go
_, _, err := checker.Scan(os.Stdin, func(d typolice.Diagnostic) error {
	_, err := fmt.Printf("%d..%d %s\n", d.Start, d.End, d.Reason)
	return err
})
if err != nil {
	return err
}
```

## Explain suggestions

Use `--explain` with either matching mode. Each line shows the confidence, rule ID, and reason for one suggestion.

```bash
$ typolice --prose --explain "gIt hUb, an open AI model, GCP, Google Cloud Platform"
[high spelling] "gIt hUb" -> "GitHub" (letter case and extra space)
[review ambiguous] "open AI" -> "OpenAI" (check whether this refers to the company)
[review abbreviation] "GCP" -> "Google Cloud" (expand the abbreviation if your style guide requires it)
[review rename] "Google Cloud Platform" -> "Google Cloud" (keep the former name in historical references)
Total suggestions: 4
```

Use `--abbreviations=false` to keep `GCP`. An explicit custom alias still wins.
Custom rules and ambiguous names such as `Open AI` need review by default.
Suggestions leave the input unchanged. By default, typolice exits with status 0 even when it finds typos.

In Go, call `checker.Diagnostics(text)` to get each `Finding` with its `RuleID`, `Confidence`, `SafeToFix`, and `Reason`.
Only high-confidence prose matches qualify for a fix. Literal matches can overlap or fall inside identifiers.
Use `checker.WithoutAbbreviations()` to accept abbreviations without changing the original checker.

## Share project settings

Pass `--config .typolice.json` once to use one file for the whole command.
Typolice never searches the working directory or input directories for settings.
Without `--config`, it uses both built-in dictionaries and any command-line dictionaries.

```json
{
  "builtins": ["general"],
  "allow": {"VS Code": ["VSCode"]},
  "rules": {"abbreviation": "off", "spelling": "review"}
}
```

```bash
$ typolice --config .typolice.json --explain "AWS S3 VSCode GCP Github"
[review spelling] "Github" -> "GitHub" (letter case)
Total suggestions: 1
```

All fields are optional. Use a single UTF-8 JSON object up to 64 KiB.
Typolice rejects unknown and duplicate keys.

| Field | Meaning |
| --- | --- |
| `builtins` | List `"general"`, `"aws"`, both, or `[]` for custom dictionaries only. |
| `dictionaries` | List project dictionaries in order, e.g. `["team.json", "docs/style.json"]`. |
| `jaUsage` | Map preferred forms to exact Japanese examples for [`--check ja-usage`](#review-japanese-usage). |
| `allow` | Map each preferred form to accepted aliases. Both sides must match exactly, even with `--prose`. |
| `rules` | Set a rule to `"off"` to suppress it or to `"review"` or `"high"` to change its confidence in `--explain`. |
| `exclude` | List exact paths such as `["docs/generated.md"]`. Glob patterns and directory prefixes have no special meaning. |

Use slash-separated paths relative to the config directory for `dictionaries` and `exclude`.
Omit `.` and `..` path segments. Project dictionaries must be regular files inside that directory.
Command-line paths are relative to the working directory.
Typolice compares cleaned absolute paths for `--file`, `--glob` candidates, and `--stdin-filename` before reading them.
If all explicit inputs are excluded, it exits with status 0 and prints nothing unless you request `--summary`.

For each alias, the last dictionary wins. Typolice loads built-ins first, then project dictionaries,
then `--dictionary` and `--dict` in command-line order. Project and command-line dictionaries share
the [custom dictionary limits](#custom-dictionary-limits). Typolice applies exemptions to the winning
mapping. An explicit command-line alias always wins over project rules and allowances.
`--abbreviations=true` re-enables a disabled abbreviation rule.

In prose mode, typolice chooses the longest active match at the earliest position.
For example, if you allow a project alias `Github Team`, typolice can still suggest `GitHub` for `Github`.
Allowing an override of `Github` itself keeps the built-in suggestion disabled.
Setting `"abbreviation": "off"` lets a custom `GC` alias match inside `GCP`.
Using `--abbreviations=false` or `checker.WithoutAbbreviations()` keeps `GCP` intact unless a custom alias matches it exactly.

Rule IDs are `spelling`, `aws-prefix`, `abbreviation`, `rename`, `ambiguous`, `custom`, `glyph`, `acronym`, `acronym-redundancy`, `near-spelling`, `consistency`, `katakana`, `repeated-word`, `protocol`, `release-version`, `unit-case`, `unit-space`, `unit-compact`, `ja-space`, `ja-compact`, `ja-punctuation`, `ja-punctuation-style`, `brackets`, `ja-usage`, `ja-particle`, `counter-space`, and `counter-compact`.
Lowering confidence prevents a fix. Raising confidence never makes a suggestion eligible for a fix.

In Go, use `typolice.Project` with decoded dictionaries. Its `Allow` map takes an alias as the key
and a preferred form as the value. Call `project.NewChecker(true, overrides...)` for prose mode
or pass `false` for literal mode. The checker snapshots the project and validates active mappings.

### Inspect one alias

Use `--inspect` to see which dictionary and rule win for one whole alias.
Pass the same settings you use for a normal check, including `--prose` for generated variants.
Omit text, files, and stdin.

```bash
$ echo '{"Team":["AWS S3"]}' > team.json
$ echo '{"Local":["AWS S3"]}' > local.json
$ typolice --dictionary team.json --dict local.json --inspect "AWS S3"
literal (last wins): aws < --dictionary 1 < --dictionary 2
[review custom] "AWS S3" -> "Local" (custom dictionary entry)
```

The first line lists matching dictionaries in order. Project and command-line numbers each start at one.
The second line shows the same suggestion as `--explain` or explains the exemption.
A disabled built-in dictionary and a missing whole-alias match each get a separate message.
Inspection ignores partial matches and exits with status 0 even when no suggestion applies.

## Custom dictionaries

Save one UTF-8 JSON object per file. Each key is a preferred form.
Its value is a nonempty array of aliases. Use nonblank strings for both.
Within a file, list each preferred form and each alias only once.
An alias cannot equal its own preferred form.

Repeat `--dictionary` or `--dict` to override individual aliases.
The last file that lists an alias takes precedence over earlier files and the built-in dictionaries.

```bash
$ echo '{"Team":["AWS S3","aws-3"]}' > team.json
$ echo '{"Local":["AWS S3"]}' > local.json
$ typolice --dictionary team.json --dict local.json "AWS S3, aws-3"
Typo: AWS S3, Preferred: Local
Typo: aws-3, Preferred: Team
Total typos found:  2
```

If a dictionary is invalid, typolice exits with status 1 before scanning any text.
For errors within one JSON file, it reports the file and a one-based entry or byte position on standard error.

After applying all overrides, the CLI rejects chains such as `A -> B -> C` and cycles such as `A -> B -> A`.
Point each alias directly at its final preferred form. For example, use `{"C":["A","B"]}` for the chain above.

The CLI reports a full cycle if one exists. Otherwise, it reports two consecutive steps in a chain.
Each step identifies a built-in file or the custom dictionary number in command-line order.
To find `sorted key 2, alias 1`, sort the decoded keys by UTF-8 byte order and check the first alias under the second key.
All numbers start at one. These errors omit the dictionary text.

In Go, call `typolice.ValidateOverlays(overlays...)` to check for alias conflicts, chains, and cycles.
For prose, use `typolice.ValidateProseOverlays(overlays...)` to include generated matches that span the whole preferred form.
`RunWithOverlays` still reports single-step suggestions without running this check.

### Import a project glossary

Export a UTF-8 CSV file with the header `preferred,alias` or `preferred,alias,id`.
Give each human spelling its own row. Repeat the preferred name for each alias.
The optional `id` column holds a machine identifier. Typolice ignores it when building the dictionary.

```csv
preferred,alias,id
Orbit Desk,OrbitDesk,orbit_desk
Orbit Desk,Orbit desk,orbit_desk
```

Use `--import-glossary` alone. Typolice writes a candidate dictionary to standard output.
The shell opens the output file, so use a new path and enable overwrite protection.

```bash
$ (set -C; typolice --import-glossary products.csv > candidate.json)
glossary line 2: sorted key 1, alias 1
glossary line 3: sorted key 1, alias 2
$ cat candidate.json
{"Orbit Desk":["OrbitDesk","Orbit desk"]}
$ typolice --dict candidate.json --inspect OrbitDesk
literal: --dictionary 1
[review custom] "OrbitDesk" -> "Orbit Desk" (custom dictionary entry)
```

Review the JSON before you use it. Standard error links each alias to its CSV line.
Keys sort by UTF-8 byte order. Aliases keep their row order.
Typolice rejects duplicate aliases, whole-alias matches in the built-in literal dictionaries,
chains, and cycles. It does not load project dictionaries or prose rules during import.

Use a regular file up to 256 KiB. Fill every field without surrounding spaces or control characters.
The [custom dictionary limits](#custom-dictionary-limits) also apply to the generated JSON.

### Custom dictionary limits

The CLI counts all custom files together, including repeated files and aliases that later files override.
It checks these limits before it builds the matcher.

| Resource | Maximum |
| --- | ---: |
| JSON files, including whitespace | 256 KiB |
| Aliases | 2,048 |
| UTF-8 bytes across all decoded aliases | 24 KiB |
| UTF-8 bytes in one decoded alias | 128 |

For comparison, the built-in dictionaries contain 1,123 aliases totaling 21,431 bytes.
The longest alias takes 43 bytes. The built-in dictionaries use 38,448 bytes of JSON.
These limits apply only to CLI overrides. They exclude built-in dictionaries and maps passed to `RunWithOverlays`.

The literal matcher scans each window backward with a reverse Aho-Corasick trie.
Adjacent windows overlap enough to recognize the longest alias.
The transition table has one row per distinct nonempty
alias suffix plus the root. Each distinct byte adds a column, and one
column is reserved for unknown bytes. The built-in aliases use 61 columns.
Custom dictionaries can add both rows and columns. See the
[index comparison](docs/performance.md#literal-index-size) for measurements.

## Development

Use the [Go version in CI](https://github.com/tetzng/typolice/blob/main/.github/workflows/ci.yml) and install [arbitre 3.1.0](https://github.com/jdx/arbitre/releases/tag/v3.1.0)
and [golangci-lint 2.16.0](https://github.com/golangci/golangci-lint/releases/tag/v2.16.0).
Install govulncheck and put your Go binary directory on `PATH`.

```bash
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
```

Run `make check` before opening a pull request.
Use `make fmt` to format Go code and `make lint` to run the Go and workflow linters.
Use `make security` to check for known vulnerabilities against the [Go vulnerability database](https://go.dev/doc/security/vuln/).
Use `make lint-actions` to check only GitHub Actions and Dependabot configuration.

Run `make fuzz` to compare overlapping matches with a byte-by-byte search and check prose match ranges.
`make check` runs each target for three seconds. To run the overlap check longer, use
`go test -fuzz=FuzzLiteralFindings -fuzztime=1m .`.

Run `make bench` to measure matcher construction, search, complete checks, and CLI runs over one or ten files.
The CLI benchmark includes process startup. Its allocation counts cover the test harness only.
`make check` runs each benchmark once with `make bench-smoke` to verify the results.
Use repeated local runs for timing comparisons.

### Review built-in names

Edit [data/preferred.json](https://github.com/tetzng/typolice/blob/main/data/preferred.json) to change prose mode.
Add each spelling once. Use `services` for names that accept both AWS and Amazon prefixes.
Use `general` for other names. The matcher derives case and spacing variants.
Keep `data/format_variants.json` and `data/aws_service_names.json` frozen for the default literal mode.

Compare two repository directories with the current prose matcher.
For example, extract the base revision and compare it with your working tree.

```bash
base=$(mktemp -d)
git archive HEAD data | tar -x -C "$base"
go run ./internal/dictcheck "$base" .
```

The report lists removed and added names, then inputs whose corrections changed.
Each correction shows its start and exclusive end byte offsets and the suggested spelling.
The tool checks the base's literal aliases, both sets of preferred names, and sample case, spacing, and prefix variants.
If the base predates `preferred.json`, the tool reads names from the literal dictionary keys.
Reordering names produces no output. Conflicts stop the comparison and return a nonzero status.
Both sides use the same code, so run `go test ./...` separately to check changes to the matching rules.

## Review spelling mistakes in names

Use `--prose --check near-spelling` to review a swapped pair of adjacent letters,
a missing letter, or a doubled letter.

```bash
$ typolice --prose --check near-spelling --explain "GtiHub, TypeScipt, and GitHubb."
[review near-spelling] "GtiHub" -> "GitHub" (adjacent letters swapped)
[review near-spelling] "TypeScipt" -> "TypeScript" (missing letter)
[review near-spelling] "GitHubb" -> "GitHub" (doubled letter)
Total suggestions: 3
```

The check uses active built-in names of 6 to 32 ASCII letters, including names from the selected glossary.
It preserves case and requires a lowercase letter and a capital after the first character.
This reduces false alarms in ordinary prose but misses some typos, such as `Gitub`.
Dictionary matches take precedence. If more than one name fits, the check stays silent.
Every suggestion requires review and never qualifies for an automatic fix.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleNearSpelling)`.

## Review protocol names and release versions

Use `--prose --check protocol` to review the exact spellings `HTTP 2` and `OAuth2.0`.
Use `--prose --check release-version` to review a double dot in a two-part version
or a space after `v` in a three-part version.

```bash
$ printf 'HTTP 2 and OAuth2.0\nRelease: v1..2\nVersion: v 1.2.3\n' | typolice --prose --check protocol --check release-version --explain --stdin
[review protocol] "HTTP 2" -> "HTTP/2" (protocol notation)
[review protocol] "OAuth2.0" -> "OAuth 2.0" (protocol notation)
[review release-version] "v1..2" -> "v1.2" (release version notation)
[review release-version] "v 1.2.3" -> "v1.2.3" (release version notation)
Total suggestions: 4
```

The release check requires a line with the label `Release:`, `Release version:`, or `Version:`
and a single version. It ignores label case. It skips ordinary decimals and versions in sentences.
Dictionary matches take precedence. Both checks require review and never qualify for automatic fixes.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleProtocol, typolice.RuleReleaseVersion)`.

## Review unit symbols and spacing

Use `--prose --check unit-case` to compare a unit symbol with its name in parentheses.
Check the intended meaning before editing. The written name could be wrong.

```bash
$ typolice --prose --check unit-space --check unit-case --explain "Wait 100ms. Limit 10 Mb (megabytes). Delay 20 MS (milliseconds)."
[review unit-space] "100ms" -> "100 ms" (unit spacing)
[review unit-case] "10 Mb" -> "10 MB" (verify the symbol against the written unit)
[review unit-case] "20 MS" -> "20 ms" (verify the symbol against the written unit)
Total suggestions: 3
```

The case check distinguishes `MB` (megabytes) from `Mb` (megabits), and `ms` (milliseconds) from `MS` (megasiemens).
It leaves a symbol alone without a written name. A case conflict takes priority over spacing.

Choose at most one unit spacing check. Use `--check unit-space` for `100 ms` or `--check unit-compact` for `100ms`.
These checks keep the number and symbol unchanged. They skip `MS` without a written name.
All three checks require a standalone unsigned integer and zero or one ASCII space.
They skip decimals, grouped numbers, and common command and configuration syntax.
Dictionary matches take precedence. Every suggestion requires review and never qualifies for an automatic fix.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleUnitCase, typolice.RuleUnitSpace)`.
Use `typolice.RuleUnitCompact` for the opposite convention.

## Review spacing in Japanese text

Use `--prose` and select each convention with `--check`. Use `--locations` to see leading and trailing spaces.

```bash
$ typolice --prose --check ja-space --check counter-space --check ja-punctuation --locations "GitHubを使う。3件、Go 1.25、「 GitHub 」"
arg[1]:1:1: [review ja-space] "GitHub" -> "GitHub⟨space⟩" (Japanese and Latin word spacing)
arg[1]:1:11: [review counter-space] "3件" -> "3⟨space⟩件" (Japanese counter spacing)
arg[1]:1:22: [review ja-punctuation] "「⟨space⟩" -> "「" (Japanese punctuation spacing)
arg[1]:1:30: [review ja-punctuation] "⟨space⟩」" -> "」" (Japanese punctuation spacing)
Total suggestions: 4
```

- Choose `ja-space` for `GitHub を使う` or `ja-compact` for `GitHubを使う`.
  These checks look for ASCII words next to kanji, hiragana, or katakana.
  The dictionary handles spaces inside names such as `Git Hub`.
- Choose `counter-space` for `3 件` or `counter-compact` for `3件`.
  The checks recognize unsigned ASCII integers before `件`, `個`, `人`, `本`, `枚`, `台`, and `回`.
  They skip versions such as `Go 1.25`.
- Use `ja-punctuation` to flag ASCII spaces inside `「」`, `『』`, `（）`, `【】`, `〈〉`, and `《》`,
  or before `、`, `。`, `！`, and `？`. Each side of a quotation gets its own suggestion.

Word and counter checks compare zero and one ASCII space. You can select one policy from each pair.
All five checks skip protected text such as inline code. They require review and never qualify for automatic fixes.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleJASpace, typolice.RuleCounterCompact, typolice.RuleJAPunctuation)`.
Use `typolice.RuleJACompact` and `typolice.RuleCounterSpace` for the opposite conventions.

## Review inconsistent names in one document

Use `--prose --check consistency --locations` to see both spellings, their counts,
and each occurrence. For example, save `{"builtins":[]}` in `consistency.json`
to check consistency alone. This also disables the usual suggestion for a lone `Open AI`.

```bash
$ typolice --config consistency.json --prose --check consistency --locations "OpenAI and Open AI"
arg[1]:1:1: [review consistency] "OpenAI" (consider OpenAI (1) or Open AI (1) for your dictionary)
arg[1]:1:12: [review consistency] "Open⟨space⟩AI" (consider OpenAI (1) or Open AI (1) for your dictionary)
Total suggestions: 2
```

The check also finds names outside the dictionary, such as `FooBar` and `Foo Bar`.
It compares two capitalized ASCII words with and without one ordinary space.
The second word can be an uppercase acronym. Letter case must match.
Both forms must appear in the same input or the same JSON string value.
Markdown code and link destinations do not count.

Counts include non-overlapping occurrences before suppressions. If both `FooBar`
and `BarBaz` appear, `Foo Bar Baz` contributes one `Foo Bar`. If only `BarBaz`
appears, it contributes one `Bar Baz`.
Dictionary suggestions take priority where ranges overlap.
Choose the spelling for your project and add the other form as an alias in
[your dictionary](#custom-dictionaries). Typolice never picks a winner by frequency.
JSON Lines includes the counts in `reason` and omits `preferred`.
With `--redact`, the report hides both names and the reason.

In Go, call `checker.WithChecks(typolice.RuleConsistency)` and read
`Diagnostic.Reason`. These reviews leave `Preferred` empty and `SafeToFix` false.

### Compare katakana spellings

Use `--prose --check katakana` to review mixed spellings in one input or JSON string value.

```bash
$ typolice --prose --check katakana --locations "サーバとサーバー"
arg[1]:1:1: [review katakana] "サーバ" (consider サーバ (1) or サーバー (1) for your dictionary)
arg[1]:1:5: [review katakana] "サーバー" (consider サーバ (1) or サーバー (1) for your dictionary)
Total suggestions: 2
```

The check compares whole runs of katakana. It ignores one final long vowel mark
(`ユーザ` and `ユーザー`), internal middle dots (`クラウドサービス` and `クラウド・サービス`),
and width (`ｸﾗｳﾄﾞ` and `クラウド`). Locations include the original halfwidth voicing marks.
With three or more spellings, each review shows that spelling's count and the number of distinct forms.

The check skips custom aliases and katakana runs in your dictionary's preferred names.
A single spelling produces no review. Typolice never chooses a preferred form or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleKatakana)`.

## Review Japanese usage

Use `--prose --check ja-usage` to find mixed spellings of `申し込み` and `申込み`.
Both forms must appear in the same input or JSON string value.
The check reports both forms without picking a winner.
It skips quoted labels such as `「申込み」` and names immediately followed by `ボタン`.

To check your team's wording, save examples in `team.json`.

```json
{
  "jaUsage": {
    "確認してください": ["確認して下さい"],
    "GitHub": ["ギットハブ"]
  }
}
```

```bash
$ typolice --config team.json --prose --check ja-usage --locations "ギットハブで確認して下さい。"
arg[1]:1:1: [review ja-usage] "ギットハブ" -> "GitHub" (project usage example)
arg[1]:1:7: [review ja-usage] "確認して下さい" -> "確認してください" (project usage example)
Total suggestions: 2
```

Register a phrase for each use. Typolice matches exact examples and leaves `水を下さい` alone.
An example must contain Japanese text. Bare `下さい` and `ください` are invalid because their role depends on context.
The check skips paired quotes and parentheses on the same line, including
HTML quotation marks written as character references. An unmatched opening
mark leaves the rest of the line available for review.
It also skips adjacent readings such as `ギットハブ（GitHub）` and explanations such as `ギットハブと読む`.
These checks use nearby words and punctuation. They cannot infer grammar or verify the labels in your UI.

The examples share the [custom dictionary limits](#custom-dictionary-limits).
Ordinary dictionaries take priority. All `ja-usage` suggestions require review.
In Go, set `Project.JAUsage`, call `project.NewChecker(true)`, then call `checker.WithChecks(typolice.RuleJAUsage)`.

## Review punctuation and brackets

Use either check on its own or run both together.

```bash
$ typolice --prose --check ja-punctuation-style --check brackets --locations "例、次．（GitHub)"
arg[1]:1:4: [review ja-punctuation-style] "．" (paragraph mixes 、。 and ，．)
arg[1]:1:12: [review brackets] ")" (brackets differ in width)
Total suggestions: 2
```

`ja-punctuation-style` reports the first switch between `、。` and `，．` in each paragraph.
It ignores ASCII punctuation, numeric separators such as `３．１４`, and dots in names such as `Node.js`.
It also skips punctuation inside `「」`, `『』`, and `【】` so UI labels can keep their wording.

`brackets` checks nested pairs of `()`, `（）`, `[]`, `［］`, `「」`, `『』`, `【】`, `〈〉`, and `《》`.
It distinguishes mixed widths, unclosed brackets, and unmatched closing brackets.

Both checks start over at blank lines, fenced code blocks, and each JSON string value.
In HTML, common block elements separate paragraphs. Blank lines in the HTML source have no effect.
They skip Markdown code and math delimited by `$…$`, `$$…$$`, `\(…\)`, or `\[…\]`.
Keep single dollar signs next to their formula, without inner spaces.
A dollar followed by a digit cannot close inline math, so prices such as $5 and $10 remain visible.
Escape literal dollar signs in ambiguous text. These delimiters are a heuristic for common notation.
A pair can enclose inline code. Neither check chooses a replacement or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleJAPunctuationStyle, typolice.RuleBrackets)`.

## Review repeated Japanese particles

```bash
$ typolice --prose --check ja-particle --locations "設定をを変更する"
arg[1]:1:3: [review ja-particle] "をを" (possible repeated object particle)
Total suggestions: 1
```

This check looks for exactly two adjacent `を` after at least two kanji or katakana characters
and before common actions such as `変更する`, `保存します`, and `開く`.
It skips paired quotes, Markdown code, math, and matching project names.
It also skips HTML `q` and `blockquote` text and simple Markdown `>` paragraphs
with unmarked continuation lines. Use a blank line to end a quoted paragraph.
Other particles can start a word, as in `母ははじめに`, so the check leaves them alone.
It uses a short list of verb forms and cannot identify every name or intentional repetition.
Review the pair in context. Typolice never suggests a deletion or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleJAParticle)`.

## License

typolice uses the [MIT license](LICENSE). Include [third-party notices](THIRD_PARTY_NOTICES.txt) with binary distributions.

When you update dependencies, run `go mod download` and `make licenses`.
Review the license terms and any additional notices before updating `THIRD_PARTY_NOTICES.txt`.
The check compares the Go license and the root `LICENSE` of each module used to build the CLI with the bundled text.

## Author

tetzng

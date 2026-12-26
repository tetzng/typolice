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

## Reference

- [CLI flags, file selection, reports, and fixes](docs/cli.md)
- [Project settings and suppressions](docs/configuration.md)
- [Rules, examples, and ways to avoid false positives](docs/rules.md)
- [Custom dictionaries and glossary imports](docs/dictionaries.md)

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

## License

typolice uses the [MIT license](LICENSE). Include [third-party notices](THIRD_PARTY_NOTICES.txt) with binary distributions.

When you update dependencies, run `go mod download` and `make licenses`.
Review the license terms and any additional notices before updating `THIRD_PARTY_NOTICES.txt`.
The check compares the Go license and the root `LICENSE` of each module used to build the CLI with the bundled text.

## Author

tetzng

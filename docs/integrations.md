# Integrate typolice with CI and editors

These examples use v0.2.0. The v0.0.2 CLI takes positional
text and lacks the flags below.

## Check pull requests with GitHub Actions

In a project with Markdown files under `docs/`, save this workflow as
`.github/workflows/typolice.yml`. It checks out the project and a pinned
typolice revision in separate directories. Only the tool checkout supplies
the Go build inputs.

```yaml
name: Check documentation
on: pull_request
permissions:
  contents: read
concurrency:
  group: ${{ github.workflow }}-${{ github.ref }}
  cancel-in-progress: true

jobs:
  docs:
    runs-on: ubuntu-24.04
    timeout-minutes: 10
    env:
      GOTOOLCHAIN: local
      GOWORK: "off"
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          path: project
          persist-credentials: false
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
        with:
          repository: tetzng/typolice
          ref: 5ffa8a28d1485aa45607c371d85a9abace1fd2eb # v0.2.0
          path: tool
          persist-credentials: false
      - uses: actions/setup-go@d8cbb8045d7f43706b9177cceb36c1f91a6644d5 # v7.1.0
        with:
          go-version: '1.27.5'
          cache: false
      - name: Build typolice
        working-directory: tool
        shell: bash
        run: go build -o "$RUNNER_TEMP/typolice" ./cmd/typolice
      - name: Check Markdown
        working-directory: project
        shell: bash
        run: |
          "$RUNNER_TEMP/typolice" --prose --glob 'docs/**/*.md' --redact --fail-on=high
```

The [typolice repository](https://github.com/tetzng/typolice/blob/main/.github/workflows/typolice.yml)
runs this example on its own pull requests. The tool uses the pinned
release, even when the pull request changes the CLI.

Adjust the quoted glob to match your repository. If no text files match,
the job fails. To reproduce the check in a local typolice development
checkout, build the current source and check its own docs.

```sh
go build -o ./typolice ./cmd/typolice
./typolice --prose --glob 'docs/**/*.md' --redact --fail-on=high
```

Keep the pull request job read-only. Use `--redact` in shared logs. For
sensitive input, pass text on standard input so it stays out of shell traces.

## Check text in CI

Use `--jsonl` for one JSON object per suggestion on standard output.
A clean check prints nothing. Errors, suppression warnings, and notices
about result limits go to standard error.

```console
$ printf 'Title\r\n🍎 Chat　GPT' | typolice --prose --jsonl --stdin-filename README.md
{"source":"README.md","start_byte":12,"end_byte":22,"line":2,"column":3,"typo":"Chat　GPT","preferred":"ChatGPT","rule":"spelling","severity":"high"}
```

`source` gives the file path, virtual path, or input label. The byte range
starts at zero and excludes `end_byte`. For `line` and `column`, see
[source locations](cli.md#find-a-suggestion-in-the-source).
`typo` keeps the original whitespace. A review without a replacement
includes `reason` and omits `preferred`. `severity` gives the configured
confidence level. With `--redact`, each object contains only an input
label, `start_byte`, `rule`, and `severity`.

Use `--fail-on=high` to fail on high-confidence suggestions.
Use `--fail-on=review` to fail on any suggestion.
Both thresholds work with human-readable output and JSON Lines.

| Status | Meaning |
| --- | --- |
| 0 | The check succeeded. No suggestion met the selected threshold, or you omitted `--fail-on`. |
| 1 | The command failed, for example because it could not read a file or dictionary. |
| 2 | At least one suggestion met the `--fail-on` threshold. |

`--max-results` hides suggestions without changing the exit status.
With `--stop-after`, only suggestions found before the scan stops affect
the status. You cannot combine `--inspect` with `--jsonl` or `--fail-on`.

## Apply one suggestion in an editor

Capture the buffer ID, its version, and its UTF-8 text together.
Call `checker.Diagnostics(text)` on a [plain prose checker](go-api.md).
When the user picks a suggestion, keep its `Finding` and the listed
version. Read the current text and version from the same buffer.

```go
selection := typolice.EditorSelection{Version: listedVersion, Finding: picked.Finding}
edit, err := checker.EditorEdit(currentText, currentVersion, selection)
```

On error, discard the selection. The method requires the same version
and an exact match for a safe correction. It checks the effect on other
suggestions just like `Preview`. It returns a single edit without writing
to disk. The line and columns start at zero. Columns count UTF-16 code
units and the end is exclusive.

In Neovim, use `changedtick` as the version. Pass the original buffer ID
and the returned fields to this Lua function. It checks the version again
just before the edit. Use `u` to undo.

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

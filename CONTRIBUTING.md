# Contribute to typolice

For vulnerabilities, follow the [security policy](SECURITY.md).
For bugs, include a small synthetic input, the exact command or Go call,
the expected result, and the output you saw. Remove private text, paths,
and dictionary entries.

## Development

Use Go 1.27.5 to match `.github/workflows/ci.yml`. Install
[arbitre 3.1.0](https://github.com/jdx/arbitre/releases/tag/v3.1.0)
and [golangci-lint 2.16.0](https://github.com/golangci/golangci-lint/releases/tag/v2.16.0).
Install govulncheck and put your Go binary directory on `PATH`.

```sh
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
```

Run these commands in the repository root to build and exercise the
CLI from your checkout.

```sh
go build ./...
go run ./cmd/typolice --prose --text 'Try Chat GPT'
```

Expect a suggestion to use `ChatGPT`. See the [architecture](docs/architecture.md)
for the boundary between the CLI and the Go package.

## Check a change

Run `make fmt` to format Go code. Run `make check` before opening a pull
request. It checks formatting, modules, vet, lint, and the build. It also
runs the tests below, a CLI smoke test, the license notice comparison, and the documentation checks.

Run `make docs` with Python 3.9 or newer to test the local installation
and the console examples in the README and quickstart. Use one-line
`$ typolice` commands in those console blocks. The checker also runs
typolice on the root and guide Markdown files and checks local inline
links and heading fragments. Review external HTTPS links separately.
The vulnerability check needs access to the
[Go vulnerability database](https://go.dev/doc/security/vuln/).

| Command | What it checks |
| --- | --- |
| `make lint` | Go code, linter configuration, GitHub Actions, and Dependabot |
| `make lint-actions` | GitHub Actions and Dependabot only |
| `make test` | Package tests with coverage |
| `make test-race` | Package tests with the race detector |
| `make security` | Known vulnerabilities with govulncheck |
| `make fuzz` | Literal overlaps, prose documents, and scan ranges |
| `make bench-smoke` | One iteration of each benchmark |

`make fuzz` runs each target for three seconds. To compare overlapping
matches with a byte-by-byte search for longer, run
`go test -fuzz=FuzzLiteralFindings -fuzztime=1m .`.

For timing comparisons, repeat `make bench`. It measures matcher
construction, search, complete checks, and CLI runs over one or ten
files. CLI timings include process startup. Allocation counts cover only
the test harness. See [performance measurements](docs/performance.md).

## Review built-in names

Edit `data/preferred.json` for prose mode. Add each spelling once.
Use `services` for names that accept both AWS and Amazon prefixes.
Use `general` for other names. The matcher derives case and spacing
variants. Keep `data/format_variants.json` and `data/aws_service_names.json`
frozen for the default literal mode.

Before you commit, compare the names in `HEAD` with your working tree.
For committed changes, replace `HEAD` with the base revision.

```sh
base=$(mktemp -d)
git archive HEAD data | tar -x -C "$base"
go run ./internal/dictcheck "$base" .
```

The report lists removed and added names, then inputs whose corrections
changed. Each correction shows its start and exclusive end byte offsets
and the suggested spelling. The tool checks the base's literal aliases,
both sets of preferred names, and sample case, spacing, and prefix variants.
If the base predates `preferred.json`, the tool reads names from the literal
dictionary keys.

Reordering names produces no output. Conflicts stop the comparison and
return a nonzero status. Both sides use the current prose matcher. Run
`go test ./...` separately to check changes to matching rules.

### Check AWS spellings

Keep one row in `data/aws_sources.csv` per preferred service, sorted by
name. The initial spellings came from the literal dictionary in
[commit d0d078f](https://github.com/tetzng/typolice/commit/d0d078f59dae5ffe71398fa8f738ff8113aa72bb).
The CSV records a separate check against AWS documents. The CLI does
not embed this file.

To refresh the references, download them into a new directory.
Keep the snapshots outside the repository.

```sh
snapshot=$(mktemp -d)
go run ./internal/awscheck -sources > "$snapshot/sources.txt"
while read -r file url; do
  curl -fsSL --proto '=https' --max-time 60 "$url" -o "$snapshot/$file" || break
  sleep 1
done < "$snapshot/sources.txt"
go run ./internal/awscheck "$snapshot"
```

The last command runs offline and writes only to standard output.
For rows with a key, it compares the link label at that destination.
It strips the trailing IAM service prefix in parentheses from the
Service Authorization Reference. For rows without a key, it checks
whether the recorded spelling still occurs in the text. For the GameLift
family it checks the page heading so that a longer product name alone
cannot satisfy the check.

Review `changed` labels and `known` differences against the source.
Investigate `missing` text and `review` entries with missing or ambiguous
links by hand. A report lists candidates only. An unreadable snapshot
or invalid manifest stops the comparison.

Record the check date as `YYYY-MM-DD`, the source filename from
`-sources`, and the link destination as the key. Use the relative URL
for an index entry or the fragment for an AWS Overview topic.
Leave the key empty for text mentions. Record the spelling in `observed`.
Use `match` for the same spelling, `historical` for a name from the
[full shutdown list](https://docs.aws.amazon.com/general/latest/gr/full_shutdown_services.html),
or `different` for a discrepancy. A spelling match says nothing about
service availability. Run `go test ./internal/awscheck` to check coverage
and format offline. Review any dictionary change separately with `dictcheck`.

## Score labeled text offline

Keep private examples outside the repository. Label every correction in
each complete document before you run the built-in prose checker.
Use one UTF-8 JSON object per line, under 16 MiB, with a unique string
`id` and a category. Choose IDs and categories that are safe to print.

```jsonl
{"id":"1","category":"docs","text":"Try Github","expected":[{"start":4,"end":10,"typo":"Github","preferred":"GitHub"}]}
{"id":"2","category":"code","format":"go","text":"package p\n// Try GitHub","expected":[]}
```

Use zero-based byte offsets with an exclusive end. Use `[]` for a clean
document. The default format is `markdown`. Set `format` to `go` to check
comments in a complete Go file. Use `line-comments` for [code fragments](docs/cli.md#check-line-comments-in-fragments).

To apply a Japanese style policy to one example, add a nonempty
`jaUsage` object such as `{"GitHub":["ギットハブ"]}`. Each key is a
preferred form and its value lists exact aliases. This enables
`ja-usage` only for that example.

```sh
go run ./internal/evaluate < labels.jsonl
go run ./internal/evaluate -near-spelling -details < labels.jsonl
```

The JSON report counts exact matches by span, typo, and replacement.
Each suggestion can match one label. A wrong replacement counts as both
a false positive and a missed correction. The report gives precision and
recall overall and by category. A zero denominator yields `null`.

Use `-near-spelling` to enable the optional check for all examples.
Use `-developer` to also evaluate the bundled developer glossary.
Use `-details` to add an `examples` object keyed by ID. Each entry
counts true positives (`tp`), false positives (`fp`), and missed
corrections (`fn`).

### Compare historical corrections

From a source checkout, run `python3 -B scripts/accuracy.py` to reproduce
the Accuracy job. This contacts GitHub for pinned public documents.
See `testdata/evaluation/README.md` for the data split, profiles, offline
tests and baseline review process.

## Submit a pull request

Describe the behavior change and include a regression test for a bug
fix. For a new rule, include a match and a similar input that should
stay clean. Update the [rule guide](docs/rules.md) and any affected
[CLI](docs/cli.md) or [Go API](docs/go-api.md) examples. List the checks
you ran and any checks you skipped.

When dependencies change, run `go mod download` and `make licenses`.
Review license terms and additional notices before updating
`THIRD_PARTY_NOTICES.txt`. The check compares the Go license and each
linked module's root license with the bundled text.

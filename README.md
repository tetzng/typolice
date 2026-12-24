# typolice

typolice is a tool to find typos in text.

## Installation
```bash
$ go install github.com/tetzng/typolice/cmd/typolice@latest
```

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

Use `--file <path>` to scan documents, and combine flags or positional arguments to analyze multiple sources in a single run.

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
It reports the file and a one-based entry or byte position on standard error.

## Development

Use the [Go version in CI](.github/workflows/ci.yml) and install [arbitre 3.1.0](https://github.com/jdx/arbitre/releases/tag/v3.1.0)
and [golangci-lint 2.16.0](https://github.com/golangci/golangci-lint/releases/tag/v2.16.0).
Install govulncheck and put your Go binary directory on `PATH`.

```bash
go install golang.org/x/vuln/cmd/govulncheck@v1.11.0
```

Run `make check` before opening a pull request.
Use `make fmt` to format Go code and `make lint` to run the Go and workflow linters.
Use `make security` to check for known vulnerabilities against the [Go vulnerability database](https://go.dev/doc/security/vuln/).
Use `make lint-actions` to check only GitHub Actions and Dependabot configuration.

Run `make fuzz` to compare overlapping matches with a byte-by-byte search.
The three-second run is part of `make check`. To run longer, use
`go test -fuzz=FuzzFindAllOccurrences -fuzztime=1m .`.

Run `make bench` to measure matcher construction, search, complete checks, and CLI runs over one or ten files.
The CLI benchmark includes process startup. Its allocation counts cover the test harness only.
`make check` runs each benchmark once with `make bench-smoke` to verify the results.
Use repeated local runs for timing comparisons.

## License

typolice uses the [MIT license](LICENSE). Include [third-party notices](THIRD_PARTY_NOTICES.txt) with binary distributions.

When you update dependencies, run `go mod download` and `make licenses`.
Review the license terms and any additional notices before updating `THIRD_PARTY_NOTICES.txt`.
The check compares the Go license and each module's root `LICENSE` file with the bundled text.

## Author

tetzng

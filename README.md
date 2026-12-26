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

## Reference

- [CLI flags, file selection, reports, and fixes](docs/cli.md)
- [Project settings and suppressions](docs/configuration.md)
- [Rules, examples, and ways to avoid false positives](docs/rules.md)
- [Custom dictionaries and glossary imports](docs/dictionaries.md)

## Integrations and development

- [GitHub Actions, JSON Lines, and editor integration](docs/integrations.md)
- [Go API](docs/go-api.md)
- [Architecture and correction safety](docs/architecture.md)
- [Development and dictionary review](CONTRIBUTING.md)

## License

typolice uses the [MIT license](LICENSE). Include [third-party notices](THIRD_PARTY_NOTICES.txt) with binary distributions.

When you update dependencies, run `go mod download` and `make licenses`.
Review the license terms and any additional notices before updating `THIRD_PARTY_NOTICES.txt`.
The check compares the Go license and the root `LICENSE` of each module used to build the CLI with the bundled text.

## Author

tetzng

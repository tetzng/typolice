# typolice

Find misspelled product names and inconsistent terms in technical writing.
For example, typolice recognizes `gIt hUb` as a spelling of `GitHub`. You
can keep the original text, review each suggestion, or preview a small set
of corrections.

```console
$ typolice --prose "Deploy with github and Chat GPT."
Typo: github, Preferred: GitHub
Typo: Chat GPT, Preferred: ChatGPT
Total typos found:  2
```

## Install typolice

With Go 1.26.0 or newer and the Go binary directory on your `PATH`,
install the version used in these examples.

```sh
go install github.com/tetzng/typolice/cmd/typolice@v0.3.0
typolice --version
```

Expect `typolice v0.3.0`. You can also download a
[release archive](https://github.com/tetzng/typolice/releases/tag/v0.3.0).
See [Installation](docs/installation.md) for verification, `@latest` and PATH setup.

To try development changes instead, run these commands from a source checkout.

```sh
go install ./cmd/typolice
typolice --version
```

Both methods install the same command. Find upgrade notes for each version
in the [changelog](CHANGELOG.md). For v0.0.2 and earlier, see the
[migration guide](docs/migration.md).

## Check a sentence

Start with `--prose` for writing. It checks whole names, tolerates
differences in letter case and spacing, and skips Markdown code and URLs.
Add `--explain` to see why a spelling was flagged.

```console
$ typolice --prose --explain "AWS S3, gIt hUb, an open AI model"
[high aws-prefix] "AWS S3" -> "Amazon S3" (S3 uses the Amazon prefix)
[high spelling] "gIt hUb" -> "GitHub" (letter case and extra space)
[review ambiguous] "open AI" -> "OpenAI" (check whether this refers to the company)
Total suggestions: 3
```

The last phrase may describe a model, so check the context before changing
it. A clean sentence produces a shorter report.

```console
$ typolice --prose "Use GitHub with ChatGPT."
No typos found.
```

Without `--prose`, typolice looks for literal dictionary entries anywhere
in the input. This mode can match inside identifiers. It reads files and
standard input in chunks. Prose mode needs the full document in memory.

## Try a file

Save this line as `note.md` in a scratch directory.

```markdown
See Github, Chat GPT and `Github`.
```

Pass a path with `--file`. Positional arguments are always text. Put
options before them, or use `--` before text that looks like a flag.

```console
$ typolice --prose --file note.md --locations
note.md:1:5: [high spelling] "Github" -> "GitHub" (letter case)
note.md:1:13: [high spelling] "Chat⟨space⟩GPT" -> "ChatGPT" (extra space)
Total suggestions: 2
```

Use `--diff` to preview corrections without writing to disk. The example
keeps the spelling inside inline code.

```console
$ typolice --prose --diff --file note.md
--- note.md
+++ note.md
@@ -1,1 +1,1 @@
-See Github, Chat GPT and `Github`.
+See GitHub, ChatGPT and `Github`.
```

Review the diff in a private terminal. It includes source text. Before
using `--fix`, read the [file safety limits](docs/cli.md#apply-corrections-to-one-file).
For a larger project, see [file selection](docs/cli.md#check-files-in-a-repository)
and [checking changed lines](docs/cli.md#check-changed-lines).

## Add a project term

Save a preferred spelling and its aliases as `team.json`.

```json
{
  "My Service": ["MyService"]
}
```

```console
$ typolice --prose --dictionary team.json "MyService ships soon."
Typo: MyService, Preferred: My Service
Total typos found:  1
```

Custom aliases match literally. For a shared dictionary or an exception,
use a [project configuration](docs/configuration.md). Load it explicitly
with `--config`. See [Dictionaries](docs/dictionaries.md) for glossary
imports, precedence and limits.

## Choose optional checks

Enable checks individually to match your style guide. For example, check
repeated English words or spacing between Japanese and Latin text.

```console
$ typolice --prose --check repeated-word --explain "We use the the library."
[review repeated-word] "the the" -> "the" (the same word appears twice)
Total suggestions: 1

$ typolice --prose --check ja-space --explain "GitHubを使う"
[review ja-space] "GitHub" -> "GitHub " (Japanese and Latin word spacing)
Total suggestions: 1
```

The [rule catalog](docs/rules.md) covers false positives, developer names,
width variants, units and Japanese usage. For HTML, Go comments or JSON
translations, select a [structured input format](docs/cli.md#check-html).

## Use in CI

A normal check exits with status 0 even if it finds suggestions.
Add `--fail-on high` to fail on high-confidence findings. Use
`--fail-on review` to include review suggestions. Both use status 2.
Status 1 indicates an error or a usage problem.

For machine-readable results, use JSON Lines. Add `--redact` to hide
input paths and text in reports. A clean run emits no JSON records.

```console
$ typolice --prose --redact --jsonl --file note.md
{"source":"file[1]","start_byte":4,"rule":"spelling","severity":"high"}
{"source":"file[1]","start_byte":12,"rule":"spelling","severity":"high"}
```

## Guides

- [Quickstart](docs/quickstart.md) walks through a project check.
- [CLI reference](docs/cli.md) covers all flags, reports and exit codes.
- [Integrations](docs/integrations.md) includes a GitHub Actions workflow and an editor example.
- [Go API](docs/go-api.md) shows how to reuse a checker and handle errors.
- [Architecture](docs/architecture.md) describes matching and correction safety.
- [Performance](docs/performance.md) records measurements and tradeoffs.
- [Contributing](CONTRIBUTING.md) explains local checks and dictionary updates.
- [Security](SECURITY.md) describes how to report a vulnerability privately.
- [Changelog](CHANGELOG.md) and [migration guide](docs/migration.md) cover upgrades.
- [Release guide](docs/release.md) explains how to verify packages.

## License

typolice is available under the [MIT license](LICENSE).
Include the [third-party notices](THIRD_PARTY_NOTICES.txt) with binary distributions.

Created by tetzng.

# Changelog

## v0.3.0 (unreleased)

See the [release notes and upgrade guide](docs/v0.3.0.md).

- Set an optional byte limit on unfinished prose blocks in the CLI and Go API.
- Refuse automatic fixes that could discard detected file metadata.
  Verify the staged output before replacing a file.
- Distinguish the GameLift family and its products. Correct the spelling of
  Amazon WorkSpaces Secure Browser in prose mode.
- Review six more names in the developer glossary. Check Japanese spacing
  around technical names with digits or periods.
- Expand the historical sample to 135 corrections and their controls.
  Compare an optional Japanese usage policy separately.
- Match the installation example in each packaged README to the archive version.

## v0.2.0 (2026-12-26)

See the [release notes and upgrade guide](docs/v0.2.0.md).

- Review lowercase duplicates before internal capitals with `near-spelling`.
- Skip partial matches ending in a long vowel inside katakana compounds in `ja-usage`.
- Extend the optional developer glossary with six names that require review.
- Check line comments in code fragments with `--prose --format line-comments`.
- Stream standard input results with `--stream --jsonl`.
- Receive completed Markdown blocks incrementally with `Checker.ScanStream`.
- Select Markdown for named standard input with `--prose=auto`.
- Inspect skipped partial overlaps with `--prose --inspect-overlaps TEXT`.
- Select Go string literals with `--prose --format go-strings`.
- Compare Unicode variants for selected custom names with `normalize`.
- Set `requiredSpaces` for individual gaps in built-in prose names.
  Enable `allowTabs` to review tab-separated spellings without applying fixes.

## v0.1.0 (2026-12-26)

See the [release notes](docs/v0.1.0.md) and [migration guide](docs/migration.md).

### Added

- Use prose matching for case, spaces, name boundaries and Markdown protection.
  Select HTML text, Go comments or JSON translation values explicitly.
- Configure project dictionaries, glossary imports, exceptions, rule levels
  and optional checks for English and Japanese writing.
- Check files, standard input, globs and changed lines. Review new findings
  with a baseline. Choose locations, JSON Lines, summaries or redaction.
- Preview spelling corrections and apply a limited set to one local file.
  Validate a selected editor correction against the original document.
- Inspect a spelling with `--inspect` and a build with `--version`.
  Reuse a Go checker and handle structured-input errors with `CheckSource`.

### Changed

- The CLI checks every text argument. Literal matching reports occurrences,
  including repeats. Use `--` before positional text that looks like an option.
- Use Go 1.26.0 or newer to build. The literal matcher uses a compact index
  and reads standard input and files in chunks.
- Errors, including output failures, return 1. Opt into status 2 for selected
  findings with `--fail-on`. Ordinary findings still return 0.

## v0.0.2 and v0.0.1

Published on 2025-03-05. The original Go API provides `Run` and `CheckResult`.
The v0.0.2 CLI reads its first argument as text.

# Migrate from v0.0.x to v0.1.0

Already using v0.1.0? See [the v0.2.0 upgrade notes](v0.2.0.md#upgrading-from-v010)
for the new options and changes to existing checks.
For a checkout newer than v0.2.0, review the
[v0.3.0 upgrade guide](v0.3.0.md#upgrading-from-v020).

Keep the old executable in a separate directory while testing the
[development build](installation.md). Compare results on a copy of
representative files before changing CI or enabling corrections.

## Command line

| Existing use | What to check |
| --- | --- |
| One sentence | A quoted positional argument still works. Use `--` to pass leading dashes literally. |
| Extra arguments | v0.0.2 reads the first argument only. The new CLI checks each one. Remove arguments that were accidentally ignored. |
| Paths | Use `--file path` or `--glob 'docs/**/*.md'`. A bare path is text. |
| Counts | Repeated matches contribute to the total. Compare positions and preferred forms before comparing counts. |
| Scripts | Replace parsing human output with `--jsonl`. Check the exit code even when the output is empty. |
| Exit codes | Expect 0 for successful checks, 1 for errors, and 2 when an explicit `--fail-on` threshold is met. |
| Private input | Use standard input and `--redact`. Keep diffs and dictionary previews out of shared logs. |

For example, v0.0.2 counts one result for the following input. The new
literal matcher reports both occurrences.

```console
$ typolice "Github and Github"
Typo: Github, Preferred: GitHub
Typo: Github, Preferred: GitHub
Total typos found:  2
```

Keep the default literal mode for substring checks. Try `--prose`
separately to evaluate case, spacing and word boundaries. Prose protects
code spans and URLs and can change which occurrences match.

## Settings and dictionaries

The v0.0.2 CLI has no project configuration to convert. Start without
options, introduce one [dictionary](dictionaries.md) at a time, then pass
an explicit [configuration](configuration.md) to share settings.
Check the winning rule with `--inspect`. Reject conflicting entries before
sharing a dictionary. Rebuild any development baselines after reviewing
changes to the checker version, input paths, options or dictionaries.

## Go callers

Upgrade the toolchain to Go 1.26.0 or newer. The signatures of
`Run(string) []CheckResult` and the `Typo` and `Preferred` fields are
unchanged. A program calling `Run("Github and Github")` gets two results
instead of the single result returned by v0.0.1 and v0.0.2. Update tests
and any per-term counters. For structured input, handle the error from
`Checker.CheckSource`. See the [Go API guide](go-api.md).

## Roll back

Restore the previous executable or reinstall the previous pinned module
version. Restore the old CLI arguments and CI job together. Remove flags
the old binary would treat as text. Use version control or a backup to
restore edited documents. Changing binaries leaves edits on disk.

# Project configuration

Save this example as `.typolice.json`. It keeps the general dictionary,
accepts one exact alias, and reports spelling suggestions for review.
The project excludes one generated file.

```json
{
  "builtins": ["general"],
  "allow": {"VS Code": ["VSCode"]},
  "rules": {"abbreviation": "off", "spelling": "review"},
  "exclude": ["docs/generated.md"]
}
```

```console
$ typolice --config .typolice.json --explain "AWS S3 VSCode GCP Github"
[review spelling] "Github" -> "GitHub" (letter case)
Total suggestions: 1
```

Only `Github` produces a suggestion. The project omits the AWS dictionary,
accepts `VSCode`, and disables the abbreviation rule for `GCP`.

## Share project settings

Pass `--config .typolice.json` once to apply the file to the whole command.
Typolice never searches for settings. Without `--config`, it uses both
built-in dictionaries and any command-line dictionaries.

All fields are optional. Use a regular file with one UTF-8 JSON object up to 64 KiB.
Typolice rejects unknown and duplicate keys.

| Field | Meaning |
| --- | --- |
| `builtins` | List `"general"`, `"aws"`, both, or `[]` for neither built-in dictionary. |
| `dictionaries` | List project dictionaries in order, such as `["team.json", "docs/style.json"]`. |
| `normalize` | [Compare Unicode variants](#normalize-selected-custom-aliases) for selected custom names with `--prose`. |
| `requiredSpaces` | [Require specific spaces](#control-spacing-in-prose) in selected built-in names with `--prose`. |
| `allowTabs` | Set to `true` to [review tabs inside names](#control-spacing-in-prose) with `--prose`. |
| `jaUsage` | Map preferred forms to exact Japanese examples for [`--check ja-usage`](rules.md#review-japanese-usage). |
| `allow` | Map each preferred form to accepted aliases. Both sides must match exactly, even with `--prose`. |
| `rules` | Use `"off"` to suppress a rule. Set the confidence of eligible dictionary suggestions to `"review"` or `"high"`. |
| `exclude` | List exact paths such as `["docs/generated.md"]`. Glob patterns and directory prefixes have no special meaning. |

Use slash-separated paths relative to the config directory for `dictionaries` and `exclude`.
Omit `.` and `..` path segments. Project dictionaries must be regular files inside that directory.
Command-line paths are relative to the working directory.
Typolice compares cleaned absolute paths for `--file`, `--glob` candidates, and `--stdin-filename` before reading them.
On a normal check, if all explicit inputs are excluded, it exits with status 0 and prints nothing unless you request `--summary`.

## Dictionary and rule precedence

For each alias, the last dictionary wins. Typolice loads built-ins first, then project dictionaries,
then `--dictionary` and `--dict` in command-line order. Project and command-line dictionaries share
the [custom dictionary limits](dictionaries.md#custom-dictionary-limits). Typolice applies exemptions to the winning
mapping. An explicit command-line alias takes precedence over project rules and allowances.
Use [`--inspect`](dictionaries.md#inspect-one-alias) to check the result.
`--abbreviations=true` re-enables a disabled abbreviation rule.

In prose mode, typolice chooses the longest active match at the earliest position.
For example, if you allow a project alias `Github Team`, typolice can still suggest `GitHub` for `Github`.
Allowing an override of `Github` itself keeps the built-in suggestion disabled.
Setting `"abbreviation": "off"` lets a custom `GC` alias match inside `GCP`.
Using `--abbreviations=false` or `checker.WithoutAbbreviations()` keeps `GCP` intact unless a custom alias matches it exactly.

## Normalize selected custom aliases

In the development checkout, use `normalize` with `--prose` to compare Unicode variants
for specific entries in project and command-line dictionaries.
For example, save `{"Team":["Café"],"Product":["V2"],"Other":["V3"]}` as `team.json`.
Use this project file.

```json
{
  "dictionaries": ["team.json"],
  "normalize": {"Team": ["nfc"], "Product": ["fold-width"]}
}
```

`Team` matches `Café` and `Cafe` followed by U+0301.
`Product` matches both `V2` and `Ｖ２`. The alias `V3` still matches only those exact bytes.
Built-in names keep their usual matching rules.

Use the exact preferred name as each key. List `nfc`, `fold-width`, or both once each.
Width folding runs before NFC. Omit the global [Unicode comparison flags](rules.md#unicode-comparisons)
when using this setting. The checker rejects combinations with `--nfc` or `--fold-width`.

Within one dictionary, each comparison key must be unique.
Across dictionaries, the last alias with the same settings and key wins.
If two custom aliases use different settings, typolice rejects keys that coincide
under the combined settings. This includes conflicts with literal aliases.

Use `allow` for the exact input you want to keep. Reports preserve the original text
and byte offsets. Custom matches never qualify for automatic fixes.

In Go, set `Project.Normalize` to a `map[string][]string` and call `project.NewChecker(true, overlays...)`.

## Control spacing in prose

The development checkout supports two optional settings for `--prose`.

```json
{
  "requiredSpaces": {"Amazon EC2 Auto Scaling": [1]},
  "allowTabs": true
}
```

Use the exact preferred name from an enabled built-in dictionary.
Number its spaces from left to right, starting at 1. List at least one position without duplicates.
This example matches `Amazon EC2AutoScaling` but skips `AmazonEC2AutoScaling` as a spelling of that service.
The first space also applies to the alternate prefix in `AWS EC2AutoScaling`.
Other names and literal aliases keep their usual matching rules.
Ordinary, nonbreaking, and full-width spaces can repeat or mix at each allowed break.

Keep `allowTabs` off for tab-separated data. In prose, turn it on to match a tab
between `Git` and `Hub` or at any other allowed break.
Matches that contain a tab stay at `review` even if the rule level is `high`.
Automatic corrections preserve the tab. Matches cannot cross line breaks or code spans.

In Go, set `Project.RequiredSpaces` to a `map[string][]int` and `Project.AllowTabs` to a boolean.
Call `project.NewChecker(true)` to validate and snapshot the settings.

## Set rule levels

Use the [rule IDs](rules.md) as keys. A level alone never enables an
optional check. For example, `"repeated-word": "high"` still requires
`--prose --check repeated-word`. Glyphs and optional document checks
always report `review` when active. A level of `"off"` suppresses them.

A confidence change affects `--fail-on` as well as the report.
Lowering confidence prevents a fix. Raising confidence never makes a suggestion eligible for a fix.

In Go, use `typolice.Project` with decoded dictionaries. Its `Allow` map takes an alias as the key
and a preferred form as the value. Call `project.NewChecker(true, overrides...)` for prose mode
or pass `false` for literal mode. The checker snapshots the project and validates active mappings.

## Keep a spelling in an example

With `--prose`, put each directive on its own line outside Markdown code.
Name one [rule](rules.md) and give a reason after ` -- `.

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

After you change the first `Chat GPT` to `ChatGPT`, the CLI prints `Line 1: unused suppression`.
It reports invalid and unused directives separately from suggestions and omits the reasons.
Literal mode treats comments as ordinary text.

In Go, `checker.CheckDocument(text)` returns the same diagnostics as `checker.Diagnostics(text)`
and a separate slice of `SuppressionIssue` values with one-based line numbers.

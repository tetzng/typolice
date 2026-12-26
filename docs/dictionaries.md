# Custom dictionaries

Use a dictionary for project names and preferred spellings. To accept an
alias without suggesting a replacement, use [project settings](configuration.md)
instead. For dated product names, see the [developer glossary](rules.md#check-developer-names-for-a-document-date).

## Add aliases

Save one UTF-8 JSON object per file. Each key is a preferred form.
Its value is a nonempty array of aliases. Use nonblank strings for both.
Within a file, list each preferred form and each alias only once.
An alias cannot equal its own preferred form.

Use an empty working directory for the following examples. The commands write
`team.json` and `local.json`. Repeat `--dictionary` or `--dict` to override individual aliases.
The last file that lists an alias takes precedence over earlier files and the built-in dictionaries.

```console
$ echo '{"Team":["AWS S3","aws-3"]}' > team.json
$ echo '{"Local":["AWS S3"]}' > local.json
$ typolice --dictionary team.json --dict local.json "AWS S3, aws-3"
Typo: AWS S3, Preferred: Local
Typo: aws-3, Preferred: Team
Total typos found:  2
```

## Resolve conflicts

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

## Inspect one alias

Use `--inspect` to see which dictionary and rule win for one whole alias.
Pass the same settings you use for a normal check, including `--prose` for generated variants.
Omit text, files, stdin, `--format`, `--check`, `--jsonl`, `--summary`,
`--fail-on`, and result limits.

```console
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

## Inspect partial overlaps

In the development checkout, use `--prose --inspect-overlaps TEXT` to see why
one dictionary suggestion took precedence over another. Use a short synthetic
example. Command arguments can appear in shell history even with `--redact`.

```console
$ echo '{"First":["A B"],"Second":["B C"]}' > overlaps.json
$ typolice --prose --dict overlaps.json --inspect-overlaps "A B C"
[selected] byte 1 "A B" (preferred "First")
[skipped] byte 3 "B C" (preferred "Second")
```

A normal check suggests only `First`. The scanner chooses the longest active match
at the earliest position and resumes after it. Inspection also checks each position
inside that match. It reports the longest candidate there if it extends past the end
of the selected match. It omits ties, contained matches, and pairs where either
side is already correct, protected, or suppressed.

Positions count bytes from 1 in the original text. Use `--redact` to show only
the labels and positions. Pass the same dictionary and comparison settings as for
a normal check. Omit other inputs, `--inspect`, `--check`, `--format`, report
options, baselines, and edits. Inspection exits with status 0 even if it prints
`No partial overlaps.` Run a normal check to see suppression warnings.

## Import a project glossary

Export a UTF-8 CSV file with the header `preferred,alias` or `preferred,alias,id`.
Save the example as `products.csv`. Give each alias its own row. Repeat the preferred name for each alias.
The optional `id` column holds a machine identifier. Typolice ignores it when building the dictionary.

```csv
preferred,alias,id
Orbit Desk,OrbitDesk,orbit_desk
Orbit Desk,Orbit desk,orbit_desk
```

Use `--import-glossary` alone. Typolice writes a candidate dictionary to standard output.
The shell opens the output file, so use a new path and enable overwrite protection.

```console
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

## Custom dictionary limits

Project dictionaries, command-line dictionaries, and `jaUsage` examples share one budget.
The CLI counts repeated files and aliases that later files override.
It checks these limits before it builds the matcher.

| Resource | Maximum |
| --- | ---: |
| JSON files, including whitespace | 256 KiB |
| Aliases | 2,048 |
| UTF-8 bytes across all decoded aliases | 24 KiB |
| UTF-8 bytes in one decoded alias | 128 |

For comparison, the built-in dictionaries contain 1,123 aliases totaling 21,431 bytes.
The longest alias takes 43 bytes. The built-in dictionaries use 38,448 bytes of JSON.
The limits exclude built-in dictionaries and maps passed to `RunWithOverlays`.

The literal matcher scans each window backward with a reverse Aho-Corasick trie.
Adjacent windows overlap enough to recognize the longest alias.
The transition table has one row per distinct nonempty
alias suffix plus the root. Each distinct byte adds a column, and one
column is reserved for unknown bytes. The built-in aliases use 61 columns.
Custom dictionaries can add both rows and columns. See the
[index comparison](performance.md#literal-index-size) for measurements.

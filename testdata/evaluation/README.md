# Historical spelling corrections

[sources.jsonl](sources.jsonl) records public GitHub edits without copying
the source lines. Each pair supplies one example with a labeled correction
and one control with the accepted replacement.

| Split | Examples | Pairs | Documents | Pull requests |
| --- | ---: | ---: | ---: | ---: |
| Development | 112 | 56 | 49 | 47 |
| Evaluation | 70 | 35 | 30 | 28 |
| Validation | 88 | 44 | 44 | 44 |
| Total | 270 | 135 | 123 | 119 |

Use only `development` to tune rules. Preserve `evaluation` for comparison
with the first study. The separate `validation` split adds 25 Japanese
articles, 10 English guides and 9 READMEs. It has no code examples. Freeze
the rules and options before using this split to assess generalization.
Collect a fresh sample if you tune against these results.

Each repository path, pull request and correction commit belongs to
one split. Paths that differ only in case stay together. A correction commit can be the
parent snapshot of an unrelated edit to a different document in the other
split. The splits can share repositories and terms. All 270 line hashes
are distinct. This check does not detect near duplicates.

## Reconstruct the pairs

Run these commands at the repository root with Python 3.9 or newer.
The first command uses synthetic data offline. The second contacts GitHub
and prints only aggregate counts.

```sh
python3 -B scripts/test-corpus.py
python3 scripts/corpus.py
```

```text
examples=270 pairs=135 documents=123 pull_requests=119
```

The loader sends anonymous HTTPS requests to `raw.githubusercontent.com`.
GitHub sees your IP address and the requested paths. The loader uses up
to four workers, a 15-second socket timeout, and a 256 KiB limit per file.
After a timeout, a connection reset or HTTP 408, 429, 500, 502, 503 or 504,
the loader retries just that document. It waits one second before the
second attempt and two seconds before the third. If the interruption
persists, it waits one minute before a fourth request to the raw host.

For these HTTP statuses, `Retry-After` can extend any wait. The loader
accepts seconds or an HTTP date such as `Mon, 01 Jan 2024 00:00:05 GMT`.
It stops if the header is invalid or repeated, a single wait would exceed
120 seconds or the total wait for that document would exceed four minutes.
If all four requests return HTTP 500, 502, 503 or 504 without a
`Retry-After` header, the loader makes one anonymous request for the
same path at the same commit through the
[GitHub Contents API](https://docs.github.com/en/rest/repos/contents#get-repository-content).
The loader allows four such requests in total per run, including
failures, to limit the impact of an outage on shared API quotas.
It reports use of this response on standard error. Rate limits,
timeouts and server-directed waits never trigger this route.

The same byte limit, line hashes and edit checks apply to both hosts.
Redirects, invalid certificates, oversized files, failed content checks
and unsuccessful API requests stop the run. The loader never scores
a partial set.

For a failed transfer, look up the reported line in `sources.jsonl`.
The message identifies the first row that needs the document and whether
it uses the parent revision (before) or the correction (after). It lists
the earlier failure types in order after the final failure. It omits
URLs, source text and exception details.

A Python script in `scripts/` can call `corpus.load()` after `import corpus`.
It returns a list of `(metadata, before, after)` tuples in manifest order.
The two strings contain the full lines without LF or CRLF. Keep them in
memory. Do not log, cache, or publish the lines or diagnostics containing
them. Check the terms for the specific file and revision before reuse.
The `license` field records a source license label, which may omit file
exceptions or separate requirements for documentation.

## Trace a correction

Each row has a stable `id`, a document `category`, and an edit `kind`.
Substitute the row fields into these URLs. Encode `path` with
`urllib.parse.quote` and preserve its slashes.

- Pull request at `https://github.com/{repo}/pull/{pr}`
- Approval at `https://github.com/{repo}/pull/{pr}#{approval}`
- Original line at `https://github.com/{repo}/blob/{parent}/{path}#L{before}`
- Accepted line at `https://github.com/{repo}/blob/{commit}/{path}#L{after}`

A non-null `approval` identifies an approving review. When `approval` is
`null`, a human other than the author merged the pull request. Use the
pull request URL to inspect that evidence. Neither signal proves that
a reviewer checked each word. The loader checks the pinned lines and
their change, without querying review history or licensing metadata.

Across the 135 pairs, 103 have an approving review and 32 have a
distinct merger. These signals describe the original edits. The labels
have not had a separate human annotation round. For `readme-01`, the
maintainer applied the approved change separately. For `en-extra-006`
and `readme-extra-014`, the pinned correction is the merged PR's head.
The raw files at the merge commits were unavailable during the audit.

Line numbers start at one. `hashes` lists the SHA-256 digests of the
original and accepted UTF-8 lines, excluding the line endings. `span`
lists a zero-based byte offset, the original byte length, and the new
byte length. Both spans must start and end on UTF-8 boundaries. The
prefix and suffix outside the replacement must match exactly.

The loader also verifies the primary edit kind from the two spans.
It checks for a case-only change first. After case folding, it checks
for whitespace differences, then compares letters and numbers to identify
punctuation changes. With case and whitespace ignored, it checks for one
missing or extra character or one swapped adjacent pair. Other edits use
`other`. A row contributes to one kind even when several features change.
For example, `nodejs` to `Node.js` counts as punctuation. An omission can
reflect a project preference such as a long vowel in Japanese.

These examples reflect project-specific choices. A control can still
contain unrelated errors. A single line can also lose context such as
a surrounding code fence. Report results separately from generated tests
and avoid extrapolating them to whole documents.

## Compare the results

The Accuracy job runs on pull requests and pushes to main. Use Python 3.10 or later.
CI builds the scorer in a separate step. The comparison reports which
stage failed, including manifest loading, transfer, row verification,
scoring, generated fixtures or baseline handling.
Run these commands from the repository root to reproduce the checks. The first two
tests work offline. The last command needs the Go toolchain, the module
dependencies and access to the pinned public sources.

```sh
python3 -B scripts/test-corpus.py
python3 -B scripts/test-accuracy.py
python3 -B scripts/accuracy.py
```

Each line is an independent input. The scorer requires the exact UTF-8
byte range, observed spelling and replacement. A wrong replacement counts
as both a miss and a false positive. An extra finding counts as a false
positive even if a second, unlabeled issue might be worth a review.
An accepted line is a control for the edit. It does not certify the
entire source as error-free.

| Profile | Checks and input |
| --- | --- |
| `prose` | Default prose rules, Markdown input |
| `near` | Add the optional near-spelling check |
| `policy` | Also select the developer glossary and use the long form of the server term only for the MDN translation repository |
| `configured` | Same policy, with `line-comments` for the code fragments |
| `technical` | Same as `configured`, plus [six Japanese usage examples](technical.json) for all repositories |

To try just the Japanese examples from a checkout, run
`typolice --prose --config testdata/evaluation/technical.json --check ja-usage "デバックを実行する。"`.
They give review suggestions. They leave the choice between `サーバ` and `サーバー` to each publication.

The MDN setting models one publication's choice in a recorded edit.
It makes no claim about that project's current style guide. Code samples
are single lines with complete tokens. This does not measure full-file
parsing in the source languages.

The job summary and log show counts and rates by split, document category
and edit kind. Precision is TP divided by predictions. Recall is TP divided
by labels. A zero denominator gives `n/a`. Documents may contribute to
multiple kinds. Generated [prose fixtures](../prose/README.md) appear
separately. They have no repository-specific policy or fragment inputs.

### Reading the first comparison

The pre-change scorer at `d18e742` used Markdown for all lines. Its
per-example counts matched the published v0.1.0 CLI with the same options.
Compare `policy` across builds to keep the same options, then compare
`configured` to measure the separate effect of selecting a fragment format.

| Evaluation subset | TP | FP | FN | Recall |
| --- | ---: | ---: | ---: | ---: |
| Default prose, either build | 10 | 0 | 25 | 28.57% |
| Near spelling, either build | 12 | 0 | 23 | 34.29% |
| Earlier policy | 12 | 0 | 23 | 34.29% |
| Updated policy | 15 | 0 | 20 | 42.86% |
| Updated policy and fragments | 16 | 0 | 19 | 45.71% |

All 35 corrections have a paired control. Of the 19 remaining misses,
seven fall outside the spelling heuristics, five involve context-sensitive
names, three involve editorial conventions, three need additional names
and one requires spacing at a language boundary. Only one of ten Japanese
article corrections was found. Most examples involve capitalization or
developer tools. Zero observed false positives on this sample cannot
establish a general false-positive rate.

The separate development set went from 22 to 30 of 56 corrections with
the same policy and to 32 with fragment handling. The generated fixtures
had 23 matches, no false positives and no misses across 32 examples per
profile in both builds.

### Checking a new sample

The comparison below uses the same `configured` options before and after
adding six contextual tool names. The starting point is commit `b6707f4`.
Each cell reports TP / FP / FN. The last column also applies the optional
Japanese usage examples. The validation documents were held back from
tuning. The candidate rules were selected before scoring these documents.

| Split | Before | With tool names | With usage examples too |
| --- | --- | --- | --- |
| Development | 32 / 0 / 24 | 36 / 0 / 20 | 37 / 0 / 19 |
| Evaluation | 16 / 0 / 19 | 19 / 0 / 16 | 19 / 0 / 16 |
| Validation | 13 / 2 / 31 | 15 / 2 / 29 | 15 / 2 / 29 |

On validation, recall rose from 29.55% to 34.09%. The new matches were
one capitalization change and one transposition. Both extra predictions
were already present on one pair, once before and once after the edit.
Only one of 25 Japanese article corrections matched. The Japanese usage
examples added one development match and no held-back matches.

The profiles leave `ja-space` and `ja-compact` off. Opposite spacing
policies cannot be inferred from the language alone. In a separate
`ja-space` check, applying one suggestion reproduced the accepted line
for two development pairs and one evaluation pair, with no additional
matches in validation. The byte ranges differed from the labels.
These three suggestions do not count as exact matches. Support for
technical names containing digits or periods made no difference on
these articles. Its coverage comes from synthetic tests.

### Reviewing a baseline change

[baseline.jsonl](baseline.jsonl) stores a key and the TP, FP and FN counts
for each example and profile. The job fails on a missing or new key, a lost
match, a new false positive or a new miss, even when the totals improve.
An unavailable source fails verification. A partial run cannot pass.

Use `--report-only` to inspect scores or `--write-baseline /tmp/candidate.jsonl`
to write a separate candidate. Compare the per-example diff and review
the reasons for changes before updating the baseline. Keep evaluation
examples out of rule selection. Once a result guides a change, use fresh
held-out documents to estimate its effect.

To check an earlier scorer, pass `--scorer PATH --markdown-code --report-only`.
That scorer must support per-example counts, the developer glossary and
Japanese usage policies. The Markdown override omits the fragment format.

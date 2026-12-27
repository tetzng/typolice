# Rules and false positives

Run `typolice --prose --explain "AWS S3"` to see the rule ID and its reason.
Use these IDs in [project settings and suppression comments](configuration.md).
For a one-off exception, [suppress one line](configuration.md#keep-a-spelling-in-an-example).
For a spelling your team accepts throughout the project, use `allow`.

## Dictionary rules

| ID | Example input | When to keep the original |
| --- | --- | --- |
| `spelling` | `Github` | Use code spans for identifiers and commands. |
| `aws-prefix` | `AWS S3` | Suppress the rule on a line that quotes historical wording. |
| `abbreviation` | `GCP` | Use `--abbreviations=false` if your project permits abbreviations. |
| `rename` | `Google Cloud Platform` | Keep the former name for historical references. |
| `ambiguous` | `open AI` | Keep the space if the text describes an open model. |
| `custom` | `OrbitDesk` with [a project alias](dictionaries.md#import-a-project-glossary) | Check which dictionary won with `--inspect`. |
| `glyph` | `0penAI` with `--prose --check-glyphs` | Check whether the digit identifies a different product. |

## Optional document checks

Use `--prose --check NAME`. Repeat `--check` to select more than one check.
Repeating the same name has no effect.
Each check reports its own ID. The acronym check also reports
`acronym-redundancy`. All
suggestions in this table require review and never qualify for automatic fixes.

| Check | Example input | How to avoid false positives |
| --- | --- | --- |
| [`near-spelling`](#review-spelling-mistakes-in-names) | `GtiHub` | Check whether a similar name belongs to another product. |
| [`acronym`](#check-acronyms-in-one-document) | `Amazon Simple Storage Service (SQS)` | Check the expansion before replacing the acronym. |
| `acronym` also reports `acronym-redundancy` | `API interface` | Suppress the rule for a fixed name that repeats a word. |
| [`repeated-word`](#check-repeated-words) | `the the` | Quote intentional repetitions. |
| [`protocol`](#review-protocol-names-and-release-versions) | `HTTP 2` | Put literal protocol strings in code spans. |
| `release-version` | `Version: v 1.2.3` | Check the version against the release tag. |
| [`unit-case`](#review-unit-symbols-and-spacing) | `10 Mb (megabytes)` | Verify the written unit first. |
| `unit-space` | `100ms` | Choose this check only for spaced units. |
| `unit-compact` | `100 ms` | Choose this check only for compact units. |
| [`ja-space`](#review-spacing-in-japanese-text) | `GitHubを使う` | Choose this check for spaces around Latin words. |
| `ja-compact` | `GitHub を使う` | Choose this check to omit those spaces. |
| `counter-space` | `3件` | Choose this check for spaces before counters. |
| `counter-compact` | `3 件` | Choose this check to omit those spaces. |
| `ja-punctuation` | `「 GitHub 」` | Keep literal UI text in code spans. |
| [`consistency`](#review-inconsistent-names-in-one-document) | `FooBar and Foo Bar` | Confirm both names refer to the same thing. |
| [`katakana`](#compare-katakana-spellings) | `サーバとサーバー` | Register approved names in your dictionary. |
| [`ja-usage`](#review-japanese-usage) | `申し込みと申込み` | Include context in project examples. |
| [`ja-punctuation-style`](#review-punctuation-and-brackets) | `例、次．` | Separate paragraphs with blank lines. |
| `brackets` | `（GitHub)` | Keep technical notation in code or math. |
| [`ja-particle`](#review-repeated-japanese-particles) | `設定をを変更する` | Check names and quotations before removing a particle. |

## Explain suggestions

Use `--explain` with either matching mode. Each line shows the confidence, rule ID, and reason for one suggestion.

```console
$ typolice --prose --explain "AWS S3, gIt hUb, an open AI model, GCP, Google Cloud Platform"
[high aws-prefix] "AWS S3" -> "Amazon S3" (S3 uses the Amazon prefix)
[high spelling] "gIt hUb" -> "GitHub" (letter case and extra space)
[review ambiguous] "open AI" -> "OpenAI" (check whether this refers to the company)
[review abbreviation] "GCP" -> "Google Cloud" (expand the abbreviation if your style guide requires it)
[review rename] "Google Cloud Platform" -> "Google Cloud" (keep the former name in historical references)
Total suggestions: 5
```

Use `--abbreviations=false` to keep `GCP`. An explicit custom alias still wins.
Custom rules and ambiguous names such as `Open AI` need review by default.
Suggestions leave the input unchanged. By default, typolice exits with status 0 even when it finds typos.

In Go, call `checker.Diagnostics(text)` to get each `Finding` with its `RuleID`, `Confidence`, `SafeToFix`, and `Reason`.
Only high-confidence prose matches qualify for a fix. Literal matches can overlap or fall inside identifiers.
Use `checker.WithoutAbbreviations()` to accept abbreviations without changing the original checker.

## Check plain text

Use `--prose` before positional arguments to check built-in names at word boundaries.
The default mode still reports literal substrings and overlaps.

```console
$ typolice --prose "myGithubClient、GithubでCHATGPTとAWS EC2 Auto Scalingを使う。"
Typo: Github, Preferred: GitHub
Typo: CHATGPT, Preferred: ChatGPT
Typo: AWS EC2 Auto Scaling, Preferred: Amazon EC2 Auto Scaling
Total typos found:  3
```

Prose mode accepts Japanese text next to a name. Latin letters, digits, and underscores block a match.
It ignores ASCII case for built-in names. The aliases `GCP` and `Google Cloud Platform` require exact spelling.
Spaces can repeat or disappear at allowed breaks, as in `Chat　GPT`, `Git Hub`, and `VSCode`.
Ordinary, nonbreaking, and full-width spaces count. Tabs and newlines separate names by default.
You can [require spaces or review tabs](configuration.md#control-spacing-in-prose).
Only registered names accept punctuation variants or alternate AWS and Amazon prefixes.

On the development branch, prose mode recognizes [Amazon GameLift](https://aws.amazon.com/gamelift/)
as a family and checks the full names `Amazon GameLift Servers` and `Amazon GameLift Streams`.
It never adds a product suffix to the family name. It also recognizes
[Amazon WorkSpaces Secure Browser](https://docs.aws.amazon.com/service-authorization/latest/reference/list_workspaces-web.html).
The former dictionary entry `Amazon WorkSpaces Secure Browse` now gives a review-only
suggestion in prose mode. Literal mode keeps the old dictionary.

The earliest match wins. At the same position, the longest name wins.
A correct name protects its entire range without a warning.
By default, custom aliases match exact substrings, even inside identifiers.
For the same range, the last matching dictionary overrides the built-in suggestion.

## Unicode comparisons

Two optional flags change how prose mode compares text and aliases.
Use either flag or both. To limit comparisons to selected custom names,
use [project settings](configuration.md#normalize-selected-custom-aliases) instead.

- `--fold-width` compares fullwidth ASCII letters and digits with their ASCII forms.
  It leaves halfwidth kana, punctuation, and keycap emoji alone.
- `--nfc` applies Unicode NFC. For example, a custom alias `Café` also matches
  `Cafe` followed by the combining acute accent U+0301.

```console
$ typolice --prose --fold-width --explain "ＧｉｔＨｕｂ"
[review spelling] "ＧｉｔＨｕｂ" -> "GitHub" (Unicode spelling)
Total suggestions: 1
```

Typolice folds width before NFC. It never applies NFKC.
Dictionary precedence and rule IDs use the comparison spelling.
Two aliases in one dictionary cannot have the same comparison spelling.
Preferred forms, `allow` entries, suppression comments, and reported ranges keep their original spelling or bytes.
A match whose spelling changed during comparison defaults to `review` and cannot qualify for automatic fixes,
even if a project sets its confidence to `high`.

In Go, set `typolice.Project{FoldWidth: true, NFC: true}` and call `project.NewChecker(true, overlays...)`.
Both options require prose mode.

Use `--prose --check-glyphs` to review lookalikes and invisible characters in built-in names.
In Go, set `typolice.Project{CheckGlyphs: true}` and call `project.NewChecker(true)`.

```console
$ typolice --prose --check-glyphs --explain "0penAI"
[review glyph] "0penAI" -> "OpenAI" (digit/letter lookalike U+0030 at byte 0 of match)
Total suggestions: 1
```

The `glyph` rule checks for these characters.

- Zero-width spaces and joiners, word joiners, soft hyphens, and U+FEFF inside a name.
- U+2010 through U+2014, U+2212, and U+FF0D in place of an ASCII hyphen, as in `AWS X‑Ray`.
- `0` in place of `O`, `O` in place of `0`, and `1` in place of `I` or `l` when the next letter is unambiguous.

The rest of the name must match a preferred spelling, including spaces, apart from ASCII case and any enabled Unicode comparisons.
Custom aliases keep their usual precedence. Use `--explain` to see the first suspect character
and its zero-based byte offset within the original match. Glyph suggestions always require review,
even if you set `"glyph": "high"`. They never qualify for automatic fixes.

## Protected text and Markdown

For ordinary prose, use `typolice.NewProseChecker(overlays...)` with `Check` or `Findings`.
Offsets refer to the original bytes. Malformed UTF-8 interrupts a built-in name.
Prose mode skips ASCII URLs, email addresses, mentions, and paths with slashes or backslashes.
It also skips common host and file suffixes such as `github.com` and `github.md`.
Spaces and Japanese characters end these spans, even in quoted paths.
For single-line Markdown links, it checks the label and skips the parenthesized destination.
These exclusions apply to custom aliases too.

By default, prose mode skips Markdown code in all inputs. An open backtick or tilde fence
protects the rest of the document until a matching fence of at least the same length.
A tab or four leading spaces mark a code line. Inline code can span lines within a paragraph.
An unmatched inline backtick run leaves the following text visible.
The code scanner does not parse nested lists or block quotes.

With `--prose --explain`, `# GITHUB` and `> Gitlab` get `review`. In body text, `GITHUB` gets `high`.
This applies to lines marked with `>` and all-caps headings that start with one to six hashes and a space or tab.
Prose mode recognizes a single word fragment in `*` or `**`.
It reports `Git**hub**` for review and accepts `Git**Hub**`.
These suggestions keep the original byte ranges and never qualify for automatic fixes.

Prose mode skips commands such as `aws s3 cp local s3://bucket/` and
`npm install typescript`. It still checks `aws s3` on its own.
It recognizes common AWS CLI operations, `npm install`, and `npm i`.
A line that starts with a `$` or `%` prompt can use any command.
Pipelines can also start with `echo`, `cat`, or `printf`.
A comma, a semicolon, or a line break separates the command from the next sentence.
Use inline code for complex shell syntax or ambiguous arguments.

It also skips package references such as `@scope/typescript`, `typescript@5`,
`import ts from "typescript"`, `require("typescript")`, and `from openai import Client`.

## Check developer names for a document date

Use `--prose --glossary developer` to check product names. Add `--as-of YYYY-MM-DD`
for older documents. The default date is the bundled snapshot, 2026-12-27 on the development branch and 2026-12-26 in v0.2.0.

```console
$ typolice --prose --glossary developer "Postgre SQL and dockercompose"
Typo: Postgre SQL, Preferred: PostgreSQL
Typo: dockercompose, Preferred: Docker Compose
Total typos found:  2

$ typolice --prose --glossary developer --as-of 1995-12-31 "postgres95 and postgresql"
Typo: postgres95, Preferred: Postgres95
Total typos found:  1
```

The [glossary](https://github.com/tetzng/typolice/blob/main/internal/prose/glossary.go) records each source, check date, and coverage period.
These dates define when typolice checks a spelling. They do not specify product launch dates.

- In 1995, check `Postgres95`. Skip the 1996 transition year.
- From 1997, check `PostgreSQL`. Typolice never suggests replacing `Postgres95` with `PostgreSQL`.
- From 2020, also check `MySQL`, `SQLite`, and `Docker Compose`.
- From 2026-12-26, also check `Bitbucket`, `ESLint`, `Jupyter`, `MongoDB`, `npm`, and `WebPageTest`.
- From 2026-12-27, the development branch also checks `Babel`, `Prettier`, `Python`, `React`, `Vite`, and `webpack`.

The tool names added in December 2026 stay at `review` even when you set `spelling` to `high`.
Typolice never fixes them automatically. A command or package can use a different spelling.
Typolice checks `WebPageTest` as one word to avoid flagging phrases such as "a web page test".
With `--check near-spelling`, typolice also suggests `MongoDB` for `MonoDB`.

For `Babel`, `Prettier`, `Python`, and `React`, typolice looks for adjacent Japanese text
or a technical term specific to the tool. For example, it suggests `Python` in
`pythonを使う` and `React` in `react components`. It skips `a python can react`.
It also skips package and file names such as `babel-loader` and `vite.config.ts`.
If your dictionary prefers a different capitalization of one of the six new names,
both the spelling and near-spelling checks defer to that choice.

The date affects only the glossary. Lowercase `mysql` and `docker compose` can be commands.
Their suggestions require review and never qualify for automatic fixes.
Use Markdown code spans to skip commands such as `docker compose up`.
The glossary uses the prose spelling rules even when the project disables the general dictionary.
Project exemptions and dictionaries still apply. Use `--inspect` to see which dictionary wins.

In Go, call `(typolice.Project{Glossary: "developer", AsOf: "1995-12-31"}).NewChecker(true)`.
Omit `AsOf` to use the snapshot date.

## Review spelling mistakes in names

Use `--prose --check near-spelling` to review a swapped pair of adjacent letters,
a missing letter, or a doubled letter.

```console
$ typolice --prose --check near-spelling --explain "GtiHub, TypeScipt, and GitHubb."
[review near-spelling] "GtiHub" -> "GitHub" (adjacent letters swapped)
[review near-spelling] "TypeScipt" -> "TypeScript" (missing letter)
[review near-spelling] "GitHubb" -> "GitHub" (doubled letter)
Total suggestions: 3
```

The general rule uses active built-in names of 6 to 32 ASCII letters, including names from the selected glossary.
The name must keep its case. Since v0.2.0, a doubled letter can
include a lowercase copy immediately before a capital that follows a lowercase
letter, as in `JavasScript`. A suggestion still requires a lowercase letter
and a capital after the first character.
This reduces false alarms in ordinary prose but misses some typos, such as `Gitub`.

On the development branch, the developer glossary also checks the four context-sensitive names above.
In the same contexts, it checks for swapped adjacent letters or a missing consonant inside the name.
The first and last letters must match. For example, it suggests `React` for `Raect` in
`Raectを使う` and `Babel` for `Bael` in `Bael plugin`. It leaves `Rect` alone.

Dictionary matches take precedence. If more than one name fits, the check stays silent.
Every suggestion requires review and never qualifies for an automatic fix.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleNearSpelling)`.

## Check acronyms in one document

Use `--prose --check acronym` to compare a name with the uppercase acronym in parentheses.

```console
$ typolice --prose --check acronym --explain "Amazon Simple Storage Service (SQS) API interface"
[review acronym] "SQS" -> "S3" (Amazon Simple Storage Service is abbreviated as S3)
[review acronym-redundancy] "API interface" -> "API" (the last word repeats part of the acronym)
Total suggestions: 2
```

The check recognizes these exact names in a single prose span.

- Amazon Simple Storage Service (S3)
- Amazon Simple Queue Service (SQS)
- `Google Cloud Platform (GCP)`
- Application Programming Interface (API)
- Personal Identification Number (PIN)

A valid definition accepts the acronym there and later in the same input.
For example, `Google Cloud Platform (GCP)` keeps the historical name review
and stops expansion suggestions for subsequent `GCP` mentions.
Earlier mentions and other files keep their usual checks.
In JSON, each translation string starts a new scope.
Explicit dictionary aliases still win. `--abbreviations=false` only disables expansion suggestions.

Plain output counts `API interface` and `PIN number` separately as style suggestions.
Both acronym rules require review and never qualify for automatic fixes.
In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleAcronym)`.

## Check repeated words

Use `--prose --check repeated-word` to review adjacent words with identical spelling and case.

```console
$ typolice --prose --check repeated-word --explain "Read the the GitHub GitHub guide."
[review repeated-word] "the the" -> "the" (the same word appears twice)
[review repeated-word] "GitHub GitHub" -> "GitHub" (the same word appears twice)
Total suggestions: 2
```

The check compares words made of ASCII letters separated by spaces or tabs.
It reports the first pair in each run. Punctuation, table cell boundaries, and line breaks end a run.
The check skips paired quotes on one line, lines marked with `>`, and bracketed text such as Markdown link labels.
Straight quotes after a digit or a Latin letter do not start a quote.
An apostrophe in a decade such as `'90s` also leaves the next words visible.
After whitespace, a straight quote before text or an ellipsis starts a new quote.
A single sentence separator followed by whitespace or the end of a span can also follow a closing quote.
In HTML, quotation marks such as `&quot;` also delimit quotes. Each image label has its own quote scope.
In JSON, quotes inside one decoded value have no effect on other values.
It also skips common deliberate repetitions of `had`, `that`, `very`, `so`, `no`, and `bye`.
Dictionary matches take precedence. For example, `Github Github` still produces two spelling suggestions.
When `near-spelling` is enabled, `GtiHub GtiHub` also produces two spelling suggestions.
Repeated words never qualify for automatic fixes.
In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleRepeatedWord)`.

## Review protocol names and release versions

Use `--prose --check protocol` to review the exact spellings `HTTP 2` and `OAuth2.0`.
Use `--prose --check release-version` to review a double dot in a two-part version
or a space after `v` in a three-part version.

```console
$ printf 'HTTP 2 and OAuth2.0\nRelease: v1..2\nVersion: v 1.2.3\n' | typolice --prose --check protocol --check release-version --explain --stdin
[review protocol] "HTTP 2" -> "HTTP/2" (protocol notation)
[review protocol] "OAuth2.0" -> "OAuth 2.0" (protocol notation)
[review release-version] "v1..2" -> "v1.2" (release version notation)
[review release-version] "v 1.2.3" -> "v1.2.3" (release version notation)
Total suggestions: 4
```

The release check requires a line with the label `Release:`, `Release version:`, or `Version:`
and a single version. It ignores label case. It skips ordinary decimals and versions in sentences.
Dictionary matches take precedence. Both checks require review and never qualify for automatic fixes.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleProtocol, typolice.RuleReleaseVersion)`.

## Review unit symbols and spacing

Use `--prose --check unit-case` to compare a unit symbol with its name in parentheses.
Check the intended meaning before editing. The written name could be wrong.

```console
$ typolice --prose --check unit-space --check unit-case --explain "Wait 100ms. Limit 10 Mb (megabytes). Delay 20 MS (milliseconds)."
[review unit-space] "100ms" -> "100 ms" (unit spacing)
[review unit-case] "10 Mb" -> "10 MB" (verify the symbol against the written unit)
[review unit-case] "20 MS" -> "20 ms" (verify the symbol against the written unit)
Total suggestions: 3
```

The case check distinguishes `MB` (megabytes) from `Mb` (megabits), and `ms` (milliseconds) from `MS` (megasiemens).
It leaves a symbol alone without a written name. A case conflict takes priority over spacing.

Choose at most one unit spacing check. Use `--check unit-space` for `100 ms` or `--check unit-compact` for `100ms`.
These checks keep the number and symbol unchanged. They skip `MS` without a written name.
All three checks require a standalone unsigned integer and zero or one ASCII space.
They skip decimals, grouped numbers, and common command and configuration syntax.
Dictionary matches take precedence. Every suggestion requires review and never qualifies for an automatic fix.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleUnitCase, typolice.RuleUnitSpace)`.
Use `typolice.RuleUnitCompact` for the opposite convention.

## Review spacing in Japanese text

Use `--prose` and select each convention with `--check`. Use `--locations` to see leading and trailing spaces.

```console
$ typolice --prose --check ja-space --check counter-space --check ja-punctuation --locations "GitHubを使う。3件、Go 1.25、「 GitHub 」"
arg[1]:1:1: [review ja-space] "GitHub" -> "GitHub⟨space⟩" (Japanese and Latin word spacing)
arg[1]:1:11: [review counter-space] "3件" -> "3⟨space⟩件" (Japanese counter spacing)
arg[1]:1:22: [review ja-punctuation] "「⟨space⟩" -> "「" (Japanese punctuation spacing)
arg[1]:1:30: [review ja-punctuation] "⟨space⟩」" -> "」" (Japanese punctuation spacing)
Total suggestions: 4
```

- Choose `ja-space` for `GitHub を使う` or `ja-compact` for `GitHubを使う`.
  These checks look for ASCII words next to kanji, hiragana, or katakana.
  They also recognize `HTML5`, `CSS3`, `IPv4`, `IPv6`, `S3`, `EC2`, `Node.js`, `Next.js`, and `Vue.js` as written.
  For example, `ja-space` suggests `Node.js を使う` for `Node.jsを使う` and skips `app.jsを開く`.
  The dictionary handles spaces inside names such as `Git Hub`.
- Choose `counter-space` for `3 件` or `counter-compact` for `3件`.
  The checks recognize unsigned ASCII integers before `件`, `個`, `人`, `本`, `枚`, `台`, and `回`.
  They skip versions such as `Go 1.25`.
- Use `ja-punctuation` to flag ASCII spaces inside `「」`, `『』`, `（）`, `【】`, `〈〉`, and `《》`,
  or before `、`, `。`, `！`, and `？`. Each side of a quotation gets its own suggestion.

To use compact forms for all three spacing conventions, run this command.

```console
$ typolice --prose --check unit-compact --check counter-compact --check ja-compact --locations 'Wait 100 ms. GitHub を使う。3 件'
arg[1]:1:6: [review unit-compact] "100⟨space⟩ms" -> "100ms" (unit spacing)
arg[1]:1:14: [review ja-compact] "GitHub⟨space⟩" -> "GitHub" (Japanese and Latin word spacing)
arg[1]:1:25: [review counter-compact] "3⟨space⟩件" -> "3件" (Japanese counter spacing)
Total suggestions: 3
```

Word and counter checks compare zero and one ASCII space. You can select one policy from each pair.
All five checks skip protected text such as inline code. They require review and never qualify for automatic fixes.

In Go, call `checker, err := typolice.NewProseChecker().WithChecks(typolice.RuleJASpace, typolice.RuleCounterCompact, typolice.RuleJAPunctuation)`.
Use `typolice.RuleJACompact` and `typolice.RuleCounterSpace` for the opposite conventions.

## Review inconsistent names in one document

Use `--prose --check consistency --locations` to see both spellings, their counts,
and each occurrence. For example, save `{"builtins":[]}` in `consistency.json`
to check consistency alone. This also disables the usual suggestion for a lone `Open AI`.

```console
$ typolice --config consistency.json --prose --check consistency --locations "OpenAI and Open AI"
arg[1]:1:1: [review consistency] "OpenAI" (consider OpenAI (1) or Open AI (1) for your dictionary)
arg[1]:1:12: [review consistency] "Open⟨space⟩AI" (consider OpenAI (1) or Open AI (1) for your dictionary)
Total suggestions: 2
```

The check also finds names outside the dictionary, such as `FooBar` and `Foo Bar`.
It compares two capitalized ASCII words with and without one ordinary space.
The second word can be an uppercase acronym. Letter case must match.
Both forms must appear in the same input or the same JSON string value.
Markdown code and link destinations do not count.

Counts include non-overlapping occurrences before suppressions. If both `FooBar`
and `BarBaz` appear, `Foo Bar Baz` contributes one `Foo Bar`. If only `BarBaz`
appears, it contributes one `Bar Baz`.
Dictionary suggestions take priority where ranges overlap.
Choose the spelling for your project and add the other form as an alias in
[your dictionary](dictionaries.md). Typolice never picks a winner by frequency.
JSON Lines includes the counts in `reason` and omits `preferred`.
With `--redact`, the report hides both names and the reason.

In Go, call `checker.WithChecks(typolice.RuleConsistency)` and read
`Diagnostic.Reason`. These reviews leave `Preferred` empty and `SafeToFix` false.

## Compare katakana spellings

Use `--prose --check katakana` to review mixed spellings in one input or JSON string value.

```console
$ typolice --prose --check katakana --locations "サーバとサーバー"
arg[1]:1:1: [review katakana] "サーバ" (consider サーバ (1) or サーバー (1) for your dictionary)
arg[1]:1:5: [review katakana] "サーバー" (consider サーバ (1) or サーバー (1) for your dictionary)
Total suggestions: 2
```

The check compares whole runs of katakana. It ignores one final long vowel mark
(`ユーザ` and `ユーザー`), internal middle dots (`クラウドサービス` and `クラウド・サービス`),
and width (`ｸﾗｳﾄﾞ` and `クラウド`). Locations include the original halfwidth voicing marks.
With three or more spellings, each review shows that spelling's count and the number of distinct forms.

The check skips custom aliases and katakana runs in your dictionary's preferred names.
A single spelling produces no review. Typolice never chooses a preferred form or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleKatakana)`.

## Review Japanese usage

Use `--prose --check ja-usage` to find mixed spellings of `申し込み` and `申込み`.
Both forms must appear in the same input or JSON string value.
The check reports both forms without picking a winner.
It skips quoted labels such as `「申込み」` and names immediately followed by `ボタン`.

To check your team's wording, save examples in `team.json`.

```json
{
  "jaUsage": {
    "確認してください": ["確認して下さい"],
    "GitHub": ["ギットハブ"]
  }
}
```

```console
$ typolice --config team.json --prose --check ja-usage --locations "ギットハブで確認して下さい。"
arg[1]:1:1: [review ja-usage] "ギットハブ" -> "GitHub" (project usage example)
arg[1]:1:7: [review ja-usage] "確認して下さい" -> "確認してください" (project usage example)
Total suggestions: 2
```

Register a phrase for each use. Typolice matches exact examples and leaves `水を下さい` alone.
An example must contain Japanese text. Bare `下さい` and `ください` are invalid because their role depends on context.
The check skips paired quotes and parentheses on the same line, including
HTML quotation marks written as character references. An unmatched opening
mark leaves the rest of the line available for review.
It also skips adjacent readings such as `ギットハブ（GitHub）` and explanations such as `ギットハブと読む`.
These checks use nearby words and punctuation. They cannot infer grammar or verify the labels in your UI.

### Choose a spelling for one publication

Both `サーバ` and `サーバー` are accepted by default. To prefer the long
form, save `{"jaUsage":{"サーバー":["サーバ"]}}` in `house.json` and run
`typolice --config house.json --prose --check ja-usage --text "HTTP サーバの設定"`.
To prefer the short form, use `{"jaUsage":{"サーバ":["サーバー"]}}` instead.
The check leaves longer katakana words such as `サーバールーム` alone.
This behavior for long vowels inside compounds was added in v0.2.0.

The examples share the [custom dictionary limits](dictionaries.md#custom-dictionary-limits).
Ordinary dictionaries take priority. All `ja-usage` suggestions require review.
In Go, set `Project.JAUsage`, call `project.NewChecker(true)`, then call `checker.WithChecks(typolice.RuleJAUsage)`.

## Review punctuation and brackets

Use either check on its own or run both together.

```console
$ typolice --prose --check ja-punctuation-style --check brackets --locations "例、次．（GitHub)"
arg[1]:1:4: [review ja-punctuation-style] "．" (paragraph mixes 、。 and ，．)
arg[1]:1:12: [review brackets] ")" (brackets differ in width)
Total suggestions: 2
```

`ja-punctuation-style` reports the first switch between `、。` and `，．` in each paragraph.
It ignores ASCII punctuation, numeric separators such as `３．１４`, and dots in names such as `Node.js`.
It also skips punctuation inside `「」`, `『』`, and `【】` so UI labels can keep their wording.

`brackets` checks nested pairs of `()`, `（）`, `[]`, `［］`, `「」`, `『』`, `【】`, `〈〉`, and `《》`.
It distinguishes mixed widths, unclosed brackets, and unmatched closing brackets.

Both checks start over at blank lines, fenced code blocks, and each JSON string value.
In HTML, common block elements separate paragraphs. Blank lines in the HTML source have no effect.
They skip Markdown code and math delimited by `$…$`, `$$…$$`, `\(…\)`, or `\[…\]`.
Keep single dollar signs next to their formula, without inner spaces.
A dollar followed by a digit cannot close inline math, so prices such as $5 and $10 remain visible.
Escape literal dollar signs in ambiguous text. These delimiters are a heuristic for common notation.
A pair can enclose inline code. Neither check chooses a replacement or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleJAPunctuationStyle, typolice.RuleBrackets)`.

## Review repeated Japanese particles

```console
$ typolice --prose --check ja-particle --locations "設定をを変更する"
arg[1]:1:3: [review ja-particle] "をを" (possible repeated object particle)
Total suggestions: 1
```

This check looks for exactly two adjacent `を` after at least two kanji or katakana characters
and before common actions such as `変更する`, `保存します`, and `開く`.
It skips paired quotes, Markdown code, math, and matching project names.
It also skips HTML `q` and `blockquote` text and simple Markdown `>` paragraphs
with unmarked continuation lines. Use a blank line to end a quoted paragraph.
Other particles can start a word, as in `母ははじめに`, so the check leaves them alone.
It uses a short list of verb forms and cannot identify every name or intentional repetition.
Review the pair in context. Typolice never suggests a deletion or applies a fix.
In Go, call `checker.WithChecks(typolice.RuleJAParticle)`.

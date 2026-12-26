# Literal search comparison

The literal checker uses reverse Aho-Corasick. It reports all
occurrences in one pass, even when many aliases share a prefix. Scanning
backward yields descending start offsets and the longest match first at
each offset. Reversing the results gives the required start and spelling
order because shorter matches at the same start are prefixes of longer ones.
The first version used a dense table with 256 pointers per state.

## Scan cost

`internal/matchbench` compares ordered byte ranges, spellings and corrections.
Short tests try every alias at every byte, including overlapping matches
and later dictionary overrides. Large benchmarks check each result set
against `Checker.Findings`. These test-only engines use literal substrings.
Prose matching has separate rules.

The table records the original comparison. `Checker` was the previous
implementation. In new runs, `Checker` runs the algorithm labeled `ReverseAC`
below. The table shows median milliseconds with ranges and median allocations per
scan. Each 1 MiB input repeats either `AWS S3\n` or the 1,123 sorted aliases
separated by newlines. The scans returned 149,796 and 55,368 hits respectively.

| Engine | Repeated ms | Bytes / allocs | All aliases ms | Bytes / allocs |
| --- | ---: | ---: | ---: | ---: |
| Checker | 7.89 (7.29 to 8.01) | 28,115,130 / 70 | 762 (754 to 783) | 8,488,192 / 4,620 |
| Trie | 3.62 (3.47 to 3.65) | 21,432,640 / 29 | 11.7 (10.4 to 13.3) | 7,006,528 / 24 |
| ReverseAC | 3.59 (3.46 to 3.76) | 21,432,640 / 29 | 10.4 (10.2 to 12.4) | 7,006,528 / 24 |
| Words | 209 (197 to 249) | 21,432,656 / 30 | 79.1 (77.7 to 82.2) | 7,006,528 / 24 |
| RegexTrie | 33.5 (33.4 to 34.9) | 37,463,704 / 149,835 | 32.6 (29.7 to 35.2) | 10,338,184 / 169 |

The baseline finds unique aliases and rescans once per matched alias.
A separate CPU profile on all aliases showed most time in string search.
The word index tries multiple first-word lengths at each byte to preserve
substring matches. Frequent first words such as `AWS` require many phrase
checks. RegexTrie compiles three escaped literals and uses a trie for the
rest. It allocates per regex match and sorts the combined results.

## End-to-end check

Two temporary builds replaced only the literal matcher. These are fresh
process times in milliseconds, including startup, reading and output.
All builds returned identical stdout, empty stderr and success.

| Input | Checker | Trie | ReverseAC |
| --- | ---: | ---: | ---: |
| README | 23.9 (22.2 to 25.0) | 9.75 (9.13 to 10.1) | 15.1 (14.2 to 17.1) |
| Repeated | 121 (120 to 123) | 106 (105 to 108) | 113 (112 to 116) |
| All aliases | 833 (828 to 845) | 59.2 (58.2 to 61.1) | 65.2 (63.8 to 67.1) |
| Long prefix | 27.6 (26.4 to 29.1) | 837 (824 to 850) | 16.1 (15.1 to 16.6) |

The forward trie starts faster but restarts at each byte. An overlay with
127 `a` bytes followed by `b` makes it retrace that prefix over 1 MiB of
`a` bytes without a single match. ReverseAC avoids that cost. It also has a
tradeoff on the README. Its warm scan took 32 µs (31 to 45) versus the
baseline's 24 µs (23 to 24), a small fraction of process time.

These local prototype measurements used Go 1.27.5 on a shared Apple M2 Max
running macOS. After warmup, five rounds cycled through the scan engines.
Six CLI rounds used all permutations of the three builds with output captured
in memory. The benchmarks exclude construction and keep all indexes live.
The baseline and README refer to the prototype snapshot. Remeasure against
the current CLI before shipping.

```sh
go test ./internal/matchbench
for round in 1 2 3 4 5; do
  go test ./internal/matchbench -run '^$' -bench BenchmarkLiteral -benchmem -benchtime=100ms
done
```

## Literal index size

Build the trie with sparse edges, then copy each failure state's transition
row and replace its explicit edges. This keeps the search to one table
lookup per known byte. The built-ins need 11,626 rows and 61 columns.
The original table used 256 pointers per row. A separate CPU profile
showed transition construction and garbage collection among its largest
costs. The new table stores integers and contains no pointers.

These are medians from six alternating rounds after warmup on the same
Go 1.27.5 and Apple M2 Max setup. Build bytes include temporary storage.
CLI columns show elapsed milliseconds for `--text 'AWS S3'` with and
without a dictionary that maps `AWS S3` to `Storage`.

| Index | Build ms | Build bytes | Short CLI ms | With override ms | Binary bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| Dense | 10.29 (9.23 to 12.24) | 27,721,640 | 15.74 (13.22 to 17.21) | 14.87 (13.66 to 15.45) | 4,169,138 |
| Sparse edges | 0.70 (0.67 to 0.72) | 1,227,739 | 5.81 (4.95 to 7.06) | 5.31 (4.73 to 5.71) | 4,169,106 |
| Compact table | 1.06 (0.99 to 1.26) | 8,238,608 | 6.93 (5.76 to 8.11) | 5.91 (5.78 to 6.71) | 4,169,362 |
| Prebuilt | Static | Static | 5.39 (4.13 to 6.75) | 6.16 (5.78 to 6.77) | 5,887,346 |

Sparse edges required a search through siblings. They took 4.89 ms
(4.79 to 4.98) on a clean 1 MiB scan, versus 1.82 (1.77 to 2.04)
for compact and 1.49 (1.48 to 1.60) for dense. The compact table also
slowed the warm README scan from 31 µs (30 to 36) to 49 µs (48 to 49)
and improved the all-alias scan from 12.24 ms (11.14 to 12.67) to 7.51 ms (7.28 to 9.27).

The prebuilt prototype sorted aliases before generating 16-bit transitions
and Go result tables. Six shuffled input orders produced identical files.
It added 1.72 MB to the binary. Its short CLI range overlapped the compact
table's, and overrides still required a runtime build. Only the compact
implementation ships. Its state numbers use Go integers so large custom
dictionaries can exceed 65,535 states.

For a local comparison, run the following on each revision, alternating
the binaries. The earlier prototypes are historical measurements. Compare
stdout and exit status after each run.

```sh
go test . -run '^$' -bench '^BenchmarkMatcher$/^Build' -benchmem
dir=$(mktemp -d)
go build -o "$dir/typolice" ./cmd/typolice
wc -c "$dir/typolice"
printf '%s\n' '{"Storage":["AWS S3"]}' > "$dir/override.json"
time "$dir/typolice" --text 'AWS S3'
time "$dir/typolice" --dictionary "$dir/override.json" --text 'AWS S3'
```

## Optional checks and memory use

These measurements used an Apple M2 Max and Go 1.27.5 on macOS arm64.
Each number is the median of seven runs after a warmup. The two builds
alternated order. The command-line tests used fresh processes and measured
wall time and peak resident memory with `wait4`. Each pair returned
identical output and exit status.

The first build used `3da60ce98f`, before separating CLI parsing, validation
and execution. The second includes those changes and the math scanner
below. File inputs were approximately 1 MiB. The prose input repeated a
mix of Japanese and English with one `Chat GPT` at the end. The six checks
were `unit-case`, `unit-space`, `protocol`, `repeated-word`, `consistency` and
`ja-particle`. The HTML input repeated paragraphs with one `HTTP 2` variant.

| Command | Before ms | After ms | Before MiB | After MiB |
| --- | ---: | ---: | ---: | ---: |
| Literal stdin (32 MiB) | 79.28 | 71.49 | 15.80 | 16.08 |
| Literal file | 11.95 | 14.46 | 16.08 | 16.25 |
| Prose file | 15.08 | 14.71 | 8.14 | 8.08 |
| Prose with six checks | 106.66 | 106.19 | 12.70 | 13.11 |
| Protocol in HTML | 50.74 | 50.73 | 18.20 | 18.50 |
| Correction preview | 24.74 | 28.05 | 12.41 | 12.38 |

The literal file and correction preview took longer in this sample.
A second comparison used the same two executables and inputs for 31 runs
after warmup. The median times for the literal file were 8.87 and 8.89 ms.
The preview took 20.82 and 20.81 ms. The larger differences did not persist.

Startup and input processing contribute to these times.
Prose and previews still hold the document in memory.
Dense findings can require substantially more space than this sample.

### Math delimiters

The previous scanner at `41b5c0462f` allocated a slice for each match.
Storing each pair of offsets together avoids the individual allocations.
A differential fuzz test compares the ranges with the regular expression.
The benchmark repeats a Japanese sentence containing code and math 1,024
times and checks for exactly one repeated particle outside those spans.

| Scanner | ms/op | B/op | Allocations/op |
| --- | ---: | ---: | ---: |
| Regular expression | 3.164 | 78609 | 1061 |
| Paired offsets | 1.910 | 52891 | 37 |

Run the same benchmark on both revisions by copying `math_test.go` to
the older checkout before running the first command. Run the fuzz test
on the new revision.

```sh
go test -run '^$' -bench '^BenchmarkCombinedProseChecks$' -benchmem -benchtime=350ms -count=7 .
go test -run '^$' -fuzz '^FuzzMathSpans$' -fuzztime=8s .
```

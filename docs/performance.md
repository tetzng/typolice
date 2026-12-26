# Literal search comparison

The literal checker uses reverse Aho-Corasick. It reports all
occurrences in one pass, even when many aliases share a prefix. Scanning
backward yields descending start offsets and the longest match first at
each offset. Reversing the results gives the required start and spelling
order because shorter matches at the same start are prefixes of longer ones.
The dense table costs 256 pointers per state and the scan needs the whole input.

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

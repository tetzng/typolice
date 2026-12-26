# Prose examples

Use `tuning.json` to develop matching rules. Both sets now run as regression tests.
Keep `held-out.json` separate so you can report its results independently.
Both files contain original English and Japanese examples written for this project.
Choose labels by reading the text before running the checker. Keep each input in one file only.

Each record describes one plain text or Markdown document. Its `expected` array lists corrections in reading order.
Each `range` gives zero-based UTF-8 byte offsets into the decoded `text`.
The start is inclusive and the end is exclusive. The selected bytes must spell `typo`.
Use `preferred` for the replacement and `rule` for the rule ID shown by `--explain`.
An empty array means the document needs no corrections.

Check visible prose, including link labels and names next to Japanese text.
Keep the longest service name and label each occurrence separately.
Leave correct spellings, embedded identifiers, link targets, and code examples alone.
The examples of deliberate misspellings appear inside code.

Run `go test -run '^TestProseExamples$' .` to check both files against `CheckDocument`.
The test compares every correction in order, including its byte range and rule ID.
The CLI omits offsets, so use the Go test to verify which occurrence it matched.

Track full-width Latin letters such as `ＧｉｔＨｕｂ` and embedded zero-width spaces
such as `Git\u200bHub` separately until the checker supports them.

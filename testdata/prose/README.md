# Prose examples

Use `tuning.json` to develop matching rules. Reserve `held-out.json` for evaluation.
Both files contain original English and Japanese examples written for this project.
Choose labels by reading the text before running the checker. Keep each input in one file only.

Each record describes one plain text or Markdown document. Its `expected` array lists corrections in reading order.
Each `range` gives zero-based UTF-8 byte offsets into the decoded `text`.
The start is inclusive and the end is exclusive. The selected bytes must spell `typo`.
Use `preferred` for the replacement. An empty array means the document needs no corrections.

Check visible prose, including link labels and names next to Japanese text.
Keep the longest service name and label each occurrence separately.
Leave correct spellings, embedded identifiers, link targets, and code examples alone.
The examples of deliberate misspellings appear inside code.

Run `go test -run '^TestProseExamples$' .` to validate the data.
The legacy CLI omits offsets. For a baseline, pass each document to `typolice --stdin`
and compare counts for each pair of `typo` and `preferred` within that document.
Count extra findings as false positives and missing findings as misses.

// Command typolice checks text, files, and standard input for spelling variants.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
	"github.com/tetzng/typolice/internal/diff"
	"github.com/tetzng/typolice/internal/files"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(format string, args ...any) int {
		_, _ = fmt.Fprintf(stderr, format, args...)
		return 1
	}

	a := parseArguments(args, stderr)
	if a == nil {
		return 1
	}

	if a.expected != nil && !a.fix {
		return fail("use --expect-sha256 with --fix\n")
	}
	if a.preview && a.fix {
		return fail("choose either --diff or --fix\n")
	}
	if a.preview || a.fix {
		if !a.prose || a.format != "" || len(a.fileValues) != 1 || a.readStdin || a.stdinFilename != "" || len(a.textValues)+len(a.remainingArgs)+len(a.globs) > 0 {
			return fail("use --diff or --fix with --prose and one --file only, without --format\n")
		}
		if a.redact || a.summary || a.jsonl || a.explain || a.locations || a.emitBaseline || a.baselinePath != "" || a.inspect != "" || a.failOn != "" || a.limits.maxResults != 0 || a.limits.stopAfter != 0 {
			return fail("use --diff or --fix without report formats, redaction, baselines, --inspect, --fail-on or result limits\n")
		}
	}
	if a.importPath != "" {
		if a.flagCount != 1 || len(a.remainingArgs) != 0 {
			return fail("use --import-glossary alone\n")
		}
		if err := importGlossary(a.importPath, stdout, stderr); err != nil {
			return fail("glossary: %v\n", err)
		}
		return 0
	}

	if len(a.checks) > 0 && a.inspect != "" {
		return fail("use --check without --inspect\n")
	}
	if a.format != "" && (!a.prose || a.inspect != "") {
		return fail("use --format with --prose and without --inspect\n")
	}
	if (a.foldWidth || a.nfc || a.checkGlyphs) && !a.prose {
		return fail("use --fold-width, --nfc and --check-glyphs only with --prose\n")
	}
	if a.summary && (a.jsonl || a.inspect != "") {
		return fail("use --summary without --jsonl or --inspect\n")
	}
	if a.changed && len(a.globs) == 0 {
		return fail("use --changed-lines with --glob\n")
	}
	if len(a.exclude) > 0 && len(a.globs) == 0 {
		return fail("use --exclude with --glob\n")
	}
	if len(a.globs) > 0 && (a.inspect != "" || a.readStdin || a.stdinFilename != "" || len(a.textValues)+len(a.fileValues)+len(a.remainingArgs) != 0) {
		return fail("use --glob without --inspect, text, --file, or stdin\n")
	}
	if a.inspect != "" && (a.jsonl || a.failOn != "") {
		return fail("use --inspect without --jsonl or --fail-on\n")
	}
	if a.inspect != "" && (a.limits.maxResults != 0 || a.limits.stopAfter != 0) {
		return fail("use --inspect without result limits\n")
	}
	if a.inspect != "" && (a.readStdin || a.stdinFilename != "" || len(a.textValues)+len(a.fileValues)+len(a.remainingArgs) != 0) {
		return fail("use --inspect without text, files, or stdin\n")
	}

	var known *baseline
	if a.emitBaseline || a.baselinePath != "" {
		if len(a.fileValues)+len(a.globs) == 0 || a.changed || a.readStdin || a.stdinFilename != "" || a.inspect != "" || len(a.remainingArgs)+len(a.textValues) > 0 {
			return fail("baselines require --file or --glob without other inputs, --changed-lines or --inspect\n")
		}
		if a.emitBaseline && (a.baselinePath != "" || a.summary || a.jsonl || a.explain || a.locations || a.failOn != "" || a.limits.maxResults != 0 || a.limits.stopAfter != 0) {
			return fail("use --emit-baseline without --baseline, report formats, --fail-on or result limits\n")
		}
		a.fileValues = baselinePaths(a.fileValues)
		known = &baseline{emit: a.emitBaseline, counts: make(map[string]int)}
		if a.baselinePath != "" {
			if err := known.load(a.baselinePath); err != nil {
				return fail("%v\n", err)
			}
		}
	}

	var budget dictionary.Budget
	var cfg projectConfig
	var err error
	if a.configPath != "" {
		cfg, err = loadProject(a.configPath, &budget)
		if err != nil {
			return fail("error loading config: %v\n", err)
		}
		if a.abbreviationsSet {
			cfg.setAbbreviations(a.abbreviations)
		}
	}
	var overlays []map[string][]string
	for _, path := range a.dictionaryPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}

		overlay, err := loadDictionaryOverlay(path, &budget)
		if err != nil {
			if a.inspect != "" || a.redact || a.preview || a.fix {
				var pathErr *os.PathError
				if errors.As(err, &pathErr) {
					return fail("cannot read command-line dictionary %d\n", len(overlays)+1)
				}
				return fail("command-line dictionary %d: %v\n", len(overlays)+1, err)
			}
			return fail("error loading dictionary %s: %v\n", path, err)
		}

		overlays = append(overlays, overlay)
	}

	var checker *typolice.Checker
	cfg.project.FoldWidth, cfg.project.NFC = a.foldWidth, a.nfc
	cfg.project.CheckGlyphs = a.checkGlyphs
	cfg.project.Glossary, cfg.project.AsOf = a.glossary, a.asOf
	if a.configPath != "" || a.foldWidth || a.nfc || a.checkGlyphs || a.glossary != "" || a.asOf != "" {
		checker, err = cfg.project.NewChecker(a.prose, overlays...)
		if err != nil && a.configPath == "" {
			return fail("%v\n", err)
		}
		if err != nil {
			return fail("error loading config: %v\n", err)
		}
	} else {
		validate := typolice.ValidateOverlays
		newChecker := typolice.NewChecker
		if a.prose {
			validate = typolice.ValidateProseOverlays
			newChecker = typolice.NewProseChecker
		}
		if len(overlays) > 0 {
			if err := validate(overlays...); err != nil {
				return fail("%v\n", err)
			}
		}
		checker = newChecker(overlays...)
	}
	if a.format != "" {
		checker, err = checker.WithFormat(a.format)
		if err != nil {
			return fail("%v\n", err)
		}
	}
	if len(a.checks) > 0 {
		checker, err = checker.WithChecks(a.checks...)
		if err != nil {
			return fail("%v\n", err)
		}
	}
	if !a.abbreviations {
		checker = checker.WithoutAbbreviations()
	}

	mode := plain
	switch {
	case a.jsonl && a.redact:
		mode = redactedJSON
	case a.jsonl:
		mode = jsonLines
	case a.redact:
		mode = redacted
	case a.locations || a.summary:
		mode = located
	case a.explain:
		mode = explained
	}
	outputError := func(message string, err error) int {
		if a.redact {
			return fail("error writing output\n")
		}
		return fail("%s: %v\n", message, err)
	}

	if a.inspect != "" {
		if err := mode.inspectAlias(stdout, a.inspect, checker, cfg.project, overlays, a.prose, a.abbreviations); err != nil {
			return outputError("error inspecting alias", err)
		}
		return 0
	}

	numFiles := len(a.fileValues)
	a.fileValues = slices.DeleteFunc(a.fileValues, cfg.excludes)
	if a.fix {
		if len(a.fileValues) == 0 {
			return fail("cannot fix a file excluded by the project\n")
		}
		if err := fixFile(a.fileValues[0], a.expected, checker.Preview); err != nil {
			return fail("%v\n", err)
		}
		return 0
	}
	if a.preview {
		if len(a.fileValues) > 0 {
			if err := previewFile(stdout, a.fileValues[0], checker); err != nil {
				return fail("%v\n", err)
			}
		}
		return 0
	}
	skipStdin := cfg.excludes(a.stdinFilename)
	in := inputs{texts: a.textValues, args: a.remainingArgs, files: a.fileValues, stdinFilename: a.stdinFilename, limits: a.limits, baseline: known}
	if len(a.globs) > 0 {
		root, err := os.OpenRoot(".")
		if err != nil {
			return fail("cannot open working directory\n")
		}
		defer func() { _ = root.Close() }()
		selected, err := files.Select(root, a.globs, a.exclude, cfg.excludes)
		if err != nil {
			if a.redact {
				return fail("error selecting files\n")
			}
			return fail("error selecting files: %v\n", err)
		}
		in.files = selected.Paths()
		in.selection = selected
		if a.changed {
			in.changes, err = diff.Read(stdin, in.files)
			if err != nil {
				return fail("cannot read changed lines: %v\n", err)
			}
			before := len(in.files)
			in.files = slices.DeleteFunc(in.files, func(path string) bool { return len(in.changes[path]) == 0 })
			selected.Excluded += before - len(in.files)
		}
	}
	if (a.readStdin || a.stdinFilename != "") && !skipStdin {
		in.stdin = stdin
	}
	if a.summary {
		in.summary = &scanSummary{excluded: numFiles - len(a.fileValues), redact: a.redact, index: make(map[typolice.Diagnostic]int)}
		if in.selection != nil {
			in.summary.excluded += in.selection.Excluded
		}
		if skipStdin {
			in.summary.excluded++
		}
	}
	reports, err := in.check(checker, mode)
	if err != nil {
		if in.summary != nil {
			_ = in.summary.coverage(stderr, reports, 1)
		}
		return fail("%v\n", err)
	}
	if a.emitBaseline {
		if len(reports) == 0 && len(a.globs) > 0 {
			return fail("no text files matched --glob\n")
		}
		for _, report := range reports {
			for _, issue := range report.issues {
				if _, err := fmt.Fprintf(stderr, "Line %d: %s\n", issue.Line, issue.Message); err != nil {
					return outputError("error writing warnings", err)
				}
			}
		}
		if err := known.write(stdout); err != nil {
			return outputError("error writing baseline", err)
		}
		return 0
	}
	status := 0
	if a.failOn != "" {
		for _, r := range reports {
			if (a.failOn == typolice.HighConfidence && r.high) || (a.failOn == typolice.NeedsReview && r.total > 0) {
				status = 2
				break
			}
		}
	}
	if in.summary != nil {
		if err := in.summary.write(stdout, reports); err != nil {
			return outputError("error writing output", err)
		}
		return status
	}
	if len(reports) == 0 {
		if a.changed {
			return 0
		}
		if len(a.globs) > 0 {
			return fail("no text files matched --glob\n")
		}
		if skipStdin || numFiles > len(a.fileValues) {
			return 0
		}
		if a.jsonl {
			return fail("%s\n", usage)
		}
		_, _ = fmt.Fprintln(stdout, usage)
		return 1
	}

	multiple := len(reports) > 1 && !a.jsonl
	for idx, report := range reports {
		if multiple {
			if _, err := fmt.Fprintf(stdout, "== %s ==\n", report.label); err != nil {
				return outputError("error writing output", err)
			}
		}

		if err := report.write(stdout, stderr); err != nil {
			return outputError("error writing output", err)
		}

		if multiple && idx < len(reports)-1 {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return outputError("error writing output", err)
			}
		}
	}

	return status
}

func loadDictionaryOverlay(path string, budget *dictionary.Budget) (map[string][]string, error) {
	file, err := os.Open(path) // #nosec G304 -- The caller selects the dictionary with --dictionary or --dict.
	if err != nil {
		return nil, err
	}

	overlay, err := budget.Read(file)
	if err := errors.Join(err, file.Close()); err != nil {
		return nil, err
	}
	return overlay, nil
}

// Command typolice checks text, files, and standard input for spelling variants.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
	"github.com/tetzng/typolice/internal/diff"
	"github.com/tetzng/typolice/internal/files"
)

type multiValue []string

func (m *multiValue) String() string {
	return strings.Join(*m, ",")
}

func (m *multiValue) Set(value string) error {
	*m = append(*m, value)
	return nil
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = "Usage: typolice [--config PATH] [--prose [--check NAME] [--glossary developer [--as-of YYYY-MM-DD]] [--format html|go|json] [--fold-width] [--nfc] [--check-glyphs]] [--diff | --fix [--expect-sha256 HEX]] [--explain] [--locations] [--summary] [--redact] [--jsonl] [--fail-on high|review] [--max-results N] [--stop-after N] [--inspect ALIAS] [--abbreviations=false] [--text VALUE] [--file PATH] [--glob PATTERN] [--changed-lines] [--emit-baseline | --baseline PATH] [--exclude PATTERN] [--stdin] [--stdin-filename PATH] [--dictionary PATH] [--] [TEXT ...]\n       typolice --import-glossary PATH"

func positiveLimit(dst *int) func(string) error {
	return func(value string) error {
		n, err := strconv.Atoi(value)
		if err != nil || n <= 0 {
			return errors.New("expected a positive integer")
		}
		*dst = n
		return nil
	}
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flagSet := flag.NewFlagSet("typolice", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard) // Parse errors can include private argument values.

	var textValues multiValue
	var fileValues, globs, exclude multiValue
	var dictionaryPaths multiValue
	var limits resultLimits
	flagSet.Func("max-results", "Show the first `N` suggestions across inputs and count all matches", positiveLimit(&limits.maxResults))
	flagSet.Func("stop-after", "Stop after `N` suggestions across inputs and mark the count incomplete", positiveLimit(&limits.stopAfter))
	var failOn typolice.Confidence
	flagSet.Func("fail-on", "Exit 2 for high-confidence suggestions (high) or any suggestion (review)", func(value string) error {
		level := typolice.Confidence(value)
		if level != typolice.HighConfidence && level != typolice.NeedsReview {
			return errors.New("expected high or review")
		}
		failOn = level
		return nil
	})
	summary := flagSet.Bool("summary", false, "Group repeated suggestions and show input counts")
	jsonl := flagSet.Bool("jsonl", false, "Write one JSON object per suggestion")
	var importPath string
	flagSet.Func("import-glossary", "Convert a glossary CSV at this `path` to a candidate dictionary on stdout", func(value string) error {
		if importPath != "" || strings.TrimSpace(value) == "" {
			return errors.New("expected one glossary path")
		}
		importPath = value
		return nil
	})
	var inspect string
	flagSet.Func("inspect", "Show the winning dictionary and rule for one whole `alias`", func(value string) error {
		if inspect != "" || strings.TrimSpace(value) == "" {
			return errors.New("expected one alias")
		}
		inspect = value
		return nil
	})
	var configPath string
	flagSet.Func("config", "Apply one project JSON file at this `path`", func(value string) error {
		if configPath != "" || strings.TrimSpace(value) == "" {
			return errors.New("expected one config path")
		}
		configPath = value
		return nil
	})
	prose := flagSet.Bool("prose", false, "Match built-in names at word boundaries with flexible case and spacing")
	var checks []typolice.RuleID
	flagSet.Func("check", "Enable a prose check by name (acronym, consistency, katakana, near-spelling, repeated-word, protocol, release-version, unit-case, unit-space, unit-compact, ja-space, ja-compact, ja-punctuation, ja-punctuation-style, brackets, ja-usage, ja-particle, counter-space, or counter-compact, repeatable)", func(value string) error {
		checks = append(checks, typolice.RuleID(value))
		return nil
	})
	var glossary, asOf string
	flagSet.Func("glossary", "Add the developer glossary in --prose", func(value string) error {
		if glossary != "" || value == "" {
			return errors.New("expected one glossary")
		}
		glossary = value
		return nil
	})
	flagSet.Func("as-of", "Select glossary names for a document date (YYYY-MM-DD)", func(value string) error {
		if asOf != "" || value == "" {
			return errors.New("expected one date")
		}
		asOf = value
		return nil
	})
	var format string
	flagSet.Func("format", "Check structured input in --prose (html, go, or json)", func(value string) error {
		if format != "" || value == "" {
			return errors.New("expected one input format")
		}
		format = value
		return nil
	})
	foldWidth := flagSet.Bool("fold-width", false, "Compare fullwidth ASCII letters and digits in --prose")
	checkGlyphs := flagSet.Bool("check-glyphs", false, "Review invisible and lookalike characters in built-in names with --prose")
	nfc := flagSet.Bool("nfc", false, "Compare canonical Unicode spellings in --prose")
	preview := flagSet.Bool("diff", false, "Preview safe prose corrections for one --file without writing it")
	fix := flagSet.Bool("fix", false, "Apply safe prose corrections to one --file")
	var expected []byte
	flagSet.Func("expect-sha256", "Require this input digest in `hex` with --fix", func(value string) error {
		if expected != nil || len(value) != 2*sha256.Size {
			return errors.New("expected one SHA-256 digest")
		}
		var err error
		expected, err = hex.DecodeString(value)
		return err
	})
	explain := flagSet.Bool("explain", false, "Explain each suggestion and show its confidence")
	locations := flagSet.Bool("locations", false, "Show the source, one-based line and Unicode column, and visible spaces")
	redact := flagSet.Bool("redact", false, "Hide input text, replacements, and paths in output and errors")
	abbreviations := flagSet.Bool("abbreviations", true, "Suggest expansions for built-in abbreviations such as GCP")
	readStdin := flagSet.Bool("stdin", false, "Read input from standard input")

	var stdinFilename string
	flagSet.Func("stdin-filename", "Read standard input with this virtual `path`", func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New("empty stdin filename")
		}
		stdinFilename = value
		return nil
	})

	flagSet.Var(&textValues, "text", "Inline text to inspect (repeatable)")
	emitBaseline := flagSet.Bool("emit-baseline", false, "Write a baseline of file suggestions to stdout")
	var baselinePath string
	flagSet.Func("baseline", "Skip known file suggestions in this `path`", func(value string) error {
		if strings.TrimSpace(value) == "" || baselinePath != "" {
			return errors.New("expected one baseline path")
		}
		baselinePath = value
		return nil
	})
	changed := flagSet.Bool("changed-lines", false, "Read a Git patch from stdin and report only added lines in --glob files")
	flagSet.Var(&globs, "glob", "Select files by a working-directory glob such as docs/**/*.md (repeatable)")
	flagSet.Var(&exclude, "exclude", "Skip matching files and directories with --glob (repeatable)")
	flagSet.Var(&fileValues, "file", "File path to inspect (repeatable)")
	flagSet.Var(&dictionaryPaths, "dictionary", "Path to JSON file with typo overrides (repeatable)")
	flagSet.Var(&dictionaryPaths, "dict", "Alias for --dictionary")

	fail := func(format string, args ...any) int {
		_, _ = fmt.Fprintf(stderr, format, args...)
		return 1
	}

	if err := flagSet.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(stderr, usage)
			flagSet.SetOutput(stderr)
			flagSet.PrintDefaults()
			return 1
		}
		return fail("invalid flag or value. See typolice --help.\n")
	}
	remainingArgs, err := positionalText(flagSet, args)
	if err != nil {
		return fail("%v\n", err)
	}

	if expected != nil && !*fix {
		return fail("use --expect-sha256 with --fix\n")
	}
	if *preview && *fix {
		return fail("choose either --diff or --fix\n")
	}
	if *preview || *fix {
		if !*prose || format != "" || len(fileValues) != 1 || *readStdin || stdinFilename != "" || len(textValues)+len(remainingArgs)+len(globs) > 0 {
			return fail("use --diff or --fix with --prose and one --file only, without --format\n")
		}
		if *redact || *summary || *jsonl || *explain || *locations || *emitBaseline || baselinePath != "" || inspect != "" || failOn != "" || limits.maxResults != 0 || limits.stopAfter != 0 {
			return fail("use --diff or --fix without report formats, redaction, baselines, --inspect, --fail-on or result limits\n")
		}
	}
	if importPath != "" {
		if flagSet.NFlag() != 1 || len(remainingArgs) != 0 {
			return fail("use --import-glossary alone\n")
		}
		if err := importGlossary(importPath, stdout, stderr); err != nil {
			return fail("glossary: %v\n", err)
		}
		return 0
	}

	if len(checks) > 0 && inspect != "" {
		return fail("use --check without --inspect\n")
	}
	if format != "" && (!*prose || inspect != "") {
		return fail("use --format with --prose and without --inspect\n")
	}
	if (*foldWidth || *nfc || *checkGlyphs) && !*prose {
		return fail("use --fold-width, --nfc and --check-glyphs only with --prose\n")
	}
	if *summary && (*jsonl || inspect != "") {
		return fail("use --summary without --jsonl or --inspect\n")
	}
	if *changed && len(globs) == 0 {
		return fail("use --changed-lines with --glob\n")
	}
	if len(exclude) > 0 && len(globs) == 0 {
		return fail("use --exclude with --glob\n")
	}
	if len(globs) > 0 && (inspect != "" || *readStdin || stdinFilename != "" || len(textValues)+len(fileValues)+len(remainingArgs) != 0) {
		return fail("use --glob without --inspect, text, --file, or stdin\n")
	}
	if inspect != "" && (*jsonl || failOn != "") {
		return fail("use --inspect without --jsonl or --fail-on\n")
	}
	if inspect != "" && (limits.maxResults != 0 || limits.stopAfter != 0) {
		return fail("use --inspect without result limits\n")
	}
	if inspect != "" && (*readStdin || stdinFilename != "" || len(textValues)+len(fileValues)+len(remainingArgs) != 0) {
		return fail("use --inspect without text, files, or stdin\n")
	}

	var known *baseline
	if *emitBaseline || baselinePath != "" {
		if len(fileValues)+len(globs) == 0 || *changed || *readStdin || stdinFilename != "" || inspect != "" || len(remainingArgs)+len(textValues) > 0 {
			return fail("baselines require --file or --glob without other inputs, --changed-lines or --inspect\n")
		}
		if *emitBaseline && (baselinePath != "" || *summary || *jsonl || *explain || *locations || failOn != "" || limits.maxResults != 0 || limits.stopAfter != 0) {
			return fail("use --emit-baseline without --baseline, report formats, --fail-on or result limits\n")
		}
		fileValues = baselinePaths(fileValues)
		known = &baseline{emit: *emitBaseline, counts: make(map[string]int)}
		if baselinePath != "" {
			if err := known.load(baselinePath); err != nil {
				return fail("%v\n", err)
			}
		}
	}

	var budget dictionary.Budget
	var cfg projectConfig
	if configPath != "" {
		cfg, err = loadProject(configPath, &budget)
		if err != nil {
			return fail("error loading config: %v\n", err)
		}
		flagSet.Visit(func(f *flag.Flag) {
			if f.Name == "abbreviations" {
				cfg.setAbbreviations(*abbreviations)
			}
		})
	}
	var overlays []map[string][]string
	for _, path := range dictionaryPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}

		overlay, err := loadDictionaryOverlay(path, &budget)
		if err != nil {
			if inspect != "" || *redact || *preview || *fix {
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
	cfg.project.FoldWidth, cfg.project.NFC = *foldWidth, *nfc
	cfg.project.CheckGlyphs = *checkGlyphs
	cfg.project.Glossary, cfg.project.AsOf = glossary, asOf
	if configPath != "" || *foldWidth || *nfc || *checkGlyphs || glossary != "" || asOf != "" {
		checker, err = cfg.project.NewChecker(*prose, overlays...)
		if err != nil && configPath == "" {
			return fail("%v\n", err)
		}
		if err != nil {
			return fail("error loading config: %v\n", err)
		}
	} else {
		validate := typolice.ValidateOverlays
		newChecker := typolice.NewChecker
		if *prose {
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
	if format != "" {
		checker, err = checker.WithFormat(format)
		if err != nil {
			return fail("%v\n", err)
		}
	}
	if len(checks) > 0 {
		checker, err = checker.WithChecks(checks...)
		if err != nil {
			return fail("%v\n", err)
		}
	}
	if !*abbreviations {
		checker = checker.WithoutAbbreviations()
	}

	mode := plain
	switch {
	case *jsonl && *redact:
		mode = redactedJSON
	case *jsonl:
		mode = jsonLines
	case *redact:
		mode = redacted
	case *locations || *summary:
		mode = located
	case *explain:
		mode = explained
	}
	outputError := func(message string, err error) int {
		if *redact {
			return fail("error writing output\n")
		}
		return fail("%s: %v\n", message, err)
	}

	if inspect != "" {
		if err := mode.inspectAlias(stdout, inspect, checker, cfg.project, overlays, *prose, *abbreviations); err != nil {
			return outputError("error inspecting alias", err)
		}
		return 0
	}

	numFiles := len(fileValues)
	fileValues = slices.DeleteFunc(fileValues, cfg.excludes)
	if *fix {
		if len(fileValues) == 0 {
			return fail("cannot fix a file excluded by the project\n")
		}
		if err := fixFile(fileValues[0], expected, checker.Preview); err != nil {
			return fail("%v\n", err)
		}
		return 0
	}
	if *preview {
		if len(fileValues) > 0 {
			if err := previewFile(stdout, fileValues[0], checker); err != nil {
				return fail("%v\n", err)
			}
		}
		return 0
	}
	skipStdin := cfg.excludes(stdinFilename)
	in := inputs{texts: textValues, args: remainingArgs, files: fileValues, stdinFilename: stdinFilename, limits: limits, baseline: known}
	if len(globs) > 0 {
		root, err := os.OpenRoot(".")
		if err != nil {
			return fail("cannot open working directory\n")
		}
		defer func() { _ = root.Close() }()
		selected, err := files.Select(root, globs, exclude, cfg.excludes)
		if err != nil {
			if *redact {
				return fail("error selecting files\n")
			}
			return fail("error selecting files: %v\n", err)
		}
		in.files = selected.Paths()
		in.selection = selected
		if *changed {
			in.changes, err = diff.Read(stdin, in.files)
			if err != nil {
				return fail("cannot read changed lines: %v\n", err)
			}
			before := len(in.files)
			in.files = slices.DeleteFunc(in.files, func(path string) bool { return len(in.changes[path]) == 0 })
			selected.Excluded += before - len(in.files)
		}
	}
	if (*readStdin || stdinFilename != "") && !skipStdin {
		in.stdin = stdin
	}
	if *summary {
		in.summary = &scanSummary{excluded: numFiles - len(fileValues), redact: *redact, index: make(map[typolice.Diagnostic]int)}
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
	if *emitBaseline {
		if len(reports) == 0 && len(globs) > 0 {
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
	if failOn != "" {
		for _, r := range reports {
			if (failOn == typolice.HighConfidence && r.high) || (failOn == typolice.NeedsReview && r.total > 0) {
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
		if *changed {
			return 0
		}
		if len(globs) > 0 {
			return fail("no text files matched --glob\n")
		}
		if skipStdin || numFiles > len(fileValues) {
			return 0
		}
		if *jsonl {
			return fail("%s\n", usage)
		}
		_, _ = fmt.Fprintln(stdout, usage)
		return 1
	}

	multiple := len(reports) > 1 && !*jsonl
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

func positionalText(fs *flag.FlagSet, args []string) ([]string, error) {
	text := fs.Args()
	// FlagSet consumes a leading separator. Skip flag values because "--"
	// can itself be the value of --text or another string flag.
	for i := 0; i < len(args)-len(text); i++ {
		if args[i] == "--" {
			return text, nil
		}
		name, _, inline := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		b, ok := fs.Lookup(name).Value.(interface{ IsBoolFlag() bool })
		if !inline && (!ok || !b.IsBoolFlag()) {
			i++
		}
	}
	for i, arg := range text {
		if arg == "--" {
			return append(text[:i:i], text[i+1:]...), nil
		}
		if !strings.HasPrefix(arg, "-") {
			continue
		}
		name, _, _ := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		if strings.HasPrefix(arg, "--") || fs.Lookup(name) != nil || name == "help" || name == "h" {
			return nil, errors.New("put flags before positional text or use -- for literal text")
		}
	}
	return text, nil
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

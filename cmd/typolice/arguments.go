package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/tetzng/typolice"
)

const usage = "Usage: typolice [--config PATH] [--prose [--check NAME] [--glossary developer [--as-of YYYY-MM-DD]] [--format html|go|go-strings|line-comments|json] [--fold-width] [--nfc] [--check-glyphs]] [--diff | --fix [--expect-sha256 HEX]] [--explain] [--locations] [--summary] [--redact] [--jsonl [--stream [--max-pending-bytes N]]] [--fail-on high|review] [--max-results N] [--stop-after N] [--inspect ALIAS | --inspect-overlaps TEXT] [--abbreviations=false] [--text VALUE] [--file PATH] [--glob PATTERN] [--changed-lines] [--emit-baseline | --baseline PATH] [--exclude PATTERN] [--stdin] [--stdin-filename PATH] [--dictionary PATH] [--] [TEXT ...]\n       typolice --import-glossary PATH"

var checkUsage = func() string {
	ids := typolice.ProseChecks()
	names := make([]string, len(ids))
	for i, id := range ids {
		names[i] = string(id)
	}
	return "Enable a prose check by name (" + strings.Join(names, ", ") + ", repeatable)"
}()

type arguments struct {
	textValues, fileValues, globs, exclude multiValue
	remainingArgs                          []string
	readStdin                              bool
	stream                                 bool
	maxPendingBytes                        int
	autoProse                              bool
	stdinFilename                          string
	changed                                bool

	configPath                         string
	dictionaryPaths                    multiValue
	prose, foldWidth, checkGlyphs, nfc bool
	abbreviations, abbreviationsSet    bool
	checks                             []typolice.RuleID
	glossary, asOf, format             string

	importPath, inspect string
	inspectOverlaps     string
	flagCount           int
	showVersion         bool
	preview, fix        bool
	expected            []byte
	emitBaseline        bool
	baselinePath        string

	summary, jsonl, explain, locations, redact bool
	limits                                     resultLimits
	failOn                                     typolice.Confidence
}

func parseArguments(args []string, stderr io.Writer) *arguments {
	var a arguments
	fs := flag.NewFlagSet("typolice", flag.ContinueOnError)
	fs.SetOutput(io.Discard) // Parse errors can include private argument values.
	a.registerFlags(fs)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			_, _ = fmt.Fprintln(stderr, usage)
			fs.SetOutput(stderr)
			fs.PrintDefaults()
		} else {
			_, _ = fmt.Fprintln(stderr, "invalid flag or value. See typolice --help.")
		}
		return nil
	}
	text, err := positionalText(fs, args)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return nil
	}
	a.remainingArgs = text
	if a.autoProse {
		ext := filepath.Ext(a.stdinFilename)
		a.prose = strings.EqualFold(ext, ".md") || strings.EqualFold(ext, ".markdown")
	}
	a.flagCount = fs.NFlag()
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "abbreviations" {
			a.abbreviationsSet = true
		}
	})
	return &a
}

func (a *arguments) registerFlags(fs *flag.FlagSet) {
	fs.BoolVar(&a.showVersion, "version", false, "Print the installed version and exit")
	fs.Func("max-results", "Show the first `N` suggestions across inputs and count all matches", positiveLimit(&a.limits.maxResults))
	fs.Func("stop-after", "Stop after `N` suggestions across inputs and mark the count incomplete", positiveLimit(&a.limits.stopAfter))
	fs.Func("fail-on", "Exit 2 for high-confidence suggestions (high) or any suggestion (review)", func(value string) error {
		level := typolice.Confidence(value)
		if level != typolice.HighConfidence && level != typolice.NeedsReview {
			return errors.New("expected high or review")
		}
		a.failOn = level
		return nil
	})
	fs.BoolVar(&a.summary, "summary", false, "Group repeated suggestions and show input counts")
	fs.BoolVar(&a.jsonl, "jsonl", false, "Write one JSON object per suggestion")
	fs.Func("import-glossary", "Convert a glossary CSV at this `path` to a candidate dictionary on stdout", singleNonBlank(&a.importPath))
	fs.Func("inspect-overlaps", "Show partial dictionary overlaps in prose `text`", singleNonBlank(&a.inspectOverlaps))
	fs.Func("inspect", "Show the winning dictionary and rule for one whole `alias`", singleNonBlank(&a.inspect))
	fs.Func("config", "Apply one project JSON file at this `path`", singleNonBlank(&a.configPath))
	fs.BoolFunc("prose", "Match built-in names at word boundaries with flexible case and spacing. Use --prose=auto for a Markdown --stdin-filename", func(value string) error {
		a.autoProse = value == "auto"
		if a.autoProse {
			return nil
		}
		var err error
		a.prose, err = strconv.ParseBool(value)
		return err
	})
	fs.Func("check", checkUsage, func(value string) error {
		a.checks = append(a.checks, typolice.RuleID(value))
		return nil
	})
	fs.Func("glossary", "Add the developer glossary in --prose", singleValue(&a.glossary))
	fs.Func("as-of", "Select glossary names for a document date (YYYY-MM-DD)", singleValue(&a.asOf))
	fs.Func("format", "Check structured input in --prose (html, go, go-strings, line-comments, or json)", singleValue(&a.format))
	fs.BoolVar(&a.foldWidth, "fold-width", false, "Compare fullwidth ASCII letters and digits in --prose")
	fs.BoolVar(&a.checkGlyphs, "check-glyphs", false, "Review invisible and lookalike characters in built-in names with --prose")
	fs.BoolVar(&a.nfc, "nfc", false, "Compare canonical Unicode spellings in --prose")
	fs.BoolVar(&a.preview, "diff", false, "Preview safe prose corrections for one --file without writing it")
	fs.BoolVar(&a.fix, "fix", false, "Apply safe prose corrections to one --file")
	fs.Func("expect-sha256", "Require this input digest in `hex` with --fix", func(value string) error {
		if a.expected != nil || len(value) != 2*sha256.Size {
			return errors.New("expected one SHA-256 digest")
		}
		var err error
		a.expected, err = hex.DecodeString(value)
		return err
	})
	fs.BoolVar(&a.explain, "explain", false, "Explain each suggestion and show its confidence")
	fs.BoolVar(&a.locations, "locations", false, "Show the source, one-based line and Unicode column, and visible spaces")
	fs.BoolVar(&a.redact, "redact", false, "Hide input text, replacements, and paths in output and errors")
	fs.BoolVar(&a.abbreviations, "abbreviations", true, "Suggest expansions for built-in abbreviations such as GCP")
	fs.BoolVar(&a.readStdin, "stdin", false, "Read input from standard input")
	fs.Func("max-pending-bytes", "Limit unfinished prose blocks to `N` bytes with --stream", positiveLimit(&a.maxPendingBytes))
	fs.BoolVar(&a.stream, "stream", false, "Emit JSON Lines from standard input as results become available")

	fs.Func("stdin-filename", "Read standard input with this virtual `path`", func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New("empty stdin filename")
		}
		a.stdinFilename = value
		return nil
	})

	fs.Var(&a.textValues, "text", "Inline text to inspect (repeatable)")
	fs.BoolVar(&a.emitBaseline, "emit-baseline", false, "Write a baseline of file suggestions to stdout")
	fs.Func("baseline", "Skip known file suggestions in this `path`", singleNonBlank(&a.baselinePath))
	fs.BoolVar(&a.changed, "changed-lines", false, "Read a Git patch from stdin and report only added lines in --glob files")
	fs.Var(&a.globs, "glob", "Select files by a working-directory glob such as docs/**/*.md (repeatable)")
	fs.Var(&a.exclude, "exclude", "Skip matching files and directories with --glob (repeatable)")
	fs.Var(&a.fileValues, "file", "File path to inspect (repeatable)")
	fs.Var(&a.dictionaryPaths, "dictionary", "Path to JSON file with typo overrides (repeatable)")
	fs.Var(&a.dictionaryPaths, "dict", "Alias for --dictionary")
}

func singleValue(dst *string) func(string) error {
	return func(value string) error {
		if *dst != "" || value == "" {
			return errors.New("expected one value")
		}
		*dst = value
		return nil
	}
}

func singleNonBlank(dst *string) func(string) error {
	set := singleValue(dst)
	return func(value string) error {
		if strings.TrimSpace(value) == "" {
			return errors.New("empty value")
		}
		return set(value)
	}
}

type multiValue []string

func (m *multiValue) String() string {
	return strings.Join(*m, ",")
}

func (m *multiValue) Set(value string) error {
	*m = append(*m, value)
	return nil
}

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

// Command typolice checks text, files, and standard input for spelling variants.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tetzng/typolice"
	"github.com/tetzng/typolice/internal/dictionary"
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

const usage = "Usage: typolice [--prose] [--explain] [--abbreviations=false] [--text VALUE] [--file PATH] [--stdin] [--stdin-filename PATH] [--dictionary PATH] [--] [TEXT ...]"

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flagSet := flag.NewFlagSet("typolice", flag.ContinueOnError)
	flagSet.SetOutput(io.Discard) // Parse errors can include private argument values.

	var textValues multiValue
	var fileValues multiValue
	var dictionaryPaths multiValue
	prose := flagSet.Bool("prose", false, "Match built-in names at word boundaries with flexible case and spacing")
	explain := flagSet.Bool("explain", false, "Explain each suggestion and show its confidence")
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

	var budget dictionary.Budget
	var overlays []map[string][]string
	for _, path := range dictionaryPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}

		overlay, err := loadDictionaryOverlay(path, &budget)
		if err != nil {
			return fail("error loading dictionary %s: %v\n", path, err)
		}

		overlays = append(overlays, overlay)
	}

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

	checker := newChecker(overlays...)
	if !*abbreviations {
		checker = checker.WithoutAbbreviations()
	}

	in := inputs{texts: textValues, args: remainingArgs, files: fileValues, stdinFilename: stdinFilename}
	if *readStdin || stdinFilename != "" {
		in.stdin = stdin
	}
	reports, err := in.check(checker, *explain)
	if err != nil {
		return fail("%v\n", err)
	}
	if len(reports) == 0 {
		_, _ = fmt.Fprintln(stdout, usage)
		return 1
	}

	multiple := len(reports) > 1

	for idx, report := range reports {
		if multiple {
			if _, err := fmt.Fprintf(stdout, "== %s ==\n", report.label); err != nil {
				return fail("error writing output: %v\n", err)
			}
		}

		if err := report.write(stdout); err != nil {
			return fail("error writing output: %v\n", err)
		}

		if multiple && idx < len(reports)-1 {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return fail("error writing output: %v\n", err)
			}
		}
	}

	return 0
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

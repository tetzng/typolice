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

type input struct {
	label string
	text  string
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flagSet := flag.NewFlagSet("typolice", flag.ContinueOnError)
	flagSet.SetOutput(stderr)

	var textValues multiValue
	var fileValues multiValue
	var dictionaryPaths multiValue
	prose := flagSet.Bool("prose", false, "Match built-in names at word boundaries with flexible case and spacing")
	readStdin := flagSet.Bool("stdin", false, "Read input from standard input")

	flagSet.Var(&textValues, "text", "Inline text to inspect (repeatable)")
	flagSet.Var(&fileValues, "file", "File path to inspect (repeatable)")
	flagSet.Var(&dictionaryPaths, "dictionary", "Path to JSON file with typo overrides (repeatable)")
	flagSet.Var(&dictionaryPaths, "dict", "Alias for --dictionary")

	if err := flagSet.Parse(args); err != nil {
		return 1
	}

	fail := func(format string, args ...any) int {
		_, _ = fmt.Fprintf(stderr, format, args...)
		return 1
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

	var inputs []input

	for i, t := range textValues {
		if strings.TrimSpace(t) == "" {
			continue
		}
		inputs = append(inputs, input{
			label: fmt.Sprintf("text[%d]", i+1),
			text:  t,
		})
	}

	remainingArgs := flagSet.Args()
	for i, arg := range remainingArgs {
		if strings.TrimSpace(arg) == "" {
			continue
		}
		inputs = append(inputs, input{
			label: fmt.Sprintf("arg[%d]", i+1),
			text:  arg,
		})
	}

	for i, path := range fileValues {
		content, err := os.ReadFile(path) // #nosec G304 -- The caller selects the input file with --file.
		if err != nil {
			return fail("error reading file %s: %v\n", path, err)
		}

		inputs = append(inputs, input{
			label: fmt.Sprintf("file[%d]: %s", i+1, path),
			text:  string(content),
		})
	}

	if *readStdin {
		data, err := io.ReadAll(stdin)
		if err != nil {
			return fail("error reading stdin: %v\n", err)
		}

		text := string(data)
		if strings.TrimSpace(text) != "" || len(inputs) == 0 {
			inputs = append(inputs, input{
				label: "stdin",
				text:  text,
			})
		}
	}

	if len(inputs) == 0 {
		_, _ = fmt.Fprintln(stdout, "Usage: typolice [--prose] [TEXT] [--text VALUE] [--file PATH] [--stdin] [--dictionary PATH]")
		return 1
	}

	checker := newChecker(overlays...)
	multiple := len(inputs) > 1

	for idx, in := range inputs {
		if multiple {
			if _, err := fmt.Fprintf(stdout, "== %s ==\n", in.label); err != nil {
				return fail("error writing output: %v\n", err)
			}
		}

		results := checker.Check(in.text)

		for _, result := range results {
			if _, err := fmt.Fprintf(stdout, "Typo: %s, Preferred: %s\n", result.Typo, result.Preferred); err != nil {
				return fail("error writing output: %v\n", err)
			}
		}

		if len(results) == 0 {
			if _, err := fmt.Fprintln(stdout, "No typos found."); err != nil {
				return fail("error writing output: %v\n", err)
			}
		} else if _, err := fmt.Fprintf(stdout, "Total typos found:  %d\n", len(results)); err != nil {
			return fail("error writing output: %v\n", err)
		}

		if multiple && idx < len(inputs)-1 {
			if _, err := fmt.Fprintln(stdout); err != nil {
				return fail("error writing output: %v\n", err)
			}
		}
	}

	return 0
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

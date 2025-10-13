package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/tetzng/typolice"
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
	readStdin := flagSet.Bool("stdin", false, "Read input from standard input")

	flagSet.Var(&textValues, "text", "Inline text to inspect (repeatable)")
	flagSet.Var(&fileValues, "file", "File path to inspect (repeatable)")
	flagSet.Var(&dictionaryPaths, "dictionary", "Path to JSON file with typo overrides (repeatable)")
	flagSet.Var(&dictionaryPaths, "dict", "Alias for --dictionary")

	if err := flagSet.Parse(args); err != nil {
		return 1
	}

	var overlays []map[string][]string
	for _, path := range dictionaryPaths {
		path = strings.TrimSpace(path)
		if path == "" {
			continue
		}

		overlay, err := loadDictionaryOverlay(path)
		if err != nil {
			fmt.Fprintf(stderr, "error loading dictionary %s: %v\n", path, err)
			return 1
		}

		overlays = append(overlays, overlay)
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
		content, err := os.ReadFile(path)
		if err != nil {
			fmt.Fprintf(stderr, "error reading file %s: %v\n", path, err)
			return 1
		}

		inputs = append(inputs, input{
			label: fmt.Sprintf("file[%d]: %s", i+1, path),
			text:  string(content),
		})
	}

	if *readStdin {
		data, err := io.ReadAll(stdin)
		if err != nil {
			fmt.Fprintf(stderr, "error reading stdin: %v\n", err)
			return 1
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
		fmt.Fprintln(stdout, "Usage: typolice [TEXT] [--text VALUE] [--file PATH] [--stdin] [--dictionary PATH]")
		return 1
	}

	multiple := len(inputs) > 1

	for idx, in := range inputs {
		if multiple {
			fmt.Fprintf(stdout, "== %s ==\n", in.label)
		}

		results := typolice.RunWithOverlays(in.text, overlays...)

		for _, result := range results {
			fmt.Fprintf(stdout, "Typo: %s, Preferred: %s\n", result.Typo, result.Preferred)
		}

		if len(results) == 0 {
			fmt.Fprintln(stdout, "No typos found.")
		} else {
			fmt.Fprintf(stdout, "Total typos found:  %d\n", len(results))
		}

		if multiple && idx < len(inputs)-1 {
			fmt.Fprintln(stdout)
		}
	}

	return 0
}

func loadDictionaryOverlay(path string) (map[string][]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var overlay map[string][]string
	if err := json.Unmarshal(data, &overlay); err != nil {
		return nil, err
	}

	return overlay, nil
}

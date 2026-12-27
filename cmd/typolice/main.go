// Command typolice checks text, files, and standard input for spelling variants.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/tetzng/typolice"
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

	if err := a.validate(); err != nil {
		return fail("%v\n", err)
	}
	if a.showVersion {
		if _, err := fmt.Fprintln(stdout, "typolice", installedVersion()); err != nil {
			return fail("error writing output\n")
		}
		return 0
	}
	if a.importPath != "" {
		if err := importGlossary(a.importPath, stdout, stderr); err != nil {
			return fail("glossary: %v\n", err)
		}
		return 0
	}

	paths := a.fileValues
	var known *baseline
	if a.emitBaseline || a.baselinePath != "" {
		paths = baselinePaths(paths)
		known = &baseline{emit: a.emitBaseline, counts: make(map[string]int)}
		if a.baselinePath != "" {
			if err := known.load(a.baselinePath); err != nil {
				return fail("%v\n", err)
			}
		}
	}

	loaded, err := a.loadChecker()
	if err != nil {
		return fail("%v\n", err)
	}
	mode := a.outputMode()
	outputError := func(message string, err error) int {
		if a.redact {
			return fail("error writing output\n")
		}
		return fail("%s: %v\n", message, err)
	}

	if a.inspectOverlaps != "" {
		if err := mode.printOverlaps(stdout, loaded.checker.InspectOverlaps(a.inspectOverlaps)); err != nil {
			return outputError("error inspecting overlaps", err)
		}
		return 0
	}
	if a.inspect != "" {
		if err := mode.inspectAlias(stdout, a.inspect, loaded, a.prose); err != nil {
			return outputError("error inspecting alias", err)
		}
		return 0
	}

	numFiles := len(paths)
	paths = slices.DeleteFunc(paths, loaded.config.excludes)
	if a.fix {
		if len(paths) == 0 {
			return fail("cannot fix a file excluded by the project\n")
		}
		if err := fixFile(paths[0], a.expected, loaded.checker.Preview); err != nil {
			return fail("%v\n", err)
		}
		return 0
	}
	if a.preview {
		if len(paths) > 0 {
			if err := previewFile(stdout, paths[0], loaded.checker); err != nil {
				return fail("%v\n", err)
			}
		}
		return 0
	}
	skipStdin := loaded.config.excludes(a.stdinFilename)
	in := inputs{texts: a.textValues, args: a.remainingArgs, files: paths, stdinFilename: a.stdinFilename, limits: a.limits, baseline: known}
	if len(a.globs) > 0 {
		root, err := os.OpenRoot(".")
		if err != nil {
			return fail("cannot open working directory\n")
		}
		defer func() { _ = root.Close() }()
		selected, err := files.Select(root, a.globs, a.exclude, loaded.config.excludes)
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
		if a.stream {
			in.stream = stdout
			in.maxPendingBytes = a.maxPendingBytes
		}
	}
	if a.summary {
		in.summary = &scanSummary{excluded: numFiles - len(paths), redact: a.redact, index: make(map[typolice.Diagnostic]int)}
		if in.selection != nil {
			in.summary.excluded += in.selection.Excluded
		}
		if skipStdin {
			in.summary.excluded++
		}
	}
	reports, err := in.check(loaded.checker, mode)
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
		if skipStdin || numFiles > len(paths) {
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

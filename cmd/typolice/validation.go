package main

import "errors"

func (a *arguments) validate() error {
	if a.showVersion && (a.flagCount != 1 || len(a.remainingArgs) != 0) {
		return errors.New("use --version alone")
	}
	hasText := len(a.textValues)+len(a.remainingArgs) > 0
	hasStdin := a.readStdin || a.stdinFilename != ""
	hasLimits := a.limits.maxResults != 0 || a.limits.stopAfter != 0
	hasReport := a.summary || a.jsonl || a.explain || a.locations || a.failOn != "" || hasLimits

	if a.maxPendingBytes > 0 && (!a.stream || !a.prose) {
		return errors.New("use --max-pending-bytes with --stream and --prose")
	}
	if a.stream {
		if !a.jsonl || !hasStdin || hasText || len(a.fileValues)+len(a.globs) > 0 {
			return errors.New("use --stream with --jsonl and standard input only")
		}
		if a.format != "" || len(a.checks) > 0 {
			return errors.New("use --stream without --format or --check")
		}
	}

	if a.inspectOverlaps != "" {
		if !a.prose || a.inspect != "" || a.format != "" || len(a.checks) > 0 {
			return errors.New("use --inspect-overlaps with --prose and without --inspect, --format or --check")
		}
		if hasText || hasStdin || len(a.fileValues)+len(a.globs) > 0 || a.preview || a.fix || a.emitBaseline || a.baselinePath != "" || hasReport {
			return errors.New("use --inspect-overlaps without other inputs, edits, baselines or report options except --redact")
		}
	}

	if a.autoProse && (a.stdinFilename == "" || hasText || len(a.fileValues)+len(a.globs) > 0 || a.format != "") {
		return errors.New("use --prose=auto with --stdin-filename as the only input and without --format")
	}

	if a.expected != nil && !a.fix {
		return errors.New("use --expect-sha256 with --fix")
	}
	if a.preview && a.fix {
		return errors.New("choose either --diff or --fix")
	}
	if a.preview || a.fix {
		if !a.prose || a.format != "" || len(a.fileValues) != 1 || hasStdin || hasText || len(a.globs) > 0 {
			return errors.New("use --diff or --fix with --prose and one --file only, without --format")
		}
		if a.redact || hasReport || a.emitBaseline || a.baselinePath != "" || a.inspect != "" {
			return errors.New("use --diff or --fix without report formats, redaction, baselines, --inspect, --fail-on or result limits")
		}
	}
	if a.importPath != "" && (a.flagCount != 1 || len(a.remainingArgs) != 0) {
		return errors.New("use --import-glossary alone")
	}

	if len(a.checks) > 0 && a.inspect != "" {
		return errors.New("use --check without --inspect")
	}
	if a.format != "" && (!a.prose || a.inspect != "") {
		return errors.New("use --format with --prose and without --inspect")
	}
	if (a.foldWidth || a.nfc || a.checkGlyphs) && !a.prose {
		return errors.New("use --fold-width, --nfc and --check-glyphs only with --prose")
	}
	if a.summary && (a.jsonl || a.inspect != "") {
		return errors.New("use --summary without --jsonl or --inspect")
	}
	if a.changed && len(a.globs) == 0 {
		return errors.New("use --changed-lines with --glob")
	}
	if len(a.exclude) > 0 && len(a.globs) == 0 {
		return errors.New("use --exclude with --glob")
	}
	if len(a.globs) > 0 && (a.inspect != "" || hasStdin || hasText || len(a.fileValues) > 0) {
		return errors.New("use --glob without --inspect, text, --file, or stdin")
	}
	if a.inspect != "" {
		if a.jsonl || a.failOn != "" {
			return errors.New("use --inspect without --jsonl or --fail-on")
		}
		if hasLimits {
			return errors.New("use --inspect without result limits")
		}
		if hasStdin || hasText || len(a.fileValues) > 0 {
			return errors.New("use --inspect without text, files, or stdin")
		}
	}

	if a.emitBaseline || a.baselinePath != "" {
		if len(a.fileValues)+len(a.globs) == 0 || a.changed || hasStdin || a.inspect != "" || hasText {
			return errors.New("baselines require --file or --glob without other inputs, --changed-lines or --inspect")
		}
		if a.emitBaseline && (a.baselinePath != "" || hasReport) {
			return errors.New("use --emit-baseline without --baseline, report formats, --fail-on or result limits")
		}
	}
	if (a.glossary != "" && !a.prose) || (a.asOf != "" && a.glossary == "") {
		return errors.New("use --glossary developer and optional --as-of with --prose")
	}
	if len(a.checks) > 0 && !a.prose {
		return errors.New("use --check with --prose")
	}
	return nil
}

package main

import (
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/tetzng/typolice"
)

func displayPath(path string) string {
	for _, r := range path {
		if !strconv.IsPrint(r) {
			return strconv.Quote(path)
		}
	}
	return path
}

var visibleSpace = strings.NewReplacer(
	" ", "⟨space⟩", "\u3000", "⟨U+3000⟩", "\u00a0", "⟨NBSP⟩",
	"\t", "⟨tab⟩", "\r", "⟨CR⟩", "\n", "⟨LF⟩",
)

func printLocation(out io.Writer, source string, pos typolice.Position, d typolice.Diagnostic) error {
	if _, err := fmt.Fprintf(out, "%s:%d:%d: ", source, pos.Line, pos.Column); err != nil {
		return err
	}
	d.Typo = visibleSpace.Replace(d.Typo)
	d.Preferred = visibleSpace.Replace(d.Preferred)
	return printDiagnostic(out, &d)
}

package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestInspectOverlaps(t *testing.T) {
	dict := projectFile(t, t.TempDir(), "private.json", `{"First":["A B"],"Second":["B C"]}`)
	flags := []string{"--prose", "--dict", dict}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--inspect-overlaps", "A B C"}, "[selected] byte 1 \"A B\" (preferred \"First\")\n[skipped] byte 3 \"B C\" (preferred \"Second\")\n"},
		{[]string{"--fold-width", "--redact", "--inspect-overlaps", "🍎Ａ Ｂ Ｃ"}, "[selected] byte 5\n[skipped] byte 9\n"},
		{[]string{"--inspect-overlaps", "`A B C`"}, "No partial overlaps.\n"},
		{[]string{"A B C"}, "Typo: A B, Preferred: First\nTotal typos found:  1\n"},
	} {
		got, code := executeCLI(t, append(flags, tc.args...), "")
		if code != 0 || got != tc.want {
			t.Errorf("%q: exit %d, got %q, want %q", tc.args, code, got, tc.want)
		}
	}
}

func TestInspectOverlapsRejectsInvalidUsage(t *testing.T) {
	for _, extra := range []string{
		"--prose=false", "--inspect-overlaps=private", "--inspect=private", "--check=acronym", "--format=json",
		"--file=private", "--text=private", "--stdin", "--glob=private", "--baseline=private", "--emit-baseline",
		"--diff", "--fix", "--jsonl", "--summary", "--explain", "--locations", "--max-results=1",
		"--stop-after=1", "--fail-on=review", "--dictionary=private-missing.json", "private",
	} {
		var out, stderr bytes.Buffer
		code := run([]string{"--prose", "--inspect-overlaps", "private", extra}, nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", extra, code, out.String(), stderr.String())
		}
	}
}

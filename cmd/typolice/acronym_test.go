package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheckCLI(t *testing.T) {
	const text = "Amazon Simple Storage Service (SQS) API interface"
	plain := []string{"--prose", "--check", "acronym", "--check=acronym", text}
	want := "Typo: SQS, Preferred: S3\nStyle: API interface, Preferred: API\nTotal suggestions: 2 (typos: 1, style: 1)\n"
	if got, code := executeCLI(t, plain, ""); code != 0 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
	for _, args := range [][]string{
		{"--check", "acronym"}, {"--prose", "--check=private"}, {"--prose", "--check="},
		{"--prose", "--check", "acronym", "--inspect", "private"},
	} {
		var out, stderr bytes.Buffer
		code := run(append(args, "--redact"), strings.NewReader(text), &out, &stderr)
		if code != 1 || out.Len() > 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), stderr.String())
		}
	}
}

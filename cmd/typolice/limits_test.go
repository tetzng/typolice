package main

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestResultLimits(t *testing.T) {
	const first = "Typo: Github, Preferred: GitHub\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--max-results=1"}, first + "Total typos found:  3 (showing 1)\n"},
		{[]string{"--stop-after=1"}, first + "Total typos found:  1 (incomplete)\n"},
		{[]string{"--stop-after=2", "--max-results", "1"}, first + "Total typos found:  2 (showing 1) (incomplete)\n"},
		{[]string{"--redact", "--max-results=1"}, "[high spelling] byte 1\nTotal suggestions: 3 (showing 1)\n"},
		{[]string{"--explain", "--stop-after", "1"}, "[high spelling] \"Github\" -> \"GitHub\" (letter case)\nTotal suggestions: 1 (incomplete)\n"},
	} {
		got, code := executeCLI(t, append(tc.args, "Github Gitlab AWS S3"), "")
		if code != 0 || got != tc.want {
			t.Errorf("%q: exit %d, got %q, want %q", tc.args, code, got, tc.want)
		}
	}
}

func TestResultLimitsAcrossInputs(t *testing.T) {
	path := projectFile(t, t.TempDir(), "private.txt", "Gitlab Github")
	args := []string{"--redact", "--text", "Github", "--file", path, "--stdin", "--max-results=1", "AWS S3"}
	const prefix = "== text[1] ==\n[high spelling] byte 1\nTotal suggestions: 1\n\n" +
		"== arg[1] ==\nTotal suggestions: 1 (showing 0)\n\n== file[1] ==\n"
	want := prefix + "Total suggestions: 2 (showing 0)\n\n== stdin ==\nTotal suggestions: 1 (showing 0)\n"
	if got, code := executeCLI(t, args, "Github"); code != 0 || got != want {
		t.Fatalf("exit %d, got %q, want %q", code, got, want)
	}
	want = prefix + "Total suggestions: 1 (showing 0) (incomplete)\n"
	var out, stderr bytes.Buffer
	code := run(append([]string{"--stop-after=3"}, args...), iotest.ErrReader(io.ErrUnexpectedEOF), &out, &stderr)
	if code != 0 || out.String() != want || stderr.Len() != 0 {
		t.Fatalf("exit %d, got %q, stderr %q, want %q", code, out.String(), stderr.String(), want)
	}
}

func TestResultLimitsAndLateErrors(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "private")
	const want = "[high spelling] byte 1\nTotal suggestions: 1 (incomplete)\n"
	for _, test := range [][]string{{"--text", "Github", "--file", missing}, {"--stdin"}} {
		for _, limit := range []string{"--max-results=1", "--stop-after=1", "--stop-after=2"} {
			in := io.MultiReader(strings.NewReader("Github"+strings.Repeat(".", 128<<10)), iotest.ErrReader(errors.New("private")))
			var out, stderr bytes.Buffer
			code := run(append([]string{"--redact", limit}, test...), in, &out, &stderr)
			if limit == "--stop-after=1" {
				if code != 0 || out.String() != want || stderr.Len() != 0 {
					t.Errorf("%q: exit %d, got %q, stderr %q", test, code, out.String(), stderr.String())
				}
			} else if code != 1 || out.Len() != 0 || !strings.HasPrefix(stderr.String(), "error reading") || strings.Contains(stderr.String(), "private") {
				t.Errorf("%q %q: exit %d, got %q, stderr %q", test, limit, code, out.String(), stderr.String())
			}
		}
	}
}

func TestLimitsPreserveProseIssues(t *testing.T) {
	const text = "<!-- typolice:ignore-next-line spelling -- quote -->\nclean\n> Github\nGitlab"
	const want = "Line 1: unused suppression\n[review spelling] byte 62\nTotal suggestions: 1 (incomplete)\n"
	if got, code := executeCLI(t, []string{"--prose", "--redact", "--stop-after=1", text}, ""); code != 0 || got != want {
		t.Fatalf("exit %d, got %q, want %q", code, got, want)
	}
}

func TestDenseResultLimitAtBoundary(t *testing.T) {
	text := strings.Repeat(".", 32767) + strings.Repeat("AWS S3\n", 131072)
	for _, tc := range []struct{ flag, want string }{
		{"--max-results=1", "131072 (showing 1)"},
		{"--stop-after=1", "1 (incomplete)"},
	} {
		got, code := executeCLI(t, []string{tc.flag, "--stdin", "--redact"}, text)
		want := "[high aws-prefix] byte 32768\nTotal suggestions: " + tc.want + "\n"
		if code != 0 || got != want {
			t.Errorf("%s: exit %d, got %q, want %q", tc.flag, code, got, want)
		}
	}
}

func TestInvalidResultLimits(t *testing.T) {
	for _, flag := range []string{"--max-results", "--stop-after"} {
		for _, args := range [][]string{{flag}, {flag + "=0", "Github"}, {flag + "=-1", "Github"}, {flag + "=private", "Github"}, {flag + "=1", "--inspect", "Github"}} {
			var out, stderr bytes.Buffer
			code := run(append([]string{"--redact"}, args...), nil, &out, &stderr)
			if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
				t.Errorf("%q: exit %d, output %q, stderr %q", args, code, out.String(), stderr.String())
			}
		}
	}
}

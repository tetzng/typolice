package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRejectsBadFlagsBeforeScanning(t *testing.T) {
	for _, tc := range []struct {
		args []string
		hint string
	}{
		{[]string{"Chat GPT", "--text", "VSCode"}, "before"},
		{[]string{"Chat GPT", "--unknown=private"}, "before"},
		{[]string{"--text", "--", "Chat GPT", "-file=private"}, "before"},
		{[]string{"--stdin", "Chat GPT", "--prose=private"}, "before"},
		{[]string{"--prose=private"}, "--help"},
		{[]string{"---private"}, "--help"},
		{[]string{"--private=value"}, "--help"},
		{[]string{"--stdin-filename"}, "--help"},
		{[]string{"--stdin-filename="}, "--help"},
	} {
		got := captureCLI(tc.args, "Chat GPT")
		if got.status != 1 || got.stdout != "" || !strings.Contains(got.stderr, tc.hint) || strings.Contains(got.stderr, "private") {
			t.Errorf("%q: %+v", tc.args, got)
		}
	}
}

func TestRunHelpAfterPrivateValues(t *testing.T) {
	got := captureCLI([]string{"--dict", "private", "--abbreviations=false", "--help"}, "")
	if got.status != 1 || got.stdout != "" || !strings.HasPrefix(got.stderr, "Usage: typolice ") ||
		!strings.Contains(got.stderr, "  -abbreviations\n") || !strings.Contains(got.stderr, "(default true)") || strings.Contains(got.stderr, "private") {
		t.Errorf("unexpected help: %+v", got)
	}
}

func TestRunLiteralArguments(t *testing.T) {
	want := "== arg[1] ==\nTypo: Chat GPT, Preferred: ChatGPT\nTotal typos found:  1\n\n" +
		"== arg[2] ==\nNo typos found.\n"
	for _, args := range [][]string{
		{"--", "Chat GPT", "--text"},
		{"Chat GPT", "--", "--text"},
		{"--prose", "Chat GPT", "--", "--text"},
		{"--", "Chat GPT", "--"},
	} {
		if got := captureCLI(args, ""); got != (cliResult{stdout: want}) {
			t.Errorf("%q: %+v", args, got)
		}
	}
}

func TestRunNamedStdinWithRepeatedText(t *testing.T) {
	args := []string{"--text", "--prose", "--text=Example", "--stdin", "--stdin-filename", "README.md", "More"}
	got, code := executeCLI(t, args, "Chat GPT")
	want := "== text[1] ==\nNo typos found.\n\n== text[2] ==\nNo typos found.\n\n" +
		"== arg[1] ==\nNo typos found.\n\n== stdin: README.md ==\nTypo: Chat GPT, Preferred: ChatGPT\nTotal typos found:  1\n"
	if code != 0 || got != want {
		t.Fatalf("exit %d, got %q", code, got)
	}
}

func TestRunNamedStdinMatchesFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "README.md")
	const content = "Chat GPT and `Github`"
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"--prose"}} {
		want, fileCode := executeCLI(t, append(flags, "--file", path), "")
		got, code := executeCLI(t, append(flags, "--stdin-filename", path+".md"), content)
		if code != 0 || fileCode != 0 || got != want || !strings.Contains(got, "ChatGPT") {
			t.Errorf("%q: stdin (%d) %q, file (%d) %q", flags, code, got, fileCode, want)
		}
	}
}

func TestNamedStdinAutoProse(t *testing.T) {
	const content = "git hub and `Github`"
	for _, tc := range []struct {
		path, want string
	}{
		{"docs/guide.MD", "--prose"}, {"draft.Markdown", "--prose"},
		{"notes.md.txt", "--prose=false"}, {"dir.md/README", "--prose=false"},
	} {
		args := []string{"--jsonl", "--stdin-filename", tc.path}
		want := captureCLI(append(args, tc.want), content)
		got := captureCLI(append([]string{"--prose=auto"}, args...), content)
		if got != want || got.status != 0 || got.stdout == "" {
			t.Errorf("%q: %+v, want %+v", tc.path, got, want)
		}
	}
	args := []string{"--stdin-filename", "README.md"}
	if got := captureCLI(append(args, "--prose=auto", "--prose=false"), content); got != captureCLI(args, content) {
		t.Errorf("explicit literal mode: %+v", got)
	}
}

func TestAutoProseRejectsAmbiguousInputs(t *testing.T) {
	for _, other := range [][]string{
		{"--stdin"}, {"--stdin-filename=a.md", "--file=b"},
		{"--text=text", "--stdin-filename=a.md"}, {"--stdin-filename=a.md", "text"},
		{"--stdin-filename=a.md", "--format=go"},
	} {
		got := captureCLI(append([]string{"--prose=auto", "--config=private"}, other...), "")
		if got.status != 1 || !strings.Contains(got.stderr, "use --prose=auto") {
			t.Errorf("%q: %+v", other, got)
		}
	}
}

func TestRunRejectsIncompatibleFlagsBeforeLoading(t *testing.T) {
	t.Chdir(t.TempDir())
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--import-glossary=private.csv", "--prose=false"}, "use --import-glossary alone"},
		{[]string{"--inspect=private", "--check=acronym", "--config=private"}, "use --check without --inspect"},
		{[]string{"--file=private", "--baseline=private", "--emit-baseline"}, "use --emit-baseline without --baseline, report formats, --fail-on or result limits"},
		{[]string{"--prose", "--file=private", "--fix", "--diff"}, "choose either --diff or --fix"},
		{[]string{"--file=private", "--baseline=private", "--check=acronym"}, "use --check with --prose"},
		{[]string{"--glossary=developer", "--dict=private"}, "use --glossary developer and optional --as-of with --prose"},
		{[]string{"--prose", "--as-of=2020-01-01", "--config=private"}, "use --glossary developer and optional --as-of with --prose"},
	} {
		if got := captureCLI(tc.args, ""); got != (cliResult{status: 1, stderr: tc.want + "\n"}) {
			t.Errorf("%q: %+v, want %q", tc.args, got, tc.want)
		}
	}
}

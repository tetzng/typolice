package main

import (
	"bytes"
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
		var stdout, stderr bytes.Buffer
		code := run(tc.args, strings.NewReader("Chat GPT"), &stdout, &stderr)
		if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), tc.hint) || strings.Contains(stderr.String(), "private") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", tc.args, code, stdout.String(), stderr.String())
		}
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
		if got, code := executeCLI(t, args, ""); code != 0 || got != want {
			t.Errorf("%q: exit %d, got %q", args, code, got)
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

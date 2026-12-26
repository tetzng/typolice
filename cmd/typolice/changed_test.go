package main

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func TestChangedLinesInRenamedDocument(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "new one.md", "Github\n```\nChat GPT\n```\nGitlab\nuntouched\nmore\nChat GPT\n")
	projectFile(t, ".", "other.md", "Github\n")
	const patch = "diff --git a/old.md b/new one.md\nsimilarity index 73%\nrename from old.md\nrename to new one.md\n" +
		"--- a/old.md\n+++ b/new one.md\t\n" +
		"@@ -2,2 +2,3 @@\n ```\n+Chat GPT\n ```\n" +
		"@@ -6 +7,2 @@\n more\n+Chat GPT\n"
	args := []string{"--changed-lines", "--prose", "--glob", "*.md", "--fail-on=high"}
	got, code := executeCLI(t, append(args, "--locations"), patch)
	want := "new one.md:8:1: [high spelling] \"Chat⟨space⟩GPT\" -> \"ChatGPT\" (extra space)\nTotal suggestions: 1\n"
	if code != 2 || got != want {
		t.Fatalf("locations: %d %q", code, got)
	}
	got, code = executeCLI(t, append(args, "--summary", "--redact", "--stop-after=1"), patch)
	if code != 2 || !strings.Contains(got, "file[1]: 1 (incomplete)") || !strings.Contains(got, "byte 47") || strings.Contains(got, ".md") || strings.Contains(got, "Chat") {
		t.Fatalf("redacted: %d %q", code, got)
	}
}

func TestChangedLinesSuppression(t *testing.T) {
	t.Chdir(t.TempDir())
	const directive = "<!-- typolice:ignore-next-line spelling -- private -->\n"
	projectFile(t, ".", "a.md", directive+"Chat GPT\n"+directive+"ok\n"+directive+"ok\n")
	patch := "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1,0 +2 @@\n+Chat GPT\n@@ -3,0 +5 @@\n+" + directive
	got, code := executeCLI(t, []string{"--changed-lines", "--glob", "*.md", "--prose", "--fail-on=review"}, patch)
	if code != 0 || got != "Line 5: unused suppression\nNo typos found.\n" {
		t.Fatalf("suppression: %d %q", code, got)
	}
}

func TestChangedLinesOnlyCountNewFindings(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "Github\nAWS S3\nGitlab\nChat GPT\n")
	const patch = "diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1,0 +2 @@\n+AWS S3\n@@ -2,0 +4 @@\n+Chat GPT\n"
	args := []string{"--changed-lines", "--glob", "*.md"}
	got, code := executeCLI(t, append(args, "--max-results=1"), patch)
	if code != 0 || got != "Typo: AWS S3, Preferred: Amazon S3\nTotal typos found:  2 (showing 1)\n" {
		t.Fatalf("limit: %d %q", code, got)
	}
	got, code = executeCLI(t, append(args, "--jsonl", "--redact", "--stop-after=1"), patch)
	if code != 0 || got != "{\"source\":\"file[1]\",\"start_byte\":7,\"rule\":\"aws-prefix\",\"severity\":\"high\"}\n" {
		t.Fatalf("json: %d %q", code, got)
	}
}

func TestChangedLinesWithoutAdditions(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "a.md", "Github\n")
	for _, patch := range []string{
		"",
		"diff --git a/old.md b/a.md\nsimilarity index 100%\nrename from old.md\nrename to a.md\n",
		"diff --git a/a.md b/a.md\n--- a/a.md\n+++ b/a.md\n@@ -1,2 +1 @@\n Github\n-AWS S3\n",
		"diff --git a/a.md b/a.md\n--- a/a.md\n+++ /dev/null\n@@ -1 +0,0 @@\n-Github\n",
		"diff --git a/private.txt b/private.txt\n--- /dev/null\n+++ b/private.txt\n@@ -0,0 +1 @@\n+Github\n",
	} {
		got, code := executeCLI(t, []string{"--changed-lines", "--glob", "*.md", "--fail-on=review"}, patch)
		if code != 0 || got != "" {
			t.Fatalf("%q: %d %q", patch, code, got)
		}
	}
}

func TestInvalidChangedLines(t *testing.T) {
	t.Chdir(t.TempDir())
	projectFile(t, ".", "private.md", "Github\n")
	for _, args := range [][]string{
		nil, {"--file", "private.md"}, {"--glob", "*.md", "--stdin"}, {"--glob", "*.md", "--stdin-filename", "private.md"},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"--changed-lines", "--redact"}, args...), strings.NewReader(""), &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Fatalf("%q: %d %q %q", args, code, out.String(), stderr.String())
		}
	}
	for _, r := range []io.Reader{strings.NewReader("private"), iotest.ErrReader(errors.New("private"))} {
		var out, stderr bytes.Buffer
		code := run([]string{"--changed-lines", "--redact", "--glob", "*.md"}, r, &out, &stderr)
		if code != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "private") {
			t.Fatalf("read: %d %q %q", code, out.String(), stderr.String())
		}
	}
}

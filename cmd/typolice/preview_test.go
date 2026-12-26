package main

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestDiffPreview(t *testing.T) {
	t.Chdir(t.TempDir())
	const text = "\ufeffIntro\r\nChat GPT\r\nan open AI model\r\nhttps://example.org/Github\r\n`Chat GPT`\r\nChat GPT"
	const want = "--- sample.md\n+++ sample.md\n" +
		"@@ -1,3 +1,3 @@\n \ufeffIntro\r\n-Chat GPT\r\n+ChatGPT\r\n an open AI model\r\n" +
		"@@ -5,2 +5,2 @@\n `Chat GPT`\r\n-Chat GPT\n\\ No newline at end of file\n+ChatGPT\n\\ No newline at end of file\n"
	const path = "sample.md"
	projectFile(t, ".", path, text)
	args := []string{"--prose", "--diff", "--file", path}
	if got, status := executeCLI(t, args, ""); status != 0 || got != want {
		t.Fatalf("status %d: got %q, want %q", status, got, want)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != text {
		t.Fatalf("input changed to %q: %v", data, err)
	}
	config := projectFile(t, ".", "project.json", `{"exclude":["sample.md"]}`)
	if got, status := executeCLI(t, append(args, "--config", config), ""); status != 0 || got != "" {
		t.Fatalf("excluded file: status %d: %q", status, got)
	}
	projectFile(t, ".", path, "GCP and an open AI model")
	if got, status := executeCLI(t, args, ""); status != 0 || got != "" {
		t.Fatalf("review only: status %d: %q", status, got)
	}
	projectFile(t, ".", path, "Github\nContext\nChat GPT\nTail")
	const merged = "--- sample.md\n+++ sample.md\n@@ -1,4 +1,4 @@\n-Github\n+GitHub\n Context\n-Chat GPT\n+ChatGPT\n Tail\n\\ No newline at end of file\n"
	if got, status := executeCLI(t, args, ""); status != 0 || got != merged {
		t.Fatalf("status %d: got %q, want %q", status, got, merged)
	}
}

func TestDiffErrors(t *testing.T) {
	t.Chdir(t.TempDir())
	path := projectFile(t, ".", "secret.md", "secret Chat GPT")
	fail := func(args ...string) {
		t.Helper()
		var out, stderr bytes.Buffer
		if status := run(args, nil, &out, &stderr); status != 1 || out.Len() != 0 || stderr.Len() == 0 || strings.Contains(stderr.String(), "secret") {
			t.Fatalf("%q: status %d stdout %q stderr %q", args, status, out.String(), stderr.String())
		}
	}
	fail("--diff", "--file", path)
	fail("--prose", "--diff")
	args := []string{"--prose", "--diff", "--file", path}
	for _, extra := range []string{"--redact", "--jsonl", "--locations", "--summary", "--explain", "--stop-after=1", "--max-results=1", "--fail-on=high", "--emit-baseline", "--baseline=secret", "--inspect=secret", "--stdin", "--stdin-filename=secret", "--file=secret", "--text=secret", "--format=json", "--glob=*", "--dict=secret", "secret"} {
		fail(append(args, extra)...)
	}
	for _, bad := range []string{".", "missing-secret", projectFile(t, ".", "secret.bin", "secret\x00Chat GPT")} {
		fail("--prose", "--diff", "--file", bad)
	}
	if err := os.Truncate(path, (32<<20)+1); err != nil {
		t.Fatal(err)
	}
	fail(args...)
}

func TestDiffRejectsLinks(t *testing.T) {
	t.Chdir(t.TempDir())
	path := projectFile(t, ".", "sample.md", "Chat GPT")
	for _, target := range []string{path, "."} {
		link := "link-" + target
		if err := os.Symlink(target, link); err != nil {
			t.Skip(err)
		}
		if target == "." {
			link += "/" + path
		}
		if got, status := executeCLI(t, []string{"--prose", "--diff", "--file", link}, ""); status != 1 || got != "" {
			t.Fatalf("link %q: status %d: %q", link, status, got)
		}
	}
}

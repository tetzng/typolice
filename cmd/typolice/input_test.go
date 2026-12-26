package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
)

func TestRunExplainsInputsInOrder(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.md")
	if err := os.WriteFile(path, []byte("Github Github"), 0o600); err != nil {
		t.Fatal(err)
	}
	args := []string{"--prose", "--explain", "--stdin-filename", "draft.md",
		"--file", path, "--text", " ", "--text", "Chat GPT", "--file", path, "clean"}
	const github = "[high spelling] \"Github\" -> \"GitHub\" (letter case)\n"
	want := "== text[2] ==\n[high spelling] \"Chat GPT\" -> \"ChatGPT\" (extra space)\nTotal suggestions: 1\n\n" +
		"== arg[1] ==\nTotal suggestions: 0\n\n" +
		"== file[1]: " + path + " ==\n" + github + github + "Total suggestions: 2\n\n" +
		"== file[2]: " + path + " ==\n" + github + github + "Total suggestions: 2\n\n" +
		"== stdin: draft.md ==\n[high aws-prefix] \"AWS S3\" -> \"Amazon S3\" (S3 uses the Amazon prefix)\nTotal suggestions: 1\n"
	if got, code := executeCLI(t, args, "AWS S3"); code != 0 || got != want {
		t.Fatalf("exit %d, got %q want %q", code, got, want)
	}
}

func TestRunBlankStdinAndEmptyFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{
		{"--stdin"}, {"--file", path, "--stdin"}, {"--stdin-filename", "draft", "--file", path},
	} {
		if got, code := executeCLI(t, args, " \t\r\n\u3000"); code != 0 || got != "No typos found.\n" {
			t.Errorf("%q: exit %d, got %q", args, code, got)
		}
	}
}

func TestRunReadErrorDiscardsAllOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(path, []byte("sensitive-token Chat GPT"), 0o600); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.txt")
	for _, tc := range []struct {
		args   []string
		prefix string
	}{
		{[]string{"--file", path, "--file", missing, "--file", path}, "error reading file " + missing},
		{[]string{"--explain", "--file", path, "--stdin"}, "error reading stdin"},
		{[]string{"--redact", "--file", path, "--stdin"}, "error reading stdin"},
	} {
		stdin := io.MultiReader(strings.NewReader("sensitive-token AWS S3"+strings.Repeat(".", 128<<10)), iotest.ErrReader(io.ErrUnexpectedEOF))
		var out, stderr bytes.Buffer
		code := run(tc.args, stdin, &out, &stderr)
		if code != 1 || out.Len() != 0 || !strings.HasPrefix(stderr.String(), tc.prefix) || strings.Contains(stderr.String(), "sensitive-token") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", tc.args, code, out.String(), stderr.String())
		}
	}
}

func TestStreamFileAndStdin(t *testing.T) {
	dir := t.TempDir()
	dict := filepath.Join(dir, "local.json")
	path := filepath.Join(dir, "draft.md")
	text := strings.Repeat(".", (32<<10)-1) + "A\r\nB\xffAWS S3\n```\n" + strings.Repeat(".", 128<<10) + "Github\n```\nGithub"
	if err := os.WriteFile(dict, []byte(`{"Local":["A\r\nB","A"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{nil, {"--explain"}, {"--prose", "--explain"}} {
		flags = append(flags, "--dict", dict)
		want, code := executeCLI(t, append(flags, "--text", text), "")
		if code != 0 || !strings.Contains(want, "Local") || !strings.Contains(want, "Amazon S3") {
			t.Fatalf("%q: exit %d, output %q", flags, code, want)
		}
		for _, input := range [][]string{{"--file", path}, {"--stdin"}} {
			var out, stderr bytes.Buffer
			code := run(append(flags, input...), iotest.OneByteReader(strings.NewReader(text)), &out, &stderr)
			if code != 0 || stderr.Len() != 0 || out.String() != want {
				t.Errorf("%q %q: exit %d, stderr %q, got %q, want %q", flags, input, code, stderr.String(), out.String(), want)
			}
		}
	}
}

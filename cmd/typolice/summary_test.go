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

func TestSummaryAcrossInputs(t *testing.T) {
	dir := t.TempDir()
	first := projectFile(t, dir, "a.md", "Header\r\n🍎 Github Github")
	second := projectFile(t, dir, "b.md", "Github")
	args := []string{"--file", first, "--file", second}
	got, code := executeCLI(t, append([]string{"--locations"}, args...), "")
	if code != 0 || strings.Count(got, `"Github" -> "GitHub"`) != 3 {
		t.Fatalf("exit %d, output %q", code, got)
	}
	want := first + ": 2\n" + second + ": 1\n" +
		"3x " + first + ":2:3: [high spelling] \"Github\" -> \"GitHub\" (letter case)\n" +
		"Total suggestions: 3\nInputs: 2 checked (files: 2), 0 excluded, 0 failed, 0 incomplete\n"
	got, code = executeCLI(t, append([]string{"--summary", "--fail-on=high"}, args...), "")
	if code != 2 || got != want {
		t.Fatalf("exit %d, output %q, want %q", code, got, want)
	}
}

func TestSummaryCoverage(t *testing.T) {
	dir := t.TempDir()
	cfg := projectFile(t, dir, "local.json", `{"exclude":["skip.md"]}`)
	skip := filepath.Join(dir, "skip.md")
	empty := projectFile(t, dir, "empty.md", "")
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "0 checked (files: 0), 0 excluded, 0 failed, 0 incomplete"},
		{[]string{"--text", " "}, "0 checked (files: 0), 1 excluded, 0 failed, 0 incomplete"},
		{[]string{"--file", empty, "--stdin"}, "1 checked (files: 1), 1 excluded, 0 failed, 0 incomplete"},
		{[]string{"--stdin"}, "1 checked (files: 0), 0 excluded, 0 failed, 0 incomplete"},
		{[]string{"--config", cfg, "--file", skip, "--stdin-filename", skip}, "0 checked (files: 0), 2 excluded, 0 failed, 0 incomplete"},
		{[]string{"--config", cfg, "--file", skip, "--file", empty}, "1 checked (files: 1), 1 excluded, 0 failed, 0 incomplete"},
	} {
		got, code := executeCLI(t, append([]string{"--summary"}, tc.args...), "")
		if code != 0 || !strings.HasSuffix(got, "Total suggestions: 0\nInputs: "+tc.want+"\n") {
			t.Errorf("%q: exit %d, output %q", tc.args, code, got)
		}
	}
}

func TestSummaryLimits(t *testing.T) {
	args := []string{"--summary", "--max-results=1", "--fail-on=high", "GCP Github GCP"}
	got, code := executeCLI(t, args, "")
	if code != 2 || !strings.Contains(got, "2x arg[1]:1:1:") || strings.Contains(got, "Github") || !strings.Contains(got, "Total suggestions: 3 (groups shown: 1") {
		t.Errorf("exit %d, output %q", code, got)
	}
	got, code = executeCLI(t, []string{"--summary", "--stop-after=2", "--text", "clean", "--text", "Github Github", "--file", "missing", "--stdin"}, "")
	if code != 0 || !strings.Contains(got, "2x text[2]:1:1:") || !strings.Contains(got, "text[2]: 2 (incomplete)") || !strings.Contains(got, "1 checked (files: 0), 0 excluded, 0 failed, 3 incomplete") {
		t.Errorf("exit %d, output %q", code, got)
	}
}

func TestSummaryErrors(t *testing.T) {
	dir := t.TempDir()
	path := projectFile(t, dir, "private", "Github")
	for _, args := range [][]string{
		{"--file", path + "missing", "--stdin"}, {"--stdin-filename", "private"},
	} {
		var out, stderr bytes.Buffer
		code := run(append([]string{"--summary", "--redact", "--fail-on=high", "--file", path}, args...), iotest.ErrReader(errors.New("private")), &out, &stderr)
		if code != 1 || out.Len() != 0 || strings.Contains(stderr.String(), "private") || !strings.Contains(stderr.String(), "error reading") || !strings.Contains(stderr.String(), "1 checked (files: 1), 0 excluded, 1 failed") {
			t.Errorf("%q: exit %d, output %q, stderr %q", args, code, &out, &stderr)
		}
	}
	reader, writer := io.Pipe()
	if err := reader.CloseWithError(errors.New("private")); err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	code := run([]string{"--summary", "--redact", "--fail-on=high", "Github"}, nil, writer, &stderr)
	if code != 1 || stderr.String() != "error writing output\n" {
		t.Errorf("exit %d, stderr %q", code, &stderr)
	}
}

func TestSummaryRedact(t *testing.T) {
	text := "<!-- typolice:ignore-next-line spelling -- private -->\nclean\nGithub Gitlab"
	got, code := executeCLI(t, []string{"--summary", "--redact", "--prose", "--stdin-filename", "private.md"}, text)
	if code != 0 || strings.Contains(got, "private") || strings.Contains(got, "Git") || !strings.Contains(got, "2x stdin: [high spelling] byte ") || !strings.Contains(got, "unused suppression") {
		t.Errorf("exit %d, output %q", code, got)
	}
}

func TestSummaryRejectsIncompatibleFlags(t *testing.T) {
	for _, args := range [][]string{{"--summary", "--jsonl", "Github"}, {"--summary", "--inspect", "Github"}} {
		var out, stderr bytes.Buffer
		code := run(args, nil, &out, &stderr)
		if code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "--summary") {
			t.Errorf("%q: exit %d, output %q, stderr %q", args, code, &out, &stderr)
		}
	}
}

func BenchmarkSummary(b *testing.B) {
	text := strings.Repeat("Github ", 10000)
	args := []string{"--summary", "--stdin"}
	out, code := executeSummary(args, text)
	if code != 0 || strings.Count(out, `"Github" -> "GitHub"`) != 1 || !strings.Contains(out, "10000x stdin:1:1:") {
		b.Fatalf("exit %d, output %q", code, out)
	}
	b.ReportAllocs()
	b.SetBytes(int64(len(text)))
	for b.Loop() {
		got, status := executeSummary(args, text)
		if status != 0 || got != out {
			b.Fatal("summary changed")
		}
	}
}

func executeSummary(args []string, text string) (string, int) {
	var out strings.Builder
	code := run(args, strings.NewReader(text), &out, io.Discard)
	return out.String(), code
}
